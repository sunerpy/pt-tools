package internal

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

// 分享率保护在推送汇合点（pushTorrent）的拦截：已触发的站点不新增下载、不开始已加入的种子；转移、辅种放行；
// 持读锁的加种与触发并发时，加种要么在触发前完成（随后被暂停），要么被拒。

const (
	guardTestGiB = int64(1) << 30
	guardTestTiB = int64(1) << 40
)

// guardDL 是记得住种子状态的假下载器：加入、暂停、开始都改到列表里，可以并发调用。没用到的方法不实现（调到会 panic）。
type guardDL struct {
	downloader.Downloader
	mu       sync.Mutex
	torrents map[string]*downloader.Torrent
	adds     int
	resumes  []string
}

func newGuardDL() *guardDL { return &guardDL{torrents: map[string]*downloader.Torrent{}} }

func (d *guardDL) GetName() string                                          { return "qb" }
func (d *guardDL) GetType() downloader.DownloaderType                       { return downloader.DownloaderQBittorrent }
func (d *guardDL) Close() error                                             { return nil }
func (d *guardDL) GetClientFreeSpace(context.Context) (int64, error)        { return 1 << 50, nil }
func (d *guardDL) GetIncompletePendingBytes(context.Context) (int64, error) { return 0, nil }

func (d *guardDL) CheckTorrentExists(h string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.torrents[strings.ToLower(h)]
	return ok, nil
}

func (d *guardDL) AddTorrentFileEx(data []byte, opt downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	h, err := qbit.ComputeTorrentHash(data)
	if err != nil {
		return downloader.AddTorrentResult{}, err
	}
	h = strings.ToLower(h)
	state := downloader.TorrentDownloading
	if opt.AddAtPaused {
		state = downloader.TorrentPaused
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.adds++
	d.torrents[h] = &downloader.Torrent{ID: h, InfoHash: h, Name: h, State: state, DateAdded: time.Now().Unix()}
	return downloader.AddTorrentResult{Success: true, ID: h, Hash: h}, nil
}

func (d *guardDL) GetAllTorrents() ([]downloader.Torrent, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]downloader.Torrent, 0, len(d.torrents))
	for _, t := range d.torrents {
		out = append(out, *t)
	}
	return out, nil
}

func (d *guardDL) GetTorrent(id string) (downloader.Torrent, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if t, ok := d.torrents[strings.ToLower(id)]; ok {
		return *t, nil
	}
	return downloader.Torrent{}, downloader.ErrTorrentNotFound
}

func (d *guardDL) setState(ids []string, s downloader.TorrentState) {
	for _, id := range ids {
		if t, ok := d.torrents[strings.ToLower(id)]; ok {
			t.State = s
		}
	}
}

func (d *guardDL) PauseTorrents(ids []string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.setState(ids, downloader.TorrentPaused)
	return nil
}

func (d *guardDL) ResumeTorrent(id string) error { return d.ResumeTorrents([]string{id}) }

func (d *guardDL) ResumeTorrents(ids []string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.resumes = append(d.resumes, ids...)
	d.setState(ids, downloader.TorrentDownloading)
	return nil
}

func (d *guardDL) put(t downloader.Torrent) {
	d.mu.Lock()
	defer d.mu.Unlock()
	t.InfoHash = strings.ToLower(t.InfoHash)
	d.torrents[t.InfoHash] = &t
}

func (d *guardDL) state(h string) downloader.TorrentState {
	d.mu.Lock()
	defer d.mu.Unlock()
	if t, ok := d.torrents[strings.ToLower(h)]; ok {
		return t.State
	}
	return ""
}

func (d *guardDL) addCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.adds
}

func (d *guardDL) resumeCalls() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.resumes...)
}

// guardPushEnv 是真实数据库 + 一台假下载器（AutoStart，磁盘保护照默认开着）+ 装在进程里的分享率保护（删除锁用真的）。
type guardPushEnv struct {
	t    *testing.T
	db   *models.TorrentDB
	dl   *guardDL
	dlID uint
	g    *guard.Guard
	mu   sync.Mutex
	now  time.Time
}

