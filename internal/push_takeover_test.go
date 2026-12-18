package internal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

// takeoverQB 是一个记得住状态的假 qBittorrent：种子列表、文件列表，改保存路径、分类、标签、恢复都改到列表里，并记下调用。
type takeoverQB struct {
	mu       sync.Mutex
	torrents []map[string]any
	files    map[string][]map[string]any
	calls    []string
	// failLocation、failCategory 为真时设保存路径、改分类回 409；fail 里的接口（路径）回 500
	failLocation bool
	failCategory bool
	fail         map[string]bool
	// ghost 里的种子按 hash 查得到（torrents/properties），列表里却没有（刚被删掉）
	ghost       map[string]bool
	defaultPath string
}

func (q *takeoverQB) add(hash, name, savePath, category, tags, state string, files ...string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.torrents = append(q.torrents, map[string]any{
		"hash": hash, "name": name, "save_path": savePath, "content_path": savePath + "/" + name,
		"category": category, "tags": tags, "state": state, "progress": 1.0, "size": 1024.0,
	})
	if q.files == nil {
		q.files = map[string][]map[string]any{}
	}
	for i, f := range files {
		q.files[hash] = append(q.files[hash], map[string]any{"index": float64(i), "name": f, "size": 1024.0, "progress": 1.0, "priority": 1.0})
	}
}

func (q *takeoverQB) find(hash string) map[string]any {
	for _, t := range q.torrents {
		if strings.EqualFold(t["hash"].(string), hash) {
			return t
		}
	}
	return nil
}

func (q *takeoverQB) got() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]string(nil), q.calls...)
}

func (q *takeoverQB) field(hash, key string) any {
	q.mu.Lock()
	defer q.mu.Unlock()
	if t := q.find(hash); t != nil {
		return t[key]
	}
	return nil
}

