package internal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
)

// trCall 是假 Transmission 收到的一次改动类 RPC：方法与参数（JSON 解出来的原样）。
type trCall struct {
	Method string
	Args   map[string]any
}

// takeoverTR 是一个记得住状态的假 Transmission RPC：没带对 X-Transmission-Session-Id 的请求先回 409 和会话编号（同真的
// Transmission），torrent-get 按 ids（info hash 或数字编号）返回列表里的种子，torrent-set-location、torrent-set、torrent-start
// 改到列表里并按顺序记下来。
type takeoverTR struct {
	mu          sync.Mutex
	torrents    []map[string]any
	calls       []trCall
	downloadDir string
}

func (f *takeoverTR) add(id int, hash, name, dir string, status int, labels ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.torrents = append(f.torrents, map[string]any{
		"id": id, "hashString": hash, "name": name, "status": status, "percentDone": 1.0, "totalSize": 1024,
		"downloadDir": dir, "labels": labels,
	})
}

// pick 是 ids 指到的种子（ids 为空时是全部）。调用方拿着 f.mu。
func (f *takeoverTR) pick(ids any) []map[string]any {
	list, ok := ids.([]any)
	if !ok || len(list) == 0 {
		return f.torrents
	}
	var out []map[string]any
	for _, tor := range f.torrents {
		for _, id := range list {
			switch v := id.(type) {
			case string:
				if strings.EqualFold(v, tor["hashString"].(string)) {
					out = append(out, tor)
				}
			case float64:
				if int(v) == tor["id"].(int) {
					out = append(out, tor)
				}
			}
		}
	}
	return out
}

func (f *takeoverTR) got() []trCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]trCall(nil), f.calls...)
}

func (f *takeoverTR) field(id int, key string) any {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, tor := range f.torrents {
		if tor["id"].(int) == id {
			return tor[key]
		}
	}
	return nil
}