func newGuardPushEnv(t *testing.T) *guardPushEnv {
	t.Helper()
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	ds := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true, AutoStart: true}
	require.NoError(t, db.DB.Create(&ds).Error)
	e := &guardPushEnv{t: t, db: db, dl: newGuardDL(), dlID: ds.ID, now: time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)}
	t.Cleanup(SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) { return e.dl, nil }))
	e.g = guard.New(guard.Config{
		DB: db.DB,
		Downloaders: func(context.Context) ([]guard.Downloader, []guard.DownloaderError, error) {
			return []guard.Downloader{{ID: ds.ID, Name: ds.Name, DL: e.dl}}, nil, nil
		},
		Resolver:    func() *v2.TrackerResolver { return v2.NewTrackerResolverFrom() },
		LockRemoval: LockRemoval,
		Now:         e.clock,
	})
	require.NoError(t, e.g.Load(context.Background()))
	t.Cleanup(guard.SwapDefault(e.g))
	return e
}

func (e *guardPushEnv) clock() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *guardPushEnv) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

// save 模拟一次站点用户信息保存（保护更新台账、写样本并评估）。
func (e *guardPushEnv) save(site string, up, down int64) {
	e.g.OnUserInfoSaved(context.Background(), site, v2.UserInfo{Site: site, Username: "u", Uploaded: up, Downloaded: down}, false)
}

// baseline 写基线样本并把时钟拨过一个窗口：下一次 burst 就触发。
func (e *guardPushEnv) baseline(site string) {
	e.save(site, 50*guardTestTiB, 10*guardTestTiB)
	e.advance(25 * time.Hour)
}

// burst 是盒子案例：一个窗口里计费下载多了 1.4 TiB，pt-tools 一点也解释不了。
func (e *guardPushEnv) burst(site string) {
	e.save(site, 50*guardTestTiB+512*guardTestGiB, 10*guardTestTiB+1434*guardTestGiB)
}

func (e *guardPushEnv) trip(site string) {
	e.t.Helper()
	e.baseline(site)
	e.burst(site)
	_, tripped := e.g.Tripped(site)
	require.True(e.t, tripped, "盒子案例应该触发")
}

func (e *guardPushEnv) push(req PushTorrentRequest) *PushTorrentResult {
	e.t.Helper()
	if req.DownloaderID == 0 {
		req.DownloaderID = e.dlID
	}
	res, err := PushTorrentToDownloader(context.Background(), req)
	require.NoError(e.t, err)
	require.NotNil(e.t, res)
	return res
}

func (e *guardPushEnv) record(site, id string) (models.TorrentInfo, bool) {
	var ti models.TorrentInfo
	require.NoError(e.t, e.db.DB.Where("site_name = ? AND torrent_id = ?", site, id).Limit(1).Find(&ti).Error)
	return ti, ti.ID != 0
}

func (e *guardPushEnv) pausedRows(site string) map[string]string {
	var rows []models.RatioGuardPaused
	require.NoError(e.t, e.db.DB.Where("site = ?", site).Find(&rows).Error)
	out := map[string]string{}
	for _, r := range rows {
		out[r.InfoHash] = r.State
	}
	return out
}

func manualPush(site, id string, data []byte) PushTorrentRequest {
	return PushTorrentRequest{
		SiteID: site, TorrentID: id, TorrentData: data, Title: id,
		Policy: AdmissionPolicy{SourceKind: SourceKindManual, SafetyMargin: MinSafetyMargin},
	}
}