func (q *takeoverQB) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q.mu.Lock()
		defer q.mu.Unlock()
		_ = r.ParseForm()
		hash := r.Form.Get("hashes")
		cur := q.find(hash)
		call := func(s string) { q.calls = append(q.calls, s) }
		failed := func() bool {
			if q.fail[r.URL.Path] {
				w.WriteHeader(http.StatusInternalServerError)
				return true
			}
			return false
		}
		switch r.URL.Path {
		case "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case "/api/v2/app/preferences":
			if failed() {
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"save_path": q.defaultPath})
		case "/api/v2/torrents/properties":
			if h := r.URL.Query().Get("hash"); q.find(h) == nil && !q.ghost[strings.ToLower(h)] {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(`{"save_path":"/x"}`))
		case "/api/v2/sync/maindata":
			_, _ = w.Write([]byte(`{"server_state":{"free_space_on_disk":` + itoa(500*gb) + `}}`))
		case "/api/v2/torrents/info":
			if failed() {
				return
			}
			_ = json.NewEncoder(w).Encode(q.torrents)
		case "/api/v2/torrents/files":
			_ = json.NewEncoder(w).Encode(q.files[strings.ToLower(r.URL.Query().Get("hash"))])
		case "/api/v2/torrents/setLocation":
			call("setLocation " + hash + " " + r.Form.Get("location"))
			if q.failLocation {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if cur != nil {
				cur["save_path"] = r.Form.Get("location")
				cur["content_path"] = r.Form.Get("location") + "/" + cur["name"].(string)
			}
		case "/api/v2/torrents/createCategory":
			call("createCategory " + r.Form.Get("category"))
			failed()
		case "/api/v2/torrents/setCategory":
			call("setCategory " + hash + " " + r.Form.Get("category"))
			if q.failCategory {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if cur != nil {
				cur["category"] = r.Form.Get("category")
			}
		case "/api/v2/torrents/addTags":
			call("addTags " + hash + " " + r.Form.Get("tags"))
			if failed() {
				return
			}
			if cur != nil {
				cur["tags"] = strings.Trim(cur["tags"].(string)+","+r.Form.Get("tags"), ",")
			}
		case "/api/v2/torrents/removeTags":
			call("removeTags " + hash + " " + r.Form.Get("tags"))
			failed()
		case "/api/v2/torrents/resume", "/api/v2/torrents/start":
			call("resume " + hash)
			if failed() {
				return
			}
			if cur != nil {
				cur["state"] = "downloading"
			}
		case "/api/v2/torrents/add":
			call("add")
			_, _ = w.Write([]byte("Ok."))
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// takeoverEnv 是一台假 qB、一个刷流任务和要推的种子文件（hash 是它的 info hash，小写）。
type takeoverEnv struct {
	qb   *takeoverQB
	db   *models.TorrentDB
	dlID uint
	task *models.BrushTask
	data []byte
	hash string
}

func newTakeoverEnv(t *testing.T) *takeoverEnv {
	t.Helper()
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	old := takeOverWait
	takeOverWait = 2 * time.Second
	t.Cleanup(func() { takeOverWait = old })
	qb := &takeoverQB{defaultPath: "/downloads"}
	dlID := seedQbitDownloader(t, qb.server(t).URL)
	task := &models.BrushTask{Name: "mt刷流", SiteName: "mteam", DownloaderID: dlID}
	require.NoError(t, models.NewBrushRepository(db.DB).SaveTask(task))
	data := makeSizedTorrentBytes(t, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", 1024)
	hash, err := qbit.ComputeTorrentHash(data)
	require.NoError(t, err)
	return &takeoverEnv{qb: qb, db: db, dlID: dlID, task: task, data: data, hash: strings.ToLower(hash)}
}

// brushHolds 记一条刷流在做的记录（刷流推送时也写了来源是刷流的种子记录）。
func (e *takeoverEnv) brushHolds(t *testing.T, paused bool) *models.BrushTorrent {
	t.Helper()
	bt := &models.BrushTorrent{
		TaskID: e.task.ID, InfoHash: e.hash, SiteName: "mteam", TorrentID: "1305192", Title: "E18",
		DownloaderID: e.dlID, State: models.BrushTorrentActive, AddedAt: time.Now(),
	}
	if paused {
		at := time.Now().Add(-time.Hour)
		bt.PausedAt = &at
	}
	require.NoError(t, e.db.DB.Create(bt).Error)
	done := time.Now().Add(-2 * time.Hour)
	pushed := true
	h := e.hash
	require.NoError(t, e.db.DB.Create(&models.TorrentInfo{
		SiteName: "mteam", TorrentID: "1305192", TorrentHash: &h, DownloadSource: models.DownloadSourceBrush, Category: "SSDTMP",
		IsPushed: &pushed, IsCompleted: true, CompletedAt: &done, Progress: 100,
	}).Error)
	return bt
}

// request 是追剧推这个种子的请求（同订阅推送时带的那些）。
func (e *takeoverEnv) request(savePath string) PushTorrentRequest {
	return PushTorrentRequest{
		SiteID: "mteam", TorrentID: "1305192", TorrentData: e.data, Title: "Rising Turbulence S01E18 2160p MWeb",
		Category: "追剧", Tags: "追剧", SavePath: savePath, DownloaderID: e.dlID, Source: "subscription",
		Media: &PushMedia{Type: models.MediaKindTV, TMDBID: 339341, Season: 1}, TakeOverFor: "风生水起",
	}
}

func (e *takeoverEnv) push(t *testing.T, savePath string) *PushTorrentResult {
	t.Helper()
	return e.pushReq(t, e.request(savePath))
}

func (e *takeoverEnv) pushReq(t *testing.T, req PushTorrentRequest) *PushTorrentResult {
	t.Helper()
	res, err := PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, res)
	return res
}

func (e *takeoverEnv) brushState(t *testing.T, id uint) models.BrushTorrent {
	t.Helper()
	var bt models.BrushTorrent
	require.NoError(t, e.db.DB.First(&bt, id).Error)
	return bt
}

// 刷流在做的种子，追剧推同一个种子：从刷流接过来——刷流暂停过的先恢复，移到追剧的目录，改成追剧的分类与标签、去掉刷流的标签，
// 刷流记录交还（不再删它），种子记录改成追剧的（完成状态不动，条目写上）。
func TestTakeOverBrushTorrent(t *testing.T) {
	e := newTakeoverEnv(t)
	bt := e.brushHolds(t, true)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "mteam,pt-tools-brush,pt-brush-1", "pausedDL")

	res := e.push(t, "/medias/initial/Tv")
	assert.True(t, res.Success)
	assert.True(t, res.Skipped)
	assert.True(t, res.TakenOver)
	assert.Equal(t, "刷流任务「mt刷流」在做这个种子，接了过来：移到 /medias/initial/Tv，分类改成「追剧」", res.Message)
	assert.Equal(t, []string{
		"resume " + e.hash,
		"setLocation " + e.hash + " /medias/initial/Tv",
		"createCategory 追剧",
		"setCategory " + e.hash + " 追剧",
		"addTags " + e.hash + " 追剧",
		"removeTags " + e.hash + " pt-tools-brush,pt-brush-1",
	}, e.qb.got(), "站点名的标签留着；保存路径先改（关掉自动管理），分类后改")

	got := e.brushState(t, bt.ID)
	assert.Equal(t, models.BrushTorrentGone, got.State, "刷流记录交还：刷流不再删它")
	assert.Equal(t, "交给追剧「风生水起」：移到 /medias/initial/Tv", got.RemoveReason)
	held, err := models.NewBrushRepository(e.db.DB).HoldsOn(e.dlID, e.hash)
	require.NoError(t, err)
	assert.False(t, held)

	ti, err := e.db.GetTorrentBySiteAndID("mteam", "1305192")
	require.NoError(t, err)
	assert.Equal(t, "subscription", ti.DownloadSource)
	assert.Equal(t, "追剧", ti.Category)
	assert.Equal(t, "追剧", ti.Tag)
	assert.True(t, ti.IsCompleted, "种子早就下完了：完成状态不动，整理入库的补查照常排它")
	assert.Equal(t, 339341, ti.TMDBID, "条目写上：整理入库按追剧的条目整理")
}

// 刷流的种子和别的种子用着同一份数据（给它加的辅种）：挪走会弄坏辅种，不接，推送算没成；刷流记录、下载器里的种子都不动。
func TestTakeOverRefusesSharedData(t *testing.T) {
	e := newTakeoverEnv(t)
	bt := e.brushHolds(t, false)
	name := "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv"
	e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush,pt-brush-1", "uploading", name)
	e.qb.add("ffff000000000000000000000000000000000001", name, "/tmpdir/SSDTMP", "SSDTMP", "IYUU", "uploading", name)

	res := e.push(t, "/medias/initial/Tv")
	assert.False(t, res.Success)
	assert.False(t, res.TakenOver)
	assert.Equal(t, "下载器里已经有这个种子，刷流任务「mt刷流」在做这个种子，和另外 1 个种子用着同一份数据（辅种与原种子），挪走会弄坏它们，这次没有接过来", res.Message)
	assert.Empty(t, e.qb.got())
	assert.Equal(t, models.BrushTorrentActive, e.brushState(t, bt.ID).State)
	ti, err := e.db.GetTorrentBySiteAndID("mteam", "1305192")
	require.NoError(t, err)
	assert.Equal(t, models.DownloadSourceBrush, ti.DownloadSource, "种子记录不改")
}

// 辅种记录连着的也算共用（辅种改过名字、数据路径对不上时）。
func TestTakeOverRefusesLinkedReseed(t *testing.T) {
	e := newTakeoverEnv(t)
	e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "", "uploading", "a.mkv")
	e.qb.add("ffff000000000000000000000000000000000002", "Renamed", "/other", "", "", "uploading", "b.mkv")
	require.NoError(t, e.db.DB.Create(&models.ReseedRecord{
		InfoHash: "ffff000000000000000000000000000000000002", SiteName: "zmpt", SourceHash: e.hash, DownloaderID: e.dlID, State: models.ReseedDone,
	}).Error)

	res := e.push(t, "/medias/initial/Tv")
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "和另外 1 个种子用着同一份数据")
	assert.Empty(t, e.qb.got())
}

