package internal

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 共享推送里的门禁与先暂停加入（docs/design/free-expiry-safety.md 附录 B.2.5–B.2.7、B.2.15）。

// stepClock 是每读一次就前进 step 的时钟（模拟等锁、读空间花掉的时间）。
type stepClock struct {
	mu   sync.Mutex
	now  time.Time
	step time.Duration
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.now
	c.now = c.now.Add(c.step)
	return t
}

func pushRig(t *testing.T, names ...string) *rssRig {
	t.Helper()
	r := newRSSRig(t, names...)
	t.Cleanup(SwapPushDownloaderFactory(func(s models.DownloaderSetting) (downloader.Downloader, error) { return r.dls[s.Name], nil }))
	return r
}

func untilSnap(verified, end time.Time) *v2.PromotionSnapshot {
	return &v2.PromotionSnapshot{Level: v2.DiscountFree, Validity: v2.FreeUntil, EndsAt: &end, VerifiedAt: verified}
}

// 磁盘检查以后等待跨过了免费边界：归还预留、拒绝，下载器 Add 调用为 0。
func TestPush_RecheckAfterGatesRejectsAndReleases(t *testing.T) {
	r := pushRig(t)
	require.NoError(t, core.NewConfigStore(r.db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: r.base, DefaultIntervalMinutes: 10, CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 10,
	}))
	start := time.Now()
	// 第一次判定时剩 6 分钟（> 5 分钟余量），每读一次时钟前进 2 分钟：等到真正加入前只剩 4 分钟
	clock := &stepClock{now: start, step: 2 * time.Minute}
	end := start.Add(6 * time.Minute)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "rc1", TorrentData: roundTorrentBytes("rc1"), DownloaderID: r.dlID("qb"),
		Policy:   AdmissionPolicy{RequireFree: true, SafetyMargin: 5 * time.Minute, SourceKind: SourceKindManual, AttemptStart: start, Clock: clock.Now},
		Snapshot: untilSnap(start, end),
	})
	require.NoError(t, err)
	assert.False(t, res.Success)
	assert.Equal(t, PushStatusRejectedExpired, res.Status)
	assert.Empty(t, r.dls["qb"].addCalls(), "跨过边界以后不加入")
	assert.Zero(t, GetDiskBudget().Reserved(), "归还了磁盘预留")
}

// 承诺到期暂停、结束时间可信：先暂停加入、登记监控，记账成功后才开始；记账失败时保持暂停并如实返回。
// 推送往下载器里加了种子以后，推送前辅种丢掉那台下载器的种子列表缓存，下一次检查（例如紧接着的另一个刷流任务）现读，
// 看得到刚加的这份数据；加入报错时也丢（响应超时但其实加进去了）。门禁拒绝、预检就发现已经有了时没有加入，不丢（#933 刷流评审）。
func TestPush_ForgetsPushReseedListAfterAdd(t *testing.T) {
	r := pushRig(t)
	f := &forgetReseeder{}
	withReseeder(t, f)
	req := func(id string) PushTorrentRequest {
		return PushTorrentRequest{
			SiteID: "springsunday", TorrentID: id, TorrentData: roundTorrentBytes(id), DownloaderID: r.dlID("qb"),
			Policy: AdmissionPolicy{SourceKind: SourceKindManual},
		}
	}
	res, err := PushTorrentToDownloader(context.Background(), req("fl1"))
	require.NoError(t, err)
	require.Equal(t, PushStatusPushed, res.Status)
	assert.Equal(t, []uint{r.dlID("qb")}, f.forgot)

	res, err = PushTorrentToDownloader(context.Background(), req("fl1"))
	require.NoError(t, err)
	require.Equal(t, PushStatusDuplicate, res.Status)
	assert.Len(t, f.forgot, 1, "预检就发现已经有了：没有加入")

	t.Cleanup(SwapPushDownloaderFactory(func(s models.DownloaderSetting) (downloader.Downloader, error) {
		return &addTimeoutDL{fakeDL: r.dls[s.Name]}, nil
	}))
	_, err = PushTorrentToDownloader(context.Background(), req("fl2"))
	require.ErrorContains(t, err, "推送种子失败")
	assert.Equal(t, []uint{r.dlID("qb"), r.dlID("qb")}, f.forgot, "加入报错也丢")
}

