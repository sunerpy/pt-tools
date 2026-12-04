package taskrecord

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/core"
	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
)

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := core.OpenTestDB(t)
	require.NoError(t, err)
	return db.DB
}

func ptr[T any](v T) *T { return &v }

// row 建一条任务记录；at 不为零时把入库、更新时间都改成它（UpdateColumns 不会把更新时间改回现在）。
func row(t *testing.T, db *gorm.DB, ti models.TorrentInfo, at time.Time) models.TorrentInfo {
	t.Helper()
	require.NoError(t, db.Create(&ti).Error)
	if !at.IsZero() {
		require.NoError(t, db.Model(&models.TorrentInfo{}).Where("id = ?", ti.ID).
			UpdateColumns(map[string]any{"created_at": at, "updated_at": at}).Error)
	}
	require.NoError(t, db.First(&ti, ti.ID).Error)
	return ti
}

func archived(t *testing.T, db *gorm.DB, a models.TorrentInfoArchive, at time.Time) models.TorrentInfoArchive {
	t.Helper()
	a.OriginalCreatedAt, a.OriginalUpdatedAt = at, at
	require.NoError(t, db.Create(&a).Error)
	return a
}

func exists(t *testing.T, db *gorm.DB, model any, id uint) bool {
	t.Helper()
	var n int64
	require.NoError(t, db.Model(model).Where("id = ?", id).Count(&n).Error)
	return n == 1
}

func presenceOf(p *Presence) PresenceFunc {
	return func(context.Context) (*Presence, error) { return p, nil }
}

func neverHeld(*models.TorrentInfo, int) bool { return false }

func TestRun_SelectedRecords(t *testing.T) {
	db := newDB(t)
	dl2 := uint(2)
	unpushed := row(t, db, models.TorrentInfo{SiteName: "hdsky", TorrentID: "1", Title: "没推送"}, time.Time{})
	inDL := row(t, db, models.TorrentInfo{SiteName: "hdsky", TorrentID: "2", Title: "还在下载器", IsPushed: ptr(true), TorrentHash: ptr("aaa")}, time.Time{})
	gone := row(t, db, models.TorrentInfo{SiteName: "hdsky", TorrentID: "3", Title: "种子已删", IsPushed: ptr(true), TorrentHash: ptr("bbb")}, time.Time{})
	pending := row(t, db, models.TorrentInfo{SiteName: "hdsky", TorrentID: "4", Title: "推送在记账", PushPendingAt: ptr(time.Now())}, time.Time{})
	disabled := row(t, db, models.TorrentInfo{
		SiteName: "hdsky", TorrentID: "5", Title: "下载器停用", IsPushed: ptr(true), TorrentHash: ptr("ccc"), DownloaderID: &dl2,
	}, time.Time{})
	held := row(t, db, models.TorrentInfo{SiteName: "hdsky", TorrentID: "6", Title: "等辅种", IsDownloaded: true, TorrentHash: ptr("eee")}, time.Time{})
	byTaskID := row(t, db, models.TorrentInfo{SiteName: "hdsky", TorrentID: "7", Title: "按任务编号在", IsPushed: ptr(true), DownloaderTaskID: "ddd"}, time.Time{})
	untracked := row(t, db, models.TorrentInfo{SiteName: "hdsky", TorrentID: "8", Title: "没有哈希", IsPushed: ptr(true)}, time.Time{})

	p := NewPresence()
	p.AddTorrent("AAA", "1")
	p.AddTorrent("", "DDD")
	p.AddDisabled(dl2, "dl2")
	var heldCalls int
	c := New(Config{DB: db, Presence: presenceOf(p), Held: func(rec *models.TorrentInfo, h int) bool {
		heldCalls++
		assert.Equal(t, 24, h, "没有全局设置时按 24 小时")
		return rec.TorrentID == "6"
	}})

	ids := []uint{byTaskID.ID, unpushed.ID, inDL.ID, gone.ID, pending.ID, disabled.ID, held.ID, untracked.ID, 9999, unpushed.ID}
	rep, err := c.Run(context.Background(), Options{IDs: ids})
	require.NoError(t, err)

	assert.Equal(t, Counts{Unpushed: 1, Gone: 2}, rep.Active)
	assert.Equal(t, map[Reason]int{ReasonInDownloader: 2, ReasonPushPending: 1, ReasonDownloaderDisabled: 1, ReasonReseedHold: 1}, rep.Kept)
	assert.Empty(t, rep.DownloaderErrors)
	assert.Equal(t, 1, heldCalls, "只问下载过的没推送记录")
	assert.ElementsMatch(t, []uint{unpushed.ID, gone.ID, untracked.ID}, rep.DeletedActiveIDs)
	require.Len(t, rep.Items, 8, "不存在的编号不列，重复的只算一次")
	reasons := map[uint]Reason{}
	for _, it := range rep.Items {
		reasons[it.ID] = it.Reason
		assert.Equal(t, it.Reason == "", it.Deleted, it.Title)
	}
	assert.Equal(t, map[uint]Reason{
		unpushed.ID: "", inDL.ID: ReasonInDownloader, gone.ID: "", pending.ID: ReasonPushPending,
		disabled.ID: ReasonDownloaderDisabled, held.ID: ReasonReseedHold, byTaskID.ID: ReasonInDownloader, untracked.ID: "",
	}, reasons)

	for _, kept := range []models.TorrentInfo{inDL, pending, disabled, held, byTaskID} {
		assert.True(t, exists(t, db, &models.TorrentInfo{}, kept.ID), kept.Title)
	}
	for _, del := range []models.TorrentInfo{unpushed, gone, untracked} {
		assert.False(t, exists(t, db, &models.TorrentInfo{}, del.ID), del.Title)
	}
}