// 分集种子都放在同名的整季文件夹里：数据路径相同、文件各是各的，挪 E18 不碍刷流的 E17，照样接过来。
func TestTakeOverEpisodeInSharedSeasonFolder(t *testing.T) {
	e := newTakeoverEnv(t)
	e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01", "/tmpdir/SSDTMP", "SSDTMP", "", "uploading", "Rising.Turbulence.S01/E18.mkv")
	e.qb.add("ffff000000000000000000000000000000000003", "Rising.Turbulence.S01", "/tmpdir/SSDTMP", "SSDTMP", "", "uploading", "Rising.Turbulence.S01/E17.mkv")

	res := e.push(t, "/medias/initial/Tv")
	assert.True(t, res.TakenOver, res.Message)
	assert.Equal(t, "/medias/initial/Tv", e.qb.field(e.hash, "save_path"))
	assert.Equal(t, "/tmpdir/SSDTMP", e.qb.field("ffff000000000000000000000000000000000003", "save_path"))
}

// 刷流种子的辅种（辅种记录的原种子是刷流推的）：原种子已经删了、没有别的种子用着它的文件时接过来（没有刷流记录要交还）；
// 原种子还在时不接。
func TestTakeOverBrushReseed(t *testing.T) {
	e := newTakeoverEnv(t)
	src := "eeee000000000000000000000000000000000004"
	require.NoError(t, e.db.DB.Create(&models.TorrentInfo{SiteName: "hdsky", TorrentID: "640307", TorrentHash: &src, DownloadSource: models.DownloadSourceBrush}).Error)
	require.NoError(t, e.db.DB.Create(&models.ReseedRecord{
		InfoHash: e.hash, SiteName: "mteam", SourceHash: src, DownloaderID: e.dlID, State: models.ReseedDone,
	}).Error)
	name := "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv"
	e.qb.add(src, name, "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush,pt-brush-2", "uploading", name)
	e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "IYUU", "uploading", name)

	res := e.push(t, "/medias/initial/Tv")
	assert.False(t, res.Success, "原种子还在，用着同一个文件")
	assert.Equal(t, "下载器里已经有这个种子，这个种子是刷流种子的辅种，和另外 1 个种子用着同一份数据（辅种与原种子），挪走会弄坏它们，这次没有接过来", res.Message)

	// 刷流删了原种子（只删种子、留着数据）：剩下的辅种接过来
	e.qb.mu.Lock()
	e.qb.torrents = e.qb.torrents[1:]
	e.qb.mu.Unlock()
	res = e.push(t, "/medias/initial/Tv")
	assert.True(t, res.TakenOver, res.Message)
	assert.Equal(t, "这个种子是刷流种子的辅种，接了过来：移到 /medias/initial/Tv，分类改成「追剧」", res.Message)
	assert.Equal(t, "/medias/initial/Tv", e.qb.field(e.hash, "save_path"))
}