// addTimeoutDL 加入时报超时（下载器可能其实收下了）。
type addTimeoutDL struct{ *fakeDL }

func (d *addTimeoutDL) AddTorrentFileEx([]byte, downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	return downloader.AddTorrentResult{}, context.DeadlineExceeded
}

func TestPush_PausePromisedBookkeeping(t *testing.T) {
	t.Run("记账成功后开始", func(t *testing.T) {
		r := pushRig(t)
		var scheduled []string
		RegisterTorrentScheduler(func(ti models.TorrentInfo) { scheduled = append(scheduled, ti.TorrentID) })
		t.Cleanup(func() { RegisterTorrentScheduler(nil) })
		now := time.Now()
		res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
			SiteID: "springsunday", TorrentID: "pp1", TorrentData: roundTorrentBytes("pp1"), DownloaderID: r.dlID("qb"),
			Policy:   AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindManual, AttemptStart: now},
			Snapshot: untilSnap(now, now.Add(3*time.Hour)),
		})
		require.NoError(t, err)
		assert.Equal(t, PushStatusPushed, res.Status)
		adds := r.dls["qb"].addCalls()
		require.Len(t, adds, 1)
		assert.True(t, adds[0].AddAtPaused)
		assert.Len(t, r.dls["qb"].resumeCalls(), 1)
		assert.Equal(t, []string{"pp1"}, scheduled)
		ti := r.record("pp1")
		assert.Nil(t, ti.PushPendingAt, "记账成功清掉推送标记")
		require.NotNil(t, ti.PausePlannedAt)
	})

	t.Run("记账失败保持暂停", func(t *testing.T) {
		r := pushRig(t)
		failBookkeeping(t, r.db.DB)
		now := time.Now()
		res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
			SiteID: "springsunday", TorrentID: "pp2", TorrentData: roundTorrentBytes("pp2"), DownloaderID: r.dlID("qb"),
			Policy:   AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindManual, AttemptStart: now},
			Snapshot: untilSnap(now, now.Add(3*time.Hour)),
		})
		require.NoError(t, err)
		assert.True(t, res.Success, "已经加进下载器，不能报推送失败")
		assert.Equal(t, PushStatusMonitorDegraded, res.Status)
		assert.Contains(t, res.Message, "保持暂停")
		assert.Empty(t, r.dls["qb"].resumeCalls(), "记账没写成就不开始")
		assert.NotNil(t, r.record("pp2").PushPendingAt, "推送标记留着，对账按哈希补记账")
	})
}

// failBookkeeping 让加入后的记账 UPDATE 失败（写任务编号的那一条）。
func failBookkeeping(t *testing.T, db *gorm.DB) {
	t.Helper()
	const name = "test:fail_bookkeeping"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(name, func(tx *gorm.DB) {
		if cols, ok := tx.Statement.Dest.(map[string]any); ok {
			if _, has := cols["downloader_task_id"]; has {
				_ = tx.AddError(errors.New("disk I/O error"))
			}
		}
	}))
	t.Cleanup(func() { _ = db.Callback().Update().Remove(name) })
}