// 有一台启用的下载器读不出来（或者根本拿不到下载器）时，种子可能就在那台里：已推送的记录都留着，没推送过的照删。
func TestRun_UnverifiedKeepsPushed(t *testing.T) {
	failing := NewPresence()
	failing.AddTorrent("zzz", "")
	failing.AddError(1, "qb", errors.New("dial tcp http://admin:secret@10.0.0.2:8080/api: refused"))
	cases := map[string]PresenceFunc{
		"读不出一台":    presenceOf(failing),
		"读设置出错":    func(context.Context) (*Presence, error) { return nil, errors.New("读取下载器设置失败") },
		"没有下载器管理器": nil,
	}
	for name, pf := range cases {
		t.Run(name, func(t *testing.T) {
			db := newDB(t)
			pushed := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1", IsPushed: ptr(true), TorrentHash: ptr("aaa")}, time.Time{})
			unpushed := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "2"}, time.Time{})
			rep, err := New(Config{DB: db, Presence: pf, Held: neverHeld}).Run(context.Background(), Options{IDs: []uint{pushed.ID, unpushed.ID}})
			require.NoError(t, err)
			assert.Equal(t, Counts{Unpushed: 1}, rep.Active)
			assert.Equal(t, map[Reason]int{ReasonUnverified: 1}, rep.Kept)
			require.Len(t, rep.DownloaderErrors, 1)
			assert.NotContains(t, rep.DownloaderErrors[0].Error, "secret", "错误里的凭证要遮掉")
			assert.True(t, exists(t, db, &models.TorrentInfo{}, pushed.ID))
			assert.False(t, exists(t, db, &models.TorrentInfo{}, unpushed.ID))
		})
	}
}

// 没有已推送的记录时不读下载器（勾选的全是没推送的，下载器连不上也照样删）。
func TestRun_PresenceOnlyForPushed(t *testing.T) {
	db := newDB(t)
	r := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1"}, time.Time{})
	calls := 0
	pf := func(context.Context) (*Presence, error) { calls++; return nil, errors.New("不该读") }
	rep, err := New(Config{DB: db, Presence: pf, Held: neverHeld}).Run(context.Background(), Options{IDs: []uint{r.ID}})
	require.NoError(t, err)
	assert.Zero(t, calls)
	assert.Empty(t, rep.DownloaderErrors)
	assert.Equal(t, 1, rep.Active.Unpushed)
}