// 不是刷流的（用户自己加的）：和以前一样只是跳过，不挪、不改。
func TestTakeOverLeavesOtherTorrents(t *testing.T) {
	e := newTakeoverEnv(t)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/mine", "电视剧", "", "uploading")

	res := e.push(t, "/medias/initial/Tv")
	assert.True(t, res.Success)
	assert.True(t, res.Skipped)
	assert.False(t, res.TakenOver)
	assert.Equal(t, "种子已存在于下载器中", res.Message)
	assert.Empty(t, e.qb.got())
}

// 改保存路径失败：不接，分类、标签、刷流记录都不动，推送算没成，下一轮再试。
func TestTakeOverMoveFails(t *testing.T) {
	e := newTakeoverEnv(t)
	bt := e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush", "uploading")
	e.qb.failLocation = true

	res := e.push(t, "/medias/initial/Tv")
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "下载器里已经有这个种子，刷流任务「mt刷流」在做这个种子；移到 /medias/initial/Tv 失败")
	assert.Equal(t, []string{"setLocation " + e.hash + " /medias/initial/Tv"}, e.qb.got())
	assert.Equal(t, models.BrushTorrentActive, e.brushState(t, bt.ID).State)
}

// 追剧没填保存路径：放到下载器的默认保存路径（和追剧自己推时一样）。
func TestTakeOverDefaultSavePath(t *testing.T) {
	e := newTakeoverEnv(t)
	e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "", "uploading")

	res := e.push(t, "")
	assert.True(t, res.TakenOver, res.Message)
	assert.Equal(t, "/downloads", e.qb.field(e.hash, "save_path"))
}

// Transmission 没有分类，labels 整份改写：追剧的分类在前、追剧的标签跟上，原来的分类与刷流的标签去掉，别的留着。
func TestTakeOverLabels(t *testing.T) {
	tr := downloader.Torrent{Tags: "SSDTMP,mteam,pt-tools-brush,pt-brush-3,自己的"}
	assert.Equal(t, []string{"追剧", "CMCT", "mteam", "自己的"}, takeOverLabels(tr, "ssdtmp", "追剧", "追剧, CMCT"),
		"第一个 label 是刷流任务的分类（不分大小写）：去掉")
	assert.Equal(t, []string{"mteam"}, takeOverLabels(downloader.Torrent{Tags: "SSDTMP,mteam"}, "SSDTMP", "", ""))
	// 刷流任务没设分类时加种的 labels 第一个就是站点名（addLabels("", TagList())）：不能当成分类去掉
	assert.Equal(t, []string{"追剧", "mteam"}, takeOverLabels(downloader.Torrent{Tags: "mteam,pt-tools-brush,pt-brush-3"}, "", "追剧", "追剧"),
		"刷流任务没有分类：第一个 label 是站点名，留着")
	assert.Equal(t, []string{"追剧", "IYUU", "zmpt"}, takeOverLabels(downloader.Torrent{Tags: "IYUU,zmpt"}, "", "追剧", ""),
		"刷流种子的辅种（不知道原来的分类）：原来的 labels 都留着，追剧的分类排第一个")
}

// 有进行中的辅种任务要用这个种子的数据（任务排队时辅种还没加进下载器，看不出共用）：不接，挪走以后辅种校验不过。
func TestTakeOverWaitsForPendingReseed(t *testing.T) {
	e := newTakeoverEnv(t)
	bt := e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "", "uploading")
	job := &models.TorrentTransferJob{
		Kind: models.JobKindReseed, SourceDownloaderID: e.dlID, TargetDownloaderID: e.dlID,
		InfoHash: "ffff000000000000000000000000000000000005", State: models.TransferPending,
	}
	require.NoError(t, e.db.DB.Create(job).Error)
	require.NoError(t, e.db.DB.Create(&models.ReseedRecord{
		InfoHash: "ffff000000000000000000000000000000000005", SiteName: "zmpt", SourceHash: strings.ToUpper(e.hash),
		DownloaderID: e.dlID, State: models.ReseedQueued, JobID: &job.ID,
	}).Error)

	res := e.push(t, "/medias/initial/Tv")
	assert.False(t, res.Success)
	assert.Equal(t, "下载器里已经有这个种子，刷流任务「mt刷流」在做这个种子，有进行中的辅种任务在用它，这次没有接过来", res.Message)
	assert.Empty(t, e.qb.got())
	assert.Equal(t, models.BrushTorrentActive, e.brushState(t, bt.ID).State)

	// 辅种任务结束（撤回）以后照常接过来
	require.NoError(t, e.db.DB.Model(job).Update("state", models.TransferRolledBack).Error)
	res = e.push(t, "/medias/initial/Tv")
	assert.True(t, res.TakenOver, res.Message)
}

// 移到追剧的目录以后分类没改成：照样接过来（种子已经在追剧的目录里，停下反倒留给了刷流），说明里写明，刷流记录照样交还。
func TestTakeOverCategoryFails(t *testing.T) {
	e := newTakeoverEnv(t)
	bt := e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush", "uploading")
	e.qb.failCategory = true

	res := e.push(t, "/medias/initial/Tv")
	assert.True(t, res.TakenOver)
	assert.Contains(t, res.Message, "接了过来：移到 /medias/initial/Tv，分类改成「追剧」（分类没改成：")
	assert.Equal(t, "/medias/initial/Tv", e.qb.field(e.hash, "save_path"))
	assert.Equal(t, models.BrushTorrentGone, e.brushState(t, bt.ID).State)
}