// 同一个种子正在另一个下载器里受到期监控：不再推到第二个下载器（按哈希也认得出）。
func TestPush_RejectsSecondMonitoredPlacement(t *testing.T) {
	r := pushRig(t, "qb-a", "qb-b")
	idA, idB := r.dlID("qb-a"), r.dlID("qb-b")
	data := roundTorrentBytes("mp1")
	now := time.Now()
	_, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "guid-mp1", TorrentData: data, DownloaderID: idA,
		Policy:   AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindRSS, AttemptStart: now},
		Snapshot: untilSnap(now, now.Add(3*time.Hour)),
	})
	require.NoError(t, err)
	require.Len(t, r.dls["qb-a"].addCalls(), 1)

	// 通知按钮按详情编号推同一个种子到另一个下载器
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "77", TorrentData: data, DownloaderID: idB,
		Policy: AdmissionPolicy{SourceKind: SourceKindRSSNotify},
	})
	require.NoError(t, err)
	assert.Equal(t, PushStatusRejectedPlacement, res.Status)
	assert.Empty(t, r.dls["qb-b"].addCalls())
	ti := r.record("guid-mp1")
	require.NotNil(t, ti.DownloaderID)
	assert.Equal(t, idA, *ti.DownloaderID, "原来的下载器与任务编号不被覆盖")
}

// sameSecondLater 是用例里「标记与任务加入在同一秒、标记在后」的记号。
const sameSecondLater = time.Duration(-1 << 62)

// RSS 暂存推送发现下载器里已有：是上次暂停加入、记账没写成的（记录上留着推送标记），补记账后按设置开始；
// 下载器里原本就有的只记账，不改它的运行状态。
func TestPush_AdoptExisting(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pending bool
		// markAfterAdd 是推送标记相对任务加入时间的偏移：正数是没清掉的旧标记（加入时下载器说原本就有、清标记又失败）
		markAfterAdd time.Duration
		resumes      int
		untilEnd     time.Duration // 免费还剩多久；为零时 3 小时
		// ours 是这个任务是上一次自己加的：记账按新加的写（不算系统暂停、还没下完）
		ours bool
	}{
		{"上次加入、记账没写成", true, -time.Second, 1, 0, true},
		{"下载器里原本就有", false, 0, 0, 0, false},
		{"旧标记、任务早就在了", true, 10 * time.Minute, 0, 0, false},
		{"旧标记、任务在标记前半分钟加入", true, 30 * time.Second, 0, 0, false},
		{"任务与标记在同一秒、分不清先后", true, sameSecondLater, 0, 0, false},
		{"上次加入、记账没写成，计划暂停时刻马上就到", true, -time.Second, 0, 30 * time.Second, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pushRig(t)
			dlID := r.dlID("qb")
			data := roundTorrentBytes("ad-" + tc.name)
			res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
				SiteID: "springsunday", TorrentID: "ad", TorrentData: data, DownloaderID: dlID,
			})
			require.NoError(t, err)
			require.True(t, res.Success)
			// 上一份在免费结束时被系统暂停过、告警过：标记都还在
			cols := map[string]any{
				"is_pushed": false, "downloader_task_id": "", "is_paused_by_system": true, "pause_reason": "免费期结束",
				"is_completed": true, "free_end_alerted_at": time.Now().Add(-time.Hour),
			}
			if tc.pending {
				h := hashOfBytes(t, data)
				at := r.dls["qb"].addedAt[h]
				mark := at.Add(tc.markAfterAdd)
				if tc.markAfterAdd == sameSecondLater {
					mark = time.Unix(at.Unix(), 900_000_000) // 与任务加入同一秒、在它之后
				}
				cols["push_pending_at"] = mark
			}
			require.NoError(t, global.GlobalDB.DB.Model(&models.TorrentInfo{}).Where("torrent_id = ?", "ad").Updates(cols).Error)

			now := time.Now()
			untilEnd := cmp.Or(tc.untilEnd, 3*time.Hour)
			info := &DownloaderInfo{ID: dlID, Name: "qb", AutoStart: true}
			res, err = pushTorrent(context.Background(), pushTarget{ID: info.ID, Name: info.Name, AutoStart: true},
				func() (downloader.Downloader, error) { return r.dls["qb"], nil },
				PushTorrentRequest{
					SiteID: "springsunday", TorrentID: "ad", TorrentData: data, DownloaderID: dlID,
					Policy:        AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindRSS, AttemptStart: now},
					Snapshot:      untilSnap(now, now.Add(untilEnd)),
					AdoptExisting: true, KeepRecord: true,
				})
			require.NoError(t, err)
			assert.Equal(t, PushStatusDuplicate, res.Status)
			assert.Len(t, r.dls["qb"].addCalls(), 1, "没有再加一次")
			assert.Len(t, r.dls["qb"].resumeCalls(), tc.resumes)
			ti := r.record("ad")
			assert.True(t, pushedOf(ti))
			assert.Nil(t, ti.PushPendingAt)
			assert.True(t, ti.PauseOnFreeEnd)
			assert.Nil(t, ti.FreeEndAlertedAt, "重新登记到期处理：告警重新算")
			if tc.ours {
				assert.False(t, ti.IsPausedBySystem, "上一次自己加的：和新加的一样，免费结束的监控看它")
				assert.False(t, ti.IsCompleted)
				return
			}
			assert.True(t, ti.IsPausedBySystem, "下载器里原本就有的：暂停标记不动")
			assert.True(t, ti.IsCompleted)
		})
	}
}