func (f *takeoverTR) server(t *testing.T) *httptest.Server {
	t.Helper()
	const sid = "takeover-session"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Transmission-Session-Id") != sid {
			w.Header().Set("X-Transmission-Session-Id", sid)
			w.WriteHeader(http.StatusConflict)
			return
		}
		var req struct {
			Method    string         `json:"method"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		args := map[string]any{}
		switch req.Method {
		case "session-get":
			args["download-dir"] = f.downloadDir
			args["version"] = "4.0.6"
		case "torrent-get":
			args["torrents"] = f.pick(req.Arguments["ids"])
		case "torrent-set-location", "torrent-set", "torrent-start", "torrent-stop", "torrent-remove", "torrent-add":
			f.calls = append(f.calls, trCall{Method: req.Method, Args: req.Arguments})
			for _, tor := range f.pick(req.Arguments["ids"]) {
				switch req.Method {
				case "torrent-set-location":
					tor["downloadDir"] = req.Arguments["location"]
				case "torrent-set":
					if l, ok := req.Arguments["labels"]; ok {
						tor["labels"] = l
					}
				case "torrent-start":
					tor["status"] = 6
				}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": "success", "arguments": args})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newTransmissionTakeoverEnv 同 newTakeoverEnv，只是下载器是一台假 Transmission（tr 里放种子）。
func newTransmissionTakeoverEnv(t *testing.T) (*takeoverEnv, *takeoverTR) {
	t.Helper()
	e := newTakeoverEnv(t)
	tr := &takeoverTR{downloadDir: "/data/downloads"}
	ds := models.DownloaderSetting{Name: "tr", Type: "transmission", URL: tr.server(t).URL, Enabled: true, AutoStart: true}
	require.NoError(t, global.GlobalDB.DB.Create(&ds).Error)
	task := &models.BrushTask{Name: "tr刷流", SiteName: "mteam", DownloaderID: ds.ID, Category: "SSDTMP"}
	require.NoError(t, models.NewBrushRepository(e.db.DB).SaveTask(task))
	e.dlID, e.task, e.qb = ds.ID, task, nil
	return e, tr
}

// Transmission 上从刷流接过来（经 PushTorrentToDownloader 走真实的 Transmission 客户端）：刷流暂停过的先 torrent-start，
// 再 torrent-set-location 带 move 把数据挪进追剧的目录（没填保存路径时用 session-get 的默认目录），最后 torrent-set 一次把
// labels 整份改写成「追剧的分类在前、追剧的标签、原来的非刷流标签」——原来的分类（第一个）与刷流的标签去掉。不单独改分类
// （Transmission 的改分类会把 labels 改成只剩一个）。刷流记录交还，种子记录改成追剧的。
func TestTakeOverOnTransmission(t *testing.T) {
	const name = "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv"
	for _, c := range []struct {
		name     string
		status   int // Transmission 的 status：0 停止，6 做种
		paused   bool
		savePath string
		dest     string
		started  bool
	}{
		{name: "刷流暂停过的先恢复，移到追剧的目录", status: 0, paused: true, savePath: "/medias/initial/Tv", dest: "/medias/initial/Tv", started: true},
		{name: "在做种的不用恢复，没填目录用默认目录", status: 6, savePath: "", dest: "/data/downloads"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, tr := newTransmissionTakeoverEnv(t)
			bt := e.brushHolds(t, c.paused)
			brushTag := models.BrushTaskTag(e.task.ID)
			tr.add(7, e.hash, name, "/tmpdir/SSDTMP", c.status, "SSDTMP", "mteam", "pt-tools-brush", brushTag, "自己的")

			req := e.request(c.savePath)
			req.Tags = "追剧,CMCT"
			res := e.pushReq(t, req)
			require.True(t, res.TakenOver, res.Message)
			assert.True(t, res.Success)
			assert.True(t, res.Skipped)
			assert.Equal(t, "刷流任务「tr刷流」在做这个种子，接了过来：移到 "+c.dest+"，分类改成「追剧」", res.Message)

			want := []trCall{}
			if c.started {
				want = append(want, trCall{Method: "torrent-start", Args: map[string]any{"ids": []any{float64(7)}}})
			}
			want = append(want,
				trCall{Method: "torrent-set-location", Args: map[string]any{"ids": []any{float64(7)}, "location": c.dest, "move": true}},
				trCall{Method: "torrent-set", Args: map[string]any{"ids": []any{float64(7)}, "labels": []any{"追剧", "CMCT", "mteam", "自己的"}}},
			)
			assert.Equal(t, want, tr.got(), "数据挪走（move）而不是只改记录的位置；labels 只改写一次，没有加种")
			assert.Equal(t, c.dest, tr.field(7, "downloadDir"))
			assert.Equal(t, []any{"追剧", "CMCT", "mteam", "自己的"}, tr.field(7, "labels"))

			got := e.brushState(t, bt.ID)
			assert.Equal(t, models.BrushTorrentGone, got.State, "刷流记录交还：刷流不再删它")
			assert.Equal(t, "交给追剧「风生水起」：移到 "+c.dest, got.RemoveReason)
			ti, err := e.db.GetTorrentBySiteAndID("mteam", "1305192")
			require.NoError(t, err)
			assert.Equal(t, "subscription", ti.DownloadSource)
			assert.Equal(t, "追剧", ti.Category)
			assert.Equal(t, "追剧,CMCT", ti.Tag)
		})
	}
}

// 刷流任务没设分类（BrushTask.Category 默认为空）：加种时 labels 的第一个是站点名，接过来以后站点名留着，和 qBittorrent 一样。
func TestTakeOverOnTransmissionKeepsSiteLabel(t *testing.T) {
	e, tr := newTransmissionTakeoverEnv(t)
	require.NoError(t, e.db.DB.Model(e.task).Update("category", "").Error)
	e.brushHolds(t, false)
	brushTag := models.BrushTaskTag(e.task.ID)
	tr.add(7, e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", 6, "mteam", "pt-tools-brush", brushTag)

	res := e.push(t, "/medias/initial/Tv")
	require.True(t, res.TakenOver, res.Message)
	assert.Equal(t, []any{"追剧", "mteam"}, tr.field(7, "labels"), "站点名不当成分类去掉")
}

// Transmission 上同一位置还有用着同一个文件的辅种（文件列表经 torrent-get 的 files 读）：不接，一个改动都不发。
func TestTakeOverOnTransmissionRefusesSharedFile(t *testing.T) {
	const name = "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv"
	e, tr := newTransmissionTakeoverEnv(t)
	bt := e.brushHolds(t, false)
	tr.add(7, e.hash, name, "/tmpdir/SSDTMP", 6, "SSDTMP", "mteam", "pt-tools-brush")
	tr.add(8, "ffff000000000000000000000000000000000008", name, "/tmpdir/SSDTMP", 6, "IYUU")
	tr.mu.Lock()
	for _, tor := range tr.torrents {
		tor["files"] = []map[string]any{{"name": name, "length": 1024, "bytesCompleted": 1024}}
	}
	tr.mu.Unlock()

	res := e.push(t, "/medias/initial/Tv")
	assert.False(t, res.Success)
	assert.False(t, res.TakenOver)
	assert.Equal(t, "下载器里已经有这个种子，刷流任务「tr刷流」在做这个种子，和另外 1 个种子用着同一份数据（辅种与原种子），挪走会弄坏它们，这次没有接过来", res.Message)
	assert.Empty(t, tr.got())
	assert.Equal(t, "/tmpdir/SSDTMP", tr.field(7, "downloadDir"))
	assert.Equal(t, models.BrushTorrentActive, e.brushState(t, bt.ID).State)
}