// 按时间清理：任务列表与归档都只看最后一次变动早于期限的；预览只数不删。
func TestRun_OlderThan(t *testing.T) {
	db := newDB(t)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	old := now.AddDate(0, 0, -40)
	oldUTC := old.UTC() // 库里有的时间是 UTC 写的：按时刻比，不按文本
	oldUnpushed := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1", Title: "旧的没推送"}, oldUTC)
	checkedRecently := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "2", Title: "最近检查过"}, old)
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("id = ?", checkedRecently.ID).
		UpdateColumn("last_check_time", now.AddDate(0, 0, -2)).Error)
	recent := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "3", Title: "新的"}, now.AddDate(0, 0, -10))
	oldGone := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "4", IsPushed: ptr(true), TorrentHash: ptr("g1")}, old)
	oldInDL := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "5", IsPushed: ptr(true), TorrentHash: ptr("p1")}, old)
	pushedRecently := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "6", IsPushed: ptr(true), TorrentHash: ptr("g2")}, old)
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("id = ?", pushedRecently.ID).
		UpdateColumn("push_time", now.AddDate(0, 0, -1)).Error)

	aSkipped := archived(t, db, models.TorrentInfoArchive{SiteName: "s", TorrentID: "a1", IsSkipped: true}, old)
	aGone := archived(t, db, models.TorrentInfoArchive{SiteName: "s", TorrentID: "a2", IsPushed: ptr(true), TorrentHash: ptr("g3")}, old)
	aSeeding := archived(t, db, models.TorrentInfoArchive{SiteName: "s", TorrentID: "a3", IsPushed: ptr(true), TorrentHash: ptr("p2")}, old)
	aRecent := archived(t, db, models.TorrentInfoArchive{SiteName: "s", TorrentID: "a4", IsPushed: ptr(true), TorrentHash: ptr("g4")}, now.AddDate(0, 0, -5))

	p := NewPresence()
	p.AddTorrent("p1", "")
	p.AddTorrent("P2", "")
	c := New(Config{DB: db, Presence: presenceOf(p), Held: neverHeld, Now: func() time.Time { return now }})
	opts := Options{OlderThan: 30 * 24 * time.Hour, Archive: true, DryRun: true}

	rep, err := c.Run(context.Background(), opts)
	require.NoError(t, err)
	assert.True(t, rep.DryRun)
	assert.Equal(t, Counts{Unpushed: 1, Gone: 1}, rep.Active)
	assert.Equal(t, Counts{Unpushed: 1, Gone: 1}, rep.Archive)
	assert.Equal(t, map[Reason]int{ReasonInDownloader: 2}, rep.Kept)
	assert.Equal(t, 3, rep.ActiveRecent, "最近检查过、新的、最近推送过的三条不在范围里")
	assert.Equal(t, 1, rep.ArchiveRecent)
	assert.Empty(t, rep.Items, "按时间清理不列每一条")
	assert.Empty(t, rep.DeletedActiveIDs)
	for _, id := range []uint{oldUnpushed.ID, oldGone.ID} {
		assert.True(t, exists(t, db, &models.TorrentInfo{}, id), "预览不删")
	}

	opts.DryRun = false
	rep, err = c.Run(context.Background(), opts)
	require.NoError(t, err)
	assert.Equal(t, 4, rep.Deleted())
	assert.Equal(t, 3, rep.ActiveRecent)
	assert.Equal(t, 1, rep.ArchiveRecent)
	assert.ElementsMatch(t, []uint{oldUnpushed.ID, oldGone.ID}, rep.DeletedActiveIDs)
	for _, r := range []models.TorrentInfo{checkedRecently, recent, oldInDL, pushedRecently} {
		assert.True(t, exists(t, db, &models.TorrentInfo{}, r.ID), r.TorrentID)
	}
	for _, r := range []models.TorrentInfo{oldUnpushed, oldGone} {
		assert.False(t, exists(t, db, &models.TorrentInfo{}, r.ID), r.TorrentID)
	}
	for _, a := range []models.TorrentInfoArchive{aSeeding, aRecent} {
		assert.True(t, exists(t, db, &models.TorrentInfoArchive{}, a.ID), a.TorrentID)
	}
	for _, a := range []models.TorrentInfoArchive{aSkipped, aGone} {
		assert.False(t, exists(t, db, &models.TorrentInfoArchive{}, a.ID), a.TorrentID)
	}
}

// 超过一批的记录按编号一批批读完（边删边往后读）。
func TestRun_OlderThanBatches(t *testing.T) {
	db := newDB(t)
	old := time.Now().AddDate(0, 0, -60)
	rows := make([]models.TorrentInfo, 0, batchSize*2+7)
	for i := range batchSize*2 + 7 {
		rows = append(rows, models.TorrentInfo{SiteName: "s", TorrentID: strconv.Itoa(i)})
	}
	require.NoError(t, db.CreateInBatches(&rows, 200).Error)
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("1 = 1").UpdateColumns(map[string]any{"created_at": old, "updated_at": old}).Error)

	rep, err := New(Config{DB: db, Held: neverHeld}).Run(context.Background(), Options{OlderThan: 30 * 24 * time.Hour})
	require.NoError(t, err)
	assert.Equal(t, batchSize*2+7, rep.Active.Unpushed)
	var n int64
	require.NoError(t, db.Model(&models.TorrentInfo{}).Count(&n).Error)
	assert.Zero(t, n)
}