// 刷流种子的辅种，原种子还是刷流在管的（还在下载器里）：用着同一个文件，不接。
func TestTakeOverReseedOfHeldSource(t *testing.T) {
	e := newTakeoverEnv(t)
	src := "eeee000000000000000000000000000000000006"
	require.NoError(t, e.db.DB.Create(&models.BrushTorrent{
		TaskID: e.task.ID, InfoHash: src, SiteName: "mteam", TorrentID: "777", DownloaderID: e.dlID, State: models.BrushTorrentActive, AddedAt: time.Now(),
	}).Error)
	require.NoError(t, e.db.DB.Create(&models.ReseedRecord{
		InfoHash: e.hash, SiteName: "hdsky", SourceHash: src, DownloaderID: e.dlID, State: models.ReseedDone,
	}).Error)
	name := "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv"
	e.qb.add(src, name, "/tmpdir/SSDTMP", "", "pt-tools-brush", "uploading", name)
	e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "", "IYUU", "uploading", name)

	res := e.push(t, "/medias/initial/Tv")
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "这个种子是刷流种子的辅种，和另外 1 个种子用着同一份数据")
	assert.Empty(t, e.qb.got())
}

// labelDL 是只实现了 Transmission 改 labels 那几个方法的假下载器（别的方法没用到）。
type labelDL struct {
	downloader.Downloader
	typ  downloader.DownloaderType
	tags []string
	fail error
}

func (d *labelDL) GetType() downloader.DownloaderType { return d.typ }
func (d *labelDL) SetTorrentTags(_, tags string) error {
	d.tags = append(d.tags, tags)
	return d.fail
}

// Transmission 没有分类：labels 整份改写一次，追剧的分类在前，原来的分类与刷流的标签去掉；改不成时写明。
func TestSetTakeOverLabelsTransmission(t *testing.T) {
	dl := &labelDL{typ: downloader.DownloaderTransmission}
	tr := downloader.Torrent{ID: "12", Tags: "SSDTMP,mteam,pt-tools-brush,pt-brush-3"}
	require.NoError(t, setTakeOverLabels(dl, tr, "SSDTMP", "追剧", "追剧"))
	assert.Equal(t, []string{"追剧,mteam"}, dl.tags)

	dl = &labelDL{typ: downloader.DownloaderTransmission, fail: errors.New("RPC 失败")}
	err := setTakeOverLabels(dl, tr, "SSDTMP", "追剧", "")
	require.Error(t, err)
	assert.Equal(t, "分类与标签没改成：RPC 失败", err.Error())
}

// dupOnAddQB 是预检查查不到、加入时才说已经有了的 qBittorrent（Transmission 的 torrent-duplicate 就是这样）。
type dupOnAddQB struct{ *qbit.QbitClient }

func (dupOnAddQB) CheckTorrentExists(string) (bool, error) { return false, nil }

func (dupOnAddQB) AddTorrentFileExContext(_ context.Context, data []byte, _ downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	h, err := qbit.ComputeTorrentHash(data)
	return downloader.AddTorrentResult{Success: true, Duplicate: true, Hash: h}, err
}

// 预检查没查到、加入时下载器才说已经有了：照样从刷流接过来。
func TestTakeOverWhenAddReportsDuplicate(t *testing.T) {
	e := newTakeoverEnv(t)
	bt := e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush", "uploading")
	t.Cleanup(SwapPushDownloaderFactory(func(s models.DownloaderSetting) (downloader.Downloader, error) {
		dl, err := qbit.NewQbitClient(qbit.NewQBitConfig(s.URL, s.Username, s.Password), s.Name)
		if err != nil {
			return nil, err
		}
		return dupOnAddQB{dl.(*qbit.QbitClient)}, nil
	}))

	res := e.push(t, "/medias/initial/Tv")
	assert.True(t, res.TakenOver, res.Message)
	assert.Equal(t, "/medias/initial/Tv", e.qb.field(e.hash, "save_path"))
	assert.Equal(t, models.BrushTorrentGone, e.brushState(t, bt.ID).State)
}