// 预检查没查到、加入时下载器才说已经有了：RSS 暂存推送照样记账、登记监控，不改那个已有任务的运行状态。
func TestPush_AddTimeDuplicateIsAdopted(t *testing.T) {
	r := pushRig(t)
	dlID := r.dlID("qb")
	data := roundTorrentBytes("dup-at-add")
	h := hashOfBytes(t, data)
	r.dls["qb"].dupOnAdd = map[string]bool{h: true}
	require.NoError(t, global.GlobalDB.DB.Create(&models.TorrentInfo{SiteName: "springsunday", TorrentID: "dup", TorrentHash: &h}).Error)
	var scheduled []string
	RegisterTorrentScheduler(func(ti models.TorrentInfo) { scheduled = append(scheduled, ti.TorrentID) })
	t.Cleanup(func() { RegisterTorrentScheduler(nil) })

	now := time.Now()
	res, err := pushTorrent(context.Background(), pushTarget{ID: dlID, Name: "qb", AutoStart: true},
		func() (downloader.Downloader, error) { return r.dls["qb"], nil },
		PushTorrentRequest{
			SiteID: "springsunday", TorrentID: "dup", TorrentData: data, DownloaderID: dlID,
			Policy:        AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindRSS, AttemptStart: now},
			Snapshot:      untilSnap(now, now.Add(3*time.Hour)),
			AdoptExisting: true, KeepRecord: true,
		})
	require.NoError(t, err)
	assert.Equal(t, PushStatusDuplicate, res.Status)
	ti := r.record("dup")
	assert.True(t, pushedOf(ti), "记账了")
	assert.Equal(t, h, ti.DownloaderTaskID)
	assert.Nil(t, ti.PushPendingAt)
	assert.Equal(t, []string{"dup"}, scheduled, "登记了到期监控")
	assert.Empty(t, r.dls["qb"].resumeCalls(), "不是这次加入的，不改它的运行状态")
}

// blockingDL 在加入时停住，直到放行（用来让两次推送重叠）。
type blockingDL struct {
	*fakeDL
	entered chan struct{}
	release chan struct{}
}

func (b *blockingDL) AddTorrentFileEx(data []byte, opt downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	close(b.entered)
	<-b.release
	return b.fakeDL.AddTorrentFileEx(data, opt)
}