// 已触发的站点：推送不加入下载器，回 PushStatusBlockedByGuard 与统一文字（网页、App、MCP、AI 助手、RSS 通知按钮、qB 兼容入口
// 都显示这一句），不为被拦的推送新建种子记录；已有记录的写上原因，刷流的不写（原因进刷流自己的运行记录）。别的站点照常推送。
func TestPushGuard_BlocksTrippedSite(t *testing.T) {
	e := newGuardPushEnv(t)
	e.trip("hdsky")

	data := makeSizedTorrentBytes(t, "guard-blocked", guardTestGiB)
	res := e.push(manualPush("hdsky", "101", data))
	assert.False(t, res.Success)
	assert.False(t, res.Skipped)
	assert.Equal(t, PushStatusBlockedByGuard, res.Status)
	assert.Equal(t, GuardBlockedMessage("hdsky"), res.Message)
	assert.Contains(t, res.Message, "全局设置 → 分享率保护")
	assert.Equal(t, *GuardBlockedResult("hdsky", hashOfBytes(t, data)), *res, "和 GuardBlockedResult 一致")
	assert.False(t, res.Status.IsFreeRejection(), "不算免费拒绝")
	assert.Zero(t, e.dl.addCount(), "没有加入下载器")
	_, ok := e.record("hdsky", "101")
	assert.False(t, ok, "被拦的推送不新建种子记录")

	// 等免费、RSS 这类已有记录的入口：写上原因（任务列表显示）
	require.NoError(t, e.db.DB.Create(&models.TorrentInfo{SiteName: "hdsky", TorrentID: "102", Title: "等免费"}).Error)
	res = e.push(PushTorrentRequest{
		SiteID: "hdsky", TorrentID: "102", TorrentData: makeSizedTorrentBytes(t, "guard-fw", guardTestGiB), Source: "free_watch",
		Policy: AdmissionPolicy{SourceKind: SourceKindFreeWatch, SafetyMargin: MinSafetyMargin},
	})
	assert.Equal(t, PushStatusBlockedByGuard, res.Status)
	ti, _ := e.record("hdsky", "102")
	assert.Equal(t, GuardBlockedMessage("hdsky"), ti.LastError)

	// 刷流：不写别的入口的记录
	require.NoError(t, e.db.DB.Create(&models.TorrentInfo{SiteName: "hdsky", TorrentID: "103", Title: "订阅的"}).Error)
	res = e.push(PushTorrentRequest{
		SiteID: "hdsky", TorrentID: "103", TorrentData: makeSizedTorrentBytes(t, "guard-brush", guardTestGiB), Source: "brush",
		Policy: AdmissionPolicy{SourceKind: SourceKindBrush, SafetyMargin: MinSafetyMargin},
	})
	assert.Equal(t, PushStatusBlockedByGuard, res.Status)
	ti, _ = e.record("hdsky", "103")
	assert.Empty(t, ti.LastError)
	assert.Zero(t, e.dl.addCount())

	res = e.push(manualPush("mteam", "201", makeSizedTorrentBytes(t, "guard-other-site", guardTestGiB)))
	assert.True(t, res.Success, res.Message)
	assert.Equal(t, PushStatusPushed, res.Status, "别的站点不受影响")
	assert.Equal(t, 1, e.dl.addCount())

	// 恢复以后照常推送
	_, err := e.g.Resume(context.Background(), "hdsky", guard.ResumeOptions{ResumeTorrents: true, By: guard.Actor{Channel: "web", User: "admin"}})
	require.NoError(t, err)
	res = e.push(manualPush("hdsky", "101", data))
	assert.True(t, res.Success, res.Message)
	assert.Equal(t, 2, e.dl.addCount())
}

// 转移与辅种（复用盘上的数据，不产生下载）放行；推送前辅种在保护之前（改为辅种不新增下载），所以触发的站点照样能改为辅种。
func TestPushGuard_TransferAndReseedPass(t *testing.T) {
	e := newGuardPushEnv(t)
	e.trip("hdsky")

	data := makeSizedTorrentBytes(t, "guard-transfer", guardTestGiB)
	res := e.push(PushTorrentRequest{
		SiteID: "hdsky", TorrentID: "301", TorrentData: data, ReuseExistingData: true, ForceSavePath: true, SavePath: "/data",
		Policy: AdmissionPolicy{SourceKind: SourceKindTransfer, SafetyMargin: MinSafetyMargin},
	})
	assert.True(t, res.Success, res.Message)
	assert.Equal(t, PushStatusPushed, res.Status)
	assert.Equal(t, downloader.TorrentPaused, e.dl.state(hashOfBytes(t, data)), "转移、辅种照旧暂停加入，校验完才开始")

	r := &fakeReseeder{res: PushReseedResult{Action: PushReseedQueued, DownloaderID: e.dlID, DownloaderName: "qb", Message: "已改为辅种"}}
	withReseeder(t, r)
	res = e.push(PushTorrentRequest{
		SiteID: "hdsky", TorrentID: "302", TorrentData: makeSizedTorrentBytes(t, "guard-reseed", guardTestGiB), ReseedCheck: ReseedCheckAuto,
		Policy: AdmissionPolicy{SourceKind: SourceKindRSS, SafetyMargin: MinSafetyMargin},
	})
	assert.Equal(t, PushStatusReseedQueued, res.Status, "推送前辅种先于保护：改为辅种不算新增下载")
	assert.Len(t, r.calls, 1)
	assert.Equal(t, 1, e.dl.addCount(), "只有转移那一个加进了下载器")
}