// 下载器出错的几种情况：移动以前出错的不接（推送算没成，刷流记录不动），移动以后分类、标签没改成的照样接、写明。
func TestTakeOverDownloaderFailures(t *testing.T) {
	const name = "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv"
	for _, c := range []struct {
		name     string
		paused   bool
		savePath string
		prep     func(e *takeoverEnv)
		taken    bool
		msg      string
	}{
		{
			name: "读不到种子列表", savePath: "/tv", prep: func(e *takeoverEnv) { e.qb.fail = map[string]bool{"/api/v2/torrents/info": true} },
			msg: "下载器里已经有这个种子，刷流在用它；读不到下载器里的种子",
		},
		{
			name: "刚被删掉", savePath: "/tv", prep: func(e *takeoverEnv) {
				e.qb.torrents = nil
				e.qb.ghost = map[string]bool{e.hash: true}
			},
			msg: "这个种子刚从下载器里没了（刷流刚删掉），这次没有推送，下一轮再推",
		},
		{
			name: "恢复刷流暂停的下载失败", paused: true, savePath: "/tv", prep: func(e *takeoverEnv) {
				e.qb.torrents[0]["state"] = "pausedDL"
				e.qb.fail = map[string]bool{"/api/v2/torrents/start": true, "/api/v2/torrents/resume": true}
			},
			msg: "恢复刷流暂停的下载失败",
		},
		{
			name: "读不到默认保存路径", prep: func(e *takeoverEnv) { e.qb.fail = map[string]bool{"/api/v2/app/preferences": true} },
			msg: "读不到下载器的默认保存路径",
		},
		{name: "没有默认保存路径", prep: func(e *takeoverEnv) { e.qb.defaultPath = "" }, msg: "下载器没有默认保存路径，这次没有接过来"},
		{
			name: "建分类失败", savePath: "/tv", prep: func(e *takeoverEnv) { e.qb.fail = map[string]bool{"/api/v2/torrents/createCategory": true} },
			taken: true, msg: "（建分类「追剧」失败：",
		},
		{
			name: "标签没加上", savePath: "/tv", prep: func(e *takeoverEnv) { e.qb.fail = map[string]bool{"/api/v2/torrents/addTags": true} },
			taken: true, msg: "标签没加上：",
		},
		{
			name: "刷流的标签没去掉", savePath: "/tv", prep: func(e *takeoverEnv) { e.qb.fail = map[string]bool{"/api/v2/torrents/removeTags": true} },
			taken: true, msg: "刷流的标签没去掉：",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTakeoverEnv(t)
			bt := e.brushHolds(t, c.paused)
			e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush,pt-brush-1", "uploading")
			e.qb.mu.Lock()
			c.prep(e)
			e.qb.mu.Unlock()

			res := e.push(t, c.savePath)
			assert.Contains(t, res.Message, c.msg)
			assert.Equal(t, c.taken, res.TakenOver)
			assert.Equal(t, c.taken, res.Success)
			want := models.BrushTorrentActive
			if c.taken {
				want = models.BrushTorrentGone
			}
			assert.Equal(t, want, e.brushState(t, bt.ID).State)
		})
	}
}

// 读不了库：查不出是不是刷流的不接；刷流记录交还不了时不接（种子已经挪了，刷流下一轮看到没有任务标签会交还）；
// 种子记录记不下来时照样接过来、写明。
func TestTakeOverDatabaseFailures(t *testing.T) {
	const name = "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv"
	t.Run("读不到辅种记录", func(t *testing.T) {
		e := newTakeoverEnv(t)
		e.brushHolds(t, false)
		e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "", "uploading")
		require.NoError(t, e.db.DB.Migrator().DropTable(&models.ReseedRecord{}))
		res := e.push(t, "/tv")
		assert.False(t, res.Success)
		assert.Contains(t, res.Message, "下载器里已经有这个种子，查不出是不是刷流的")
		assert.Empty(t, e.qb.got())
	})
	t.Run("读不到刷流记录", func(t *testing.T) {
		e := newTakeoverEnv(t)
		e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "", "uploading")
		require.NoError(t, e.db.DB.Migrator().DropTable(&models.BrushTorrent{}))
		res := e.push(t, "/tv")
		assert.False(t, res.Success)
		assert.Contains(t, res.Message, "查不出是不是刷流的")
	})
	t.Run("刷流记录交还不了", func(t *testing.T) {
		e := newTakeoverEnv(t)
		bt := e.brushHolds(t, false)
		e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush", "uploading")
		const cb = "test:fail_brush_end"
		require.NoError(t, e.db.DB.Callback().Update().Before("gorm:update").Register(cb, func(tx *gorm.DB) {
			if cols, ok := tx.Statement.Dest.(map[string]any); ok {
				if _, has := cols["remove_reason"]; has {
					_ = tx.AddError(errors.New("disk I/O error"))
				}
			}
		}))
		t.Cleanup(func() { _ = e.db.DB.Callback().Update().Remove(cb) })
		res := e.push(t, "/tv")
		assert.False(t, res.Success)
		assert.Contains(t, res.Message, "已经把种子移到 /tv，刷流记录没改")
		assert.Equal(t, models.BrushTorrentActive, e.brushState(t, bt.ID).State)
	})
	t.Run("种子记录记不下来", func(t *testing.T) {
		e := newTakeoverEnv(t)
		e.brushHolds(t, false)
		e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "", "uploading")
		failBookkeeping(t, e.db.DB)
		res := e.push(t, "/tv")
		assert.True(t, res.TakenOver)
		assert.Contains(t, res.Message, "（种子记录没更新：")
	})
}

