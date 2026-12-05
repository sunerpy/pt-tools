package internal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	// failLocation、failCategory 为真时设保存路径、改分类回 409
	failLocation bool
	failCategory bool
	defaultPath  string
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
		switch r.URL.Path {
		case "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case "/api/v2/app/preferences":
			_ = json.NewEncoder(w).Encode(map[string]any{"save_path": q.defaultPath})
		case "/api/v2/torrents/properties":
			if q.find(r.URL.Query().Get("hash")) == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(`{"save_path":"/x"}`))
		case "/api/v2/torrents/info":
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
			if cur != nil {
				cur["tags"] = strings.Trim(cur["tags"].(string)+","+r.Form.Get("tags"), ",")
			}
		case "/api/v2/torrents/removeTags":
			call("removeTags " + hash + " " + r.Form.Get("tags"))
		case "/api/v2/torrents/resume", "/api/v2/torrents/start":
			call("resume " + hash)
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

func (e *takeoverEnv) push(t *testing.T, savePath string) *PushTorrentResult {
	t.Helper()
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "mteam", TorrentID: "1305192", TorrentData: e.data, Title: "Rising Turbulence S01E18 2160p MWeb",
		Category: "追剧", Tags: "追剧", SavePath: savePath, DownloaderID: e.dlID, Source: "subscription",
		Media: &PushMedia{Type: models.MediaKindTV, TMDBID: 339341, Season: 1}, TakeOverFor: "风生水起",
	})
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
	assert.Equal(t, []string{"追剧", "CMCT", "mteam", "自己的"}, takeOverLabels(tr, "追剧", "追剧, CMCT"))
	assert.Equal(t, []string{"mteam"}, takeOverLabels(downloader.Torrent{Tags: "SSDTMP,mteam"}, "", ""))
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
	require.NoError(t, setTakeOverLabels(dl, tr, "追剧", "追剧"))
	assert.Equal(t, []string{"追剧,mteam"}, dl.tags)

	dl = &labelDL{typ: downloader.DownloaderTransmission, fail: errors.New("RPC 失败")}
	err := setTakeOverLabels(dl, tr, "追剧", "")
	require.Error(t, err)
	assert.Equal(t, "分类与标签没改成：RPC 失败", err.Error())
}