// 同一个种子同时推到两个下载器（都承诺到期暂停）：第二次等第一次记完账再判，被拒绝，不会两边各加一份。
func TestPush_ConcurrentPlacementsSerialized(t *testing.T) {
	r := newRSSRig(t, "qb-a", "qb-b")
	idA, idB := r.dlID("qb-a"), r.dlID("qb-b")
	blockA := &blockingDL{fakeDL: r.dls["qb-a"], entered: make(chan struct{}), release: make(chan struct{})}
	t.Cleanup(SwapPushDownloaderFactory(func(s models.DownloaderSetting) (downloader.Downloader, error) {
		if s.Name == "qb-a" {
			return blockA, nil
		}
		return r.dls[s.Name], nil
	}))
	data := roundTorrentBytes("race1")
	now := time.Now()
	push := func(dlID uint, id string) (*PushTorrentResult, error) {
		return PushTorrentToDownloader(context.Background(), PushTorrentRequest{
			SiteID: "springsunday", TorrentID: id, TorrentData: data, DownloaderID: dlID,
			Policy:   AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindManual, AttemptStart: now},
			Snapshot: untilSnap(now, now.Add(3*time.Hour)),
		})
	}
	doneA := make(chan error, 1)
	go func() { _, err := push(idA, "race1"); doneA <- err }()
	<-blockA.entered // A 已经过了检查、正在加入

	type out struct {
		res *PushTorrentResult
		err error
	}
	doneB := make(chan out, 1)
	go func() { res, err := push(idB, "race1"); doneB <- out{res, err} }()
	select {
	case o := <-doneB:
		t.Fatalf("B 没有等 A 记完账就判定了: %+v %v", o.res, o.err)
	case <-time.After(100 * time.Millisecond): // B 在等同一个种子的锁
	}
	close(blockA.release)
	require.NoError(t, <-doneA)
	o := <-doneB
	require.NoError(t, o.err)
	assert.Equal(t, PushStatusRejectedPlacement, o.res.Status)
	assert.Empty(t, r.dls["qb-b"].addCalls(), "第二个下载器没有收到")
	ti := r.record("race1")
	require.NotNil(t, ti.DownloaderID)
	assert.Equal(t, idA, *ti.DownloaderID)
}

// 另一个下载器的加入还在补记账（推送标记还在）：也算一处受监控的加入，不再推到第二个下载器。
func TestPush_PendingPlacementBlocksSecondDownloader(t *testing.T) {
	for _, age := range []time.Duration{5 * time.Minute, 40 * time.Minute} {
		r := pushRig(t, "qb-a", "qb-b")
		idA, idB := r.dlID("qb-a"), r.dlID("qb-b")
		// 标记再旧（下载器一直连不上、对账清不掉）也照样拦，直到对账补上记账或确认加入没发生
		pending := time.Now().Add(-age)
		require.NoError(t, global.GlobalDB.DB.Create(&models.TorrentInfo{
			SiteName: "springsunday", TorrentID: "pend", DownloaderID: &idA, DownloaderName: "qb-a",
			PauseOnFreeEnd: true, PushPendingAt: &pending,
		}).Error)
		res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
			SiteID: "springsunday", TorrentID: "pend", TorrentData: roundTorrentBytes("pend"), DownloaderID: idB,
			Policy: AdmissionPolicy{SourceKind: SourceKindManual},
		})
		require.NoError(t, err)
		assert.Equal(t, PushStatusRejectedPlacement, res.Status, "标记 %v 前写下", age)
		assert.Empty(t, r.dls["qb-b"].addCalls())
	}
}

// 写进库里的时间都换成本地时区：SQLite 按文本比较，同一列混着 UTC 与本地时间会差出几个小时。
func TestSnapshotColumnsUseLocalTime(t *testing.T) {
	end := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	cols := SnapshotColumns(v2.PromotionSnapshot{Level: v2.DiscountFree, Validity: v2.FreeUntil, EndsAt: &end, VerifiedAt: end.Add(-time.Hour)})
	got := cols["free_end_time"].(*time.Time)
	assert.True(t, got.Equal(end))
	assert.Equal(t, time.Local, got.Location())
	assert.Equal(t, time.Local, cols["free_verified_at"].(*time.Time).Location())
}