// RSS 补记账（上一次暂停加入、记账没写成）要开始种子时：站点已触发就不开始，种子保持暂停、记进保护暂停表，
// 照样记账（暂存文件可以清掉）；恢复保护时一并开始。没触发的站点照常开始。
func TestPushGuard_AdoptExistingDoesNotStart(t *testing.T) {
	e := newGuardPushEnv(t)
	adopt := func(site, id, name string) (*PushTorrentResult, string) {
		data := makeSizedTorrentBytes(t, name, guardTestGiB)
		h := hashOfBytes(t, data)
		earlier := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
		dlID := e.dlID
		require.NoError(t, e.db.DB.Create(&models.TorrentInfo{
			SiteName: site, TorrentID: id, TorrentHash: &h, DownloaderID: &dlID, DownloaderName: "qb",
			PauseOnFreeEnd: true, PushPendingAt: &earlier,
		}).Error)
		e.dl.put(downloader.Torrent{ID: h, InfoHash: h, Name: name, State: downloader.TorrentPaused, DateAdded: time.Now().Unix()})
		now := time.Now()
		return e.push(PushTorrentRequest{
			SiteID: site, TorrentID: id, TorrentData: data, Title: name, AdoptExisting: true, KeepRecord: true,
			Policy:   AdmissionPolicy{PauseOnFreeEnd: true, SafetyMargin: MinSafetyMargin, SourceKind: SourceKindRSS, AttemptStart: now},
			Snapshot: untilSnap(now, now.Add(10*time.Hour)),
		}), h
	}

	res, h := adopt("mteam", "401", "guard-adopt-ok")
	assert.True(t, res.Success)
	assert.Equal(t, []string{h}, e.dl.resumeCalls(), "没触发的站点：补记账后开始")

	e.trip("hdsky")
	res, h = adopt("hdsky", "402", "guard-adopt-held")
	assert.True(t, res.Success)
	assert.True(t, res.Skipped)
	assert.Equal(t, PushStatusDuplicate, res.Status, "记账照样补上")
	assert.Contains(t, res.Message, heldStartNote("hdsky"))
	assert.Len(t, e.dl.resumeCalls(), 1, "触发的站点不开始")
	assert.Equal(t, downloader.TorrentPaused, e.dl.state(h))
	assert.Equal(t, models.RatioGuardRowPaused, e.pausedRows("hdsky")[h], "记进保护暂停表")
	ti, _ := e.record("hdsky", "402")
	require.NotNil(t, ti.IsPushed)
	assert.True(t, *ti.IsPushed)

	out, err := e.g.Resume(context.Background(), "hdsky", guard.ResumeOptions{ResumeTorrents: true, By: guard.Actor{Channel: "web", User: "admin"}})
	require.NoError(t, err)
	assert.Equal(t, 1, out.Resumed)
	assert.Equal(t, downloader.TorrentDownloading, e.dl.state(h), "恢复保护时一并开始")
}