// 推送承诺了免费结束时暂停（结束时间可信）：接过来以后按这次的策略记账、登记监控。
func TestTakeOverAppliesMonitorPolicy(t *testing.T) {
	e := newTakeoverEnv(t)
	e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "", "uploading")
	now := time.Now()
	req := e.request("/tv")
	req.Policy = AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindSubscribe, AttemptStart: now}
	req.Snapshot = untilSnap(now, now.Add(3*time.Hour))

	res := e.pushReq(t, req)
	assert.True(t, res.TakenOver, res.Message)
	ti, err := e.db.GetTorrentBySiteAndID("mteam", "1305192")
	require.NoError(t, err)
	assert.True(t, ti.PauseOnFreeEnd)
	assert.NotNil(t, ti.PausePlannedAt, "按这次的免费结束时间计划暂停")
}

// 等删除锁的时候刷流记录交还给了用户（点了保留）：不再是刷流的种子，照旧按下载器里已有的处理，不挪、不改。
func TestTakeOverHandedBackWhileWaiting(t *testing.T) {
	e := newTakeoverEnv(t)
	e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "", "uploading")
	mu := RemovalMutex()
	mu.Lock()
	beforeRemovalWait = func() {
		_, err := models.NewBrushRepository(e.db.DB).EndActiveByHash(e.dlID, e.hash, "在种子列表点了「保留」，交还给用户", time.Now())
		assert.NoError(t, err)
		mu.Unlock()
	}
	t.Cleanup(func() { beforeRemovalWait = nil })

	res := e.push(t, "/tv")
	assert.True(t, res.Skipped)
	assert.False(t, res.TakenOver)
	assert.Equal(t, "种子已存在于下载器中", res.Message)
	assert.Empty(t, e.qb.got())
}

// 删除锁一直被占着（自动删种一轮删很多种子）：等满时限就不接，推送算没成，下一轮再试。
func TestTakeOverLockTimeout(t *testing.T) {
	e := newTakeoverEnv(t)
	bt := e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "", "uploading")
	takeOverWait = 50 * time.Millisecond
	released := make(chan struct{})
	afterAbandonedLock = func() { close(released) }
	t.Cleanup(func() { afterAbandonedLock = nil })
	mu := RemovalMutex()
	mu.Lock()
	res := e.push(t, "/tv")
	mu.Unlock()
	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("放弃等锁以后没有放掉删除锁")
	}
	assert.False(t, res.Success)
	assert.Equal(t, "下载器里已经有这个种子，刷流在用它；等删除锁超时，这次没有接过来", res.Message)
	assert.Empty(t, e.qb.got())
	assert.Equal(t, models.BrushTorrentActive, e.brushState(t, bt.ID).State)
}

// failQuery 让满足 match 的查询（含 Count）报 disk I/O error，测试结束时去掉。
func failQuery(t *testing.T, db *gorm.DB, name string, match func(*gorm.Statement) bool) {
	t.Helper()
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(name, func(tx *gorm.DB) {
		if match(tx.Statement) {
			_ = tx.AddError(errors.New("disk I/O error"))
		}
	}))
	t.Cleanup(func() { _ = db.Callback().Query().Remove(name) })
}

// whereHas 报告查询条件里有没有 needle（按条件的 SQL 文本找）。
func whereHas(st *gorm.Statement, needle string) bool {
	c, ok := st.Clauses["WHERE"]
	return ok && strings.Contains(fmt.Sprint(c.Expression), needle)
}