// 免费结束时删除还是暂停在推送时写进种子记录（免费结束监控之后只读记录，不读 RSS 当时的设置）：
// 只在承诺了到期处理时记成删除；记账没写成、先写推送标记的那条也带上。
func TestPush_RecordsFreeEndDelete(t *testing.T) {
	push := func(t *testing.T, r *rssRig, id string, policy AdmissionPolicy) {
		t.Helper()
		now := time.Now()
		policy.SourceKind, policy.AttemptStart = SourceKindManual, now
		res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
			SiteID: "springsunday", TorrentID: id, TorrentData: roundTorrentBytes(id), DownloaderID: r.dlID("qb"),
			Policy: policy, Snapshot: untilSnap(now, now.Add(3*time.Hour)),
		})
		require.NoError(t, err)
		require.True(t, res.Success, res.Message)
	}
	r := pushRig(t)
	push(t, r, "fd1", AdmissionPolicy{PauseOnFreeEnd: true, FreeEndDelete: true})
	push(t, r, "fd2", AdmissionPolicy{PauseOnFreeEnd: true})
	push(t, r, "fd3", AdmissionPolicy{FreeEndDelete: true})
	assert.True(t, r.record("fd1").FreeEndDelete, "到期删除")
	assert.False(t, r.record("fd2").FreeEndDelete, "到期暂停")
	assert.False(t, r.record("fd3").FreeEndDelete, "没承诺到期处理时不记删除")

	failBookkeeping(t, r.db.DB)
	push(t, r, "fd4", AdmissionPolicy{PauseOnFreeEnd: true, FreeEndDelete: true})
	ti := r.record("fd4")
	assert.NotNil(t, ti.PushPendingAt)
	assert.True(t, ti.FreeEndDelete, "推送标记随策略一起写下，对账补记账以后照它处理")
}

// RSS 的暂存推送：免费结束时删除的选择跟着本 RSS，只在开着免费结束处理时生效。
func TestStagedPolicy_FreeEndDelete(t *testing.T) {
	for _, c := range []struct{ pause, del, want bool }{{true, true, true}, {true, false, false}, {false, true, false}} {
		sp := &stagedPush{rss: models.RSSConfig{ID: 3, PauseOnFreeEnd: c.pause, FreeEndDelete: c.del}}
		p := sp.policyFor(models.TorrentInfo{}, 5)
		assert.Equal(t, c.pause, p.PauseOnFreeEnd)
		assert.Equal(t, c.want, p.FreeEndDelete, "pause=%v del=%v", c.pause, c.del)
	}
}

// 刷流推送被门禁拒绝（这里是同一个种子在另一个下载器里受到期监控）：原因不写进同一个站内编号的记录（那是别的入口的），
// 别的入口照旧写（#933 刷流评审）。
func TestPush_BrushRejectionKeepsOtherRecord(t *testing.T) {
	r := pushRig(t, "qb-a", "qb-b")
	idA, idB := r.dlID("qb-a"), r.dlID("qb-b")
	data := roundTorrentBytes("bp1")
	now := time.Now()
	_, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "88", TorrentData: data, DownloaderID: idA,
		Policy:   AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindFreeWatch, AttemptStart: now},
		Snapshot: untilSnap(now, now.Add(3*time.Hour)),
	})
	require.NoError(t, err)
	require.Len(t, r.dls["qb-a"].addCalls(), 1)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "88", TorrentData: data, DownloaderID: idB,
		Policy: AdmissionPolicy{SourceKind: SourceKindBrush}, ReseedCheck: ReseedCheckSkip,
	})
	require.NoError(t, err)
	require.Equal(t, PushStatusRejectedPlacement, res.Status)
	assert.Empty(t, r.record("88").LastError, "刷流不写别的入口的记录")

	res, err = PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "88", TorrentData: data, DownloaderID: idB,
		Policy: AdmissionPolicy{SourceKind: SourceKindManual},
	})
	require.NoError(t, err)
	require.Equal(t, PushStatusRejectedPlacement, res.Status)
	assert.Equal(t, res.Message, r.record("88").LastError, "别的入口照旧写")
}