// 同步协议（-race）：几个推送一直在推同一个站点（一半是承诺到期暂停的：暂停加入、记账以后在同一把读锁里开始），
// 中途触发。每个推送要么在触发前加完（触发后的暂停扫描看得到、把它暂停），要么被拒；触发以后再没有新加入的。
func TestPushGuard_ConcurrentPushesVsTrip(t *testing.T) {
	e := newGuardPushEnv(t)
	e.baseline("hdsky")

	const workers, perWorker = 4, 25
	data := map[string][]byte{}
	for w := range workers {
		for i := range perWorker {
			id := fmt.Sprintf("w%d-%02d", w, i)
			data[id] = makeSizedTorrentBytes(t, "guard-race-"+id, guardTestGiB)
		}
	}
	var pushed, blocked atomic.Int64
	var wg sync.WaitGroup
	errs := make(chan error, workers*perWorker)
	for w := range workers {
		wg.Go(func() {
			for i := range perWorker {
				id := fmt.Sprintf("w%d-%02d", w, i)
				req := manualPush("hdsky", id, data[id])
				req.DownloaderID = e.dlID
				if w%2 == 1 {
					now := time.Now()
					req.Policy = AdmissionPolicy{PauseOnFreeEnd: true, SafetyMargin: MinSafetyMargin, SourceKind: SourceKindRSSNotify, AttemptStart: now}
					req.Snapshot = untilSnap(now, now.Add(10*time.Hour))
				}
				res, err := PushTorrentToDownloader(context.Background(), req)
				switch {
				case err != nil:
					errs <- fmt.Errorf("%s: %w", id, err)
				case res.Status == PushStatusPushed:
					pushed.Add(1)
				case res.Status == PushStatusBlockedByGuard:
					blocked.Add(1)
				default:
					errs <- fmt.Errorf("%s: 意外的结果 %s %s", id, res.Status, res.Message)
				}
			}
		})
	}
	require.Eventually(t, func() bool { return pushed.Load() >= 10 }, 30*time.Second, time.Millisecond)
	e.burst("hdsky")
	_, tripped := e.g.Tripped("hdsky")
	require.True(t, tripped)
	addsAtTrip := e.dl.addCount()
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	torrents, err := e.dl.GetAllTorrents()
	require.NoError(t, err)
	assert.EqualValues(t, pushed.Load(), len(torrents), "加进去的都是推送成功的")
	assert.Equal(t, addsAtTrip, e.dl.addCount(), "触发以后没有新加入的")
	rows := e.pausedRows("hdsky")
	for _, tt := range torrents {
		assert.Equal(t, downloader.TorrentPaused, tt.State, "触发前加完（含加完以后开始的）都被暂停扫描看到了：%s", tt.InfoHash)
		assert.Equal(t, models.RatioGuardRowPaused, rows[tt.InfoHash], tt.InfoHash)
	}
	assert.EqualValues(t, workers*perWorker, pushed.Load()+blocked.Load())
	res := e.push(manualPush("hdsky", "after", makeSizedTorrentBytes(t, "guard-race-after", guardTestGiB)))
	assert.Equal(t, PushStatusBlockedByGuard, res.Status, "触发以后的加种一律被拒")
	t.Logf("推送成功 %d 个，被拒 %d 个", pushed.Load(), blocked.Load())
}

// loadTrippedGuard 装一个只读库的保护，sites 在库里已经是触发状态（重启以后 Load 读回）。
func loadTrippedGuard(t *testing.T, db *models.TorrentDB, sites ...string) *guard.Guard {
	t.Helper()
	at := time.Now().Add(-time.Hour).UTC()
	for _, s := range sites {
		require.NoError(t, db.DB.Create(&models.RatioGuardState{
			Site: s, State: models.RatioGuardTripped, Signal: guard.SignalBillable, Reason: "测试", TrippedAt: &at,
		}).Error)
	}
	g := guard.New(guard.Config{DB: db.DB})
	require.NoError(t, g.Load(context.Background()))
	t.Cleanup(guard.SwapDefault(g))
	return g
}

// 追剧接管刷流停刷时段暂停的种子：站点已触发时照样接过来（移目录、改分类、交还刷流记录），但不恢复下载，
// 种子保持暂停、记进保护暂停表，结果说明写明。
func TestPushGuard_TakeOverKeepsPausedTorrentPaused(t *testing.T) {
	e := newTakeoverEnv(t)
	bt := e.brushHolds(t, true)
	e.qb.add(e.hash, "Rising.Turbulence.S01E18.2160p.WEB-DL-MWeb.mkv", "/tmpdir/SSDTMP", "SSDTMP", "mteam,pt-tools-brush,pt-brush-1", "pausedDL")
	loadTrippedGuard(t, e.db, "mteam")

	res := e.push(t, "/medias/initial/Tv")
	assert.True(t, res.Success, res.Message)
	assert.True(t, res.TakenOver)
	assert.True(t, strings.HasSuffix(res.Message, "；"+heldStartNote("mteam")), res.Message)
	assert.NotContains(t, e.qb.got(), "resume "+e.hash, "触发的站点不恢复下载")
	assert.Contains(t, e.qb.got(), "setLocation "+e.hash+" /medias/initial/Tv", "照样接过来")
	assert.Equal(t, models.BrushTorrentGone, e.brushState(t, bt.ID).State)

	var row models.RatioGuardPaused
	require.NoError(t, e.db.DB.Where("site = ? AND info_hash = ?", "mteam", e.hash).First(&row).Error)
	assert.Equal(t, models.RatioGuardRowPaused, row.State, "恢复保护时一并开始")
	assert.Equal(t, e.dlID, row.DownloaderID)
}