// 接管要读的几样读不出来：查不清就不接（推送算没成，下载器一个改动都不发，刷流记录不动），说明里写读哪一样失败；
// 种子已经接过来以后种子记录建不了，照样报接管成功、写明（刷流记录已经交还，不会再删它）。
func TestTakeOverReadFailures(t *testing.T) {
	const name = "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv"
	t.Run("读不到辅种的原种子是不是刷流推的", func(t *testing.T) {
		e := newTakeoverEnv(t)
		src := "eeee000000000000000000000000000000000009"
		require.NoError(t, e.db.DB.Create(&models.ReseedRecord{
			InfoHash: e.hash, SiteName: "mteam", SourceHash: src, DownloaderID: e.dlID, State: models.ReseedDone,
		}).Error)
		e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "IYUU", "uploading")
		failQuery(t, e.db.DB, "test:fail_brush_source", func(st *gorm.Statement) bool { return whereHas(st, "download_source = ?") })

		res := e.push(t, "/tv")
		assert.False(t, res.Success)
		assert.False(t, res.TakenOver)
		assert.Equal(t, "下载器里已经有这个种子，查不出是不是刷流的（读取种子记录失败: disk I/O error），这次没有推送", res.Message,
			"查不清原种子是不是刷流的：不当成用户自己的种子跳过，也不接")
		assert.Empty(t, e.qb.got())
	})
	t.Run("读不到进行中的辅种任务", func(t *testing.T) {
		e := newTakeoverEnv(t)
		bt := e.brushHolds(t, false)
		e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush", "uploading")
		failQuery(t, e.db.DB, "test:fail_reseed_busy", func(st *gorm.Statement) bool {
			return st.TableExpr != nil && st.TableExpr.SQL == "reseed_records AS r"
		})

		res := e.push(t, "/tv")
		assert.False(t, res.Success)
		assert.Equal(t, "下载器里已经有这个种子，刷流任务「mt刷流」在做这个种子；读取进行中的辅种任务失败: disk I/O error，这次没有接过来", res.Message)
		assert.Empty(t, e.qb.got(), "看不出有没有辅种任务要用它的数据：不挪")
		assert.Equal(t, models.BrushTorrentActive, e.brushState(t, bt.ID).State)
	})
	t.Run("读不到刷流暂停过没有", func(t *testing.T) {
		e := newTakeoverEnv(t)
		bt := e.brushHolds(t, true)
		e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush", "pausedUP")
		failQuery(t, e.db.DB, "test:fail_paused", func(st *gorm.Statement) bool { return whereHas(st, "paused_at IS NOT NULL") })

		res := e.push(t, "/tv")
		assert.False(t, res.Success)
		assert.Equal(t, "下载器里已经有这个种子，刷流任务「mt刷流」在做这个种子；读取刷流种子失败: disk I/O error，这次没有接过来", res.Message)
		assert.Empty(t, e.qb.got(), "不知道要不要先恢复：不恢复、不挪（接过来以后停着的就没人恢复了）")
		assert.Equal(t, "pausedUP", e.qb.field(e.hash, "state"))
		assert.Equal(t, models.BrushTorrentActive, e.brushState(t, bt.ID).State)
	})
	t.Run("种子记录建不了", func(t *testing.T) {
		e := newTakeoverEnv(t)
		bt := e.brushHolds(t, false)
		e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush", "uploading")
		const cb = "test:fail_upsert"
		require.NoError(t, e.db.DB.Callback().Create().Before("gorm:create").Register(cb, func(tx *gorm.DB) {
			if _, ok := tx.Statement.Model.(*models.TorrentInfo); ok {
				_ = tx.AddError(errors.New("disk I/O error"))
			}
		}))
		t.Cleanup(func() { _ = e.db.DB.Callback().Create().Remove(cb) })

		res := e.push(t, "/tv")
		assert.True(t, res.TakenOver)
		assert.True(t, res.Success)
		assert.Equal(t, "刷流任务「mt刷流」在做这个种子，接了过来：移到 /tv，分类改成「追剧」（种子记录没更新：保存种子记录失败: disk I/O error）", res.Message)
		assert.Equal(t, "/tv", e.qb.field(e.hash, "save_path"))
		assert.Equal(t, models.BrushTorrentGone, e.brushState(t, bt.ID).State, "种子已经挪进追剧的目录：刷流记录照样交还")
		ti, err := e.db.GetTorrentBySiteAndID("mteam", "1305192")
		require.NoError(t, err)
		assert.Equal(t, models.DownloadSourceBrush, ti.DownloadSource, "记账没写成：种子记录还是刷流的")
	})
}

// 等删除锁的时候库坏了（锁里重新读辅种记录、刷流记录读不出来）：不接，说明写读哪一样失败，下载器一个改动都不发。
func TestTakeOverRereadFailsInsideLock(t *testing.T) {
	const name = "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv"
	for _, c := range []struct {
		name  string
		table any
		msg   string
	}{
		{name: "辅种记录", table: &models.ReseedRecord{}, msg: "下载器里已经有这个种子，查不出是不是刷流的（读取辅种记录失败: "},
		{name: "刷流记录", table: &models.BrushTorrent{}, msg: "下载器里已经有这个种子，查不出是不是刷流的（读取刷流种子失败: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTakeoverEnv(t)
			e.brushHolds(t, false)
			e.qb.add(e.hash, name, "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush", "uploading")
			mu := RemovalMutex()
			mu.Lock()
			beforeRemovalWait = func() {
				// 锁外那一次已经读完、认出是刷流的：这时库坏了，锁里重读出错
				assert.NoError(t, e.db.DB.Migrator().DropTable(c.table))
				mu.Unlock()
			}
			t.Cleanup(func() { beforeRemovalWait = nil })

			res := e.push(t, "/tv")
			assert.False(t, res.Success)
			assert.False(t, res.TakenOver)
			assert.True(t, strings.HasPrefix(res.Message, c.msg), res.Message)
			assert.True(t, strings.HasSuffix(res.Message, "），这次没有推送"), res.Message)
			assert.Empty(t, e.qb.got())
		})
	}
}

// 读不到刷流任务的名字（任务已经删了）：说明里不写任务名，照样接过来。
func TestTakeOverWithoutTaskName(t *testing.T) {
	e := newTakeoverEnv(t)
	bt := e.brushHolds(t, false)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "pt-tools-brush", "uploading")
	require.NoError(t, e.db.DB.Unscoped().Delete(&models.BrushTask{}, e.task.ID).Error)

	res := e.push(t, "/tv")
	assert.True(t, res.TakenOver, res.Message)
	assert.Equal(t, "刷流任务在做这个种子，接了过来：移到 /tv，分类改成「追剧」", res.Message)
	assert.Equal(t, models.BrushTorrentGone, e.brushState(t, bt.ID).State)
}