// 目标下载器本身推不了（没有这台、没启用、连不上）的错误认得出来（网页改为辅种据此换下一台）；推送前辅种出错不算。
func TestIsPushTargetError(t *testing.T) {
	r := pushRig(t, "qb", "off")
	require.NoError(t, r.db.DB.Model(&models.DownloaderSetting{}).Where("id = ?", r.dlID("off")).Update("enabled", false).Error)
	req := func(id uint) PushTorrentRequest {
		return PushTorrentRequest{
			SiteID: "springsunday", TorrentID: "te1", TorrentData: roundTorrentBytes("te1"), DownloaderID: id,
			Policy: AdmissionPolicy{SourceKind: SourceKindManual}, ReseedCheck: ReseedCheckForce,
		}
	}
	for name, id := range map[string]uint{"没有这台": 9999, "没启用": r.dlID("off")} {
		_, err := PushTorrentToDownloader(context.Background(), req(id))
		require.Error(t, err, name)
		assert.True(t, IsPushTargetError(err), name)
	}
	t.Cleanup(SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) {
		return nil, errors.New("login failed")
	}))
	_, err := PushTorrentToDownloader(context.Background(), req(r.dlID("qb")))
	require.ErrorContains(t, err, "创建下载器实例失败: login failed")
	assert.True(t, IsPushTargetError(err), "连不上")

	t.Cleanup(SwapPushDownloaderFactory(func(s models.DownloaderSetting) (downloader.Downloader, error) { return r.dls[s.Name], nil }))
	withReseeder(t, &fakeReseeder{err: errors.New("读不到设置")})
	_, err = PushTorrentToDownloader(context.Background(), req(r.dlID("qb")))
	require.ErrorContains(t, err, "推送前辅种失败")
	assert.False(t, IsPushTargetError(err), "推送前辅种出错不算")
}

// 刷流推送写了自己的种子记录以后才被拒绝（加入前复查免费跨过了边界）：原因照常写进这条记录（是刷流自己的，#933 刷流评审）。
func TestPush_BrushRecheckRejectWritesOwnRecord(t *testing.T) {
	r := pushRig(t)
	require.NoError(t, core.NewConfigStore(r.db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: r.base, DefaultIntervalMinutes: 10, CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 10,
	}))
	start := time.Now()
	clock := &stepClock{now: start, step: 2 * time.Minute}
	end := start.Add(6 * time.Minute)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "rc2", TorrentData: roundTorrentBytes("rc2"), DownloaderID: r.dlID("qb"),
		Policy:      AdmissionPolicy{RequireFree: true, SafetyMargin: 5 * time.Minute, SourceKind: SourceKindBrush, AttemptStart: start, Clock: clock.Now},
		Snapshot:    untilSnap(start, end),
		ReseedCheck: ReseedCheckSkip,
	})
	require.NoError(t, err)
	require.Equal(t, PushStatusRejectedExpired, res.Status)
	assert.Equal(t, res.Message, r.record("rc2").LastError)
}

// 承诺到期暂停、这次没有资格快照的推送先写推送标记：加入以前不动资格列（加入时下载器可能说本来就有，那一份还要靠它受监控），
// 已经过去的免费结束时间等对账确认是这一次加的以后再丢掉（见 StaleFreeColumns）。
func TestPush_PendingMarkerKeepsFreeColumns(t *testing.T) {
	r := pushRig(t)
	ended := time.Now().Add(-48 * time.Hour)
	require.NoError(t, r.db.DB.Create(&models.TorrentInfo{SiteName: "springsunday", TorrentID: "pfe", IsFree: true, FreeEndTime: &ended}).Error)
	failBookkeeping(t, r.db.DB)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "pfe", TorrentData: roundTorrentBytes("pfe"), DownloaderID: r.dlID("qb"),
		Policy: AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindManual},
	})
	require.NoError(t, err)
	require.True(t, res.Success, res.Message)
	ti := r.record("pfe")
	assert.NotNil(t, ti.PushPendingAt, "记账没写成，标记留给对账")
	require.NotNil(t, ti.FreeEndTime, "加入以前不动")
	assert.True(t, ended.Equal(*ti.FreeEndTime))
	assert.True(t, ti.IsFree)
}