// 读到以后记录又变了（这里在读下载器、问推送前辅种的时候改）：按读到时的样子删不到，留着并写明原因。
func TestRun_ChangedSinceReadIsKept(t *testing.T) {
	db := newDB(t)
	touched := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1", Title: "又检查过", IsPushed: ptr(true), TorrentHash: ptr("aaa")}, time.Time{})
	repushed := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "2", Title: "刚推送", IsDownloaded: true, TorrentHash: ptr("bbb")}, time.Time{})
	pf := func(context.Context) (*Presence, error) {
		require.NoError(t, db.Model(&models.TorrentInfo{}).Where("id = ?", touched.ID).UpdateColumn("last_check_time", time.Now()).Error)
		return NewPresence(), nil
	}
	held := func(rec *models.TorrentInfo, _ int) bool {
		require.NoError(t, db.Model(&models.TorrentInfo{}).Where("id = ?", repushed.ID).
			UpdateColumns(map[string]any{"is_pushed": true, "push_time": time.Now()}).Error)
		return false
	}
	rep, err := New(Config{DB: db, Presence: pf, Held: held}).Run(context.Background(), Options{IDs: []uint{touched.ID, repushed.ID}})
	require.NoError(t, err)
	assert.Zero(t, rep.Deleted())
	assert.Equal(t, map[Reason]int{ReasonChanged: 2}, rep.Kept)
	assert.True(t, exists(t, db, &models.TorrentInfo{}, touched.ID))
	assert.True(t, exists(t, db, &models.TorrentInfo{}, repushed.ID))
}

// 同一个种子正在推送（拿着放置锁）时，删除等推送做完；推送记了账（推送时间变了）就不删。
func TestRun_WaitsForPushInFlight(t *testing.T) {
	db := newDB(t)
	r := row(t, db, models.TorrentInfo{SiteName: "hdsky", TorrentID: "42", IsPushed: ptr(true), TorrentHash: ptr("abc")}, time.Time{})
	unlockPush := ptinternal.LockTorrentPlacement("hdsky", "ABC", "")

	done := make(chan *Report, 1)
	go func() {
		rep, err := New(Config{DB: db, Presence: presenceOf(NewPresence()), Held: neverHeld}).Run(context.Background(), Options{IDs: []uint{r.ID}})
		assert.NoError(t, err)
		done <- rep
	}()
	select {
	case <-done:
		t.Fatal("推送还拿着锁时不该删完")
	case <-time.After(100 * time.Millisecond):
	}
	// 推送加进了下载器、记了账
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("id = ?", r.ID).UpdateColumn("push_time", time.Now()).Error)
	unlockPush()

	select {
	case rep := <-done:
		assert.Equal(t, map[Reason]int{ReasonChanged: 1}, rep.Kept)
	case <-time.After(5 * time.Second):
		t.Fatal("推送放锁以后应该接着做完")
	}
	assert.True(t, exists(t, db, &models.TorrentInfo{}, r.ID))
}

// 不带编号（旧接口）：只看全部没推送过的记录，不看时间，已推送的不在范围里。
func TestRun_AllUnpushed(t *testing.T) {
	db := newDB(t)
	a := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1", IsPushed: ptr(false)}, time.Time{})
	b := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "2"}, time.Time{})
	pushed := row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "3", IsPushed: ptr(true), TorrentHash: ptr("x")}, time.Time{})
	pf := func(context.Context) (*Presence, error) { return nil, errors.New("不该读下载器") }
	rep, err := New(Config{DB: db, Presence: pf, Held: neverHeld}).Run(context.Background(), Options{AllUnpushed: true})
	require.NoError(t, err)
	assert.Equal(t, Counts{Unpushed: 2}, rep.Active)
	assert.Empty(t, rep.Kept)
	assert.False(t, exists(t, db, &models.TorrentInfo{}, a.ID))
	assert.False(t, exists(t, db, &models.TorrentInfo{}, b.ID))
	assert.True(t, exists(t, db, &models.TorrentInfo{}, pushed.ID))
}

func TestOptionsValidate(t *testing.T) {
	db := newDB(t)
	c := New(Config{DB: db})
	for name, o := range map[string]Options{
		"没有范围":      {},
		"两种范围":      {IDs: []uint{1}, AllUnpushed: true},
		"不到一天":      {OlderThan: time.Hour},
		"勾选的不清归档":   {IDs: []uint{1}, Archive: true},
		"按时间以外不清归档": {AllUnpushed: true, Archive: true},
	} {
		_, err := c.Run(context.Background(), o)
		require.ErrorIs(t, err, ErrInvalidOptions, name)
	}
	_, err := (*Cleaner)(nil).Run(context.Background(), Options{AllUnpushed: true})
	require.Error(t, err)
}

func TestRun_CanceledContext(t *testing.T) {
	db := newDB(t)
	row(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1"}, time.Now().AddDate(0, 0, -60))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := New(Config{DB: db, Held: neverHeld}).Run(ctx, Options{OlderThan: 30 * 24 * time.Hour})
	require.ErrorIs(t, err, context.Canceled)
}

func TestReasonText(t *testing.T) {
	for _, r := range Reasons() {
		assert.NotEqual(t, string(r), r.Text(), r)
	}
	assert.Equal(t, "nope", Reason("nope").Text())
}
