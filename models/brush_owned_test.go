package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 刷流正在管的种子按记录认：记录上的下载器编号对得上；编号为 0 的旧记录按所属任务的下载器；结束了的不算。
func TestBrushRepository_ActiveHashesOn(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	onOne := &BrushTask{Name: "a", SiteName: "s", DownloaderID: 1}
	onTwo := &BrushTask{Name: "b", SiteName: "s", DownloaderID: 2}
	require.NoError(t, repo.SaveTask(onOne))
	require.NoError(t, repo.SaveTask(onTwo))
	add := func(task *BrushTask, id, hash string, dlID uint, state string) *BrushTorrent {
		bt := &BrushTorrent{TaskID: task.ID, InfoHash: hash, SiteName: "s", TorrentID: id, DownloaderID: dlID, State: state, AddedAt: time.Now()}
		require.NoError(t, db.Create(bt).Error)
		return bt
	}
	add(onOne, "1", "AA", 1, BrushTorrentActive)
	add(onOne, "2", "bb", 0, BrushTorrentActive) // 旧记录：按任务的下载器 1
	add(onTwo, "3", "cc", 0, BrushTorrentActive) // 任务在下载器 2
	add(onTwo, "4", "dd", 1, BrushTorrentActive) // 任务换了下载器，种子还在下载器 1
	add(onOne, "5", "ee", 1, BrushTorrentRemoved)
	add(onOne, "6", "ff", 1, BrushTorrentGone)

	got, err := repo.ActiveHashesOn(1)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"aa": true, "bb": true, "dd": true}, got)
	got, err = repo.ActiveHashesOn(2)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"cc": true}, got)
}

// 点「保留」时交还这台下载器上这个种子的进行中记录：记成 gone，原因写清楚；重复交还不再改；别的下载器上的不动。
func TestBrushRepository_EndActiveByHash(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	task := &BrushTask{Name: "a", SiteName: "s", DownloaderID: 1}
	require.NoError(t, repo.SaveTask(task))
	mine := &BrushTorrent{TaskID: task.ID, InfoHash: "AbC", SiteName: "s", TorrentID: "1", DownloaderID: 1, State: BrushTorrentActive, AddedAt: time.Now()}
	other := &BrushTorrent{TaskID: task.ID, InfoHash: "abc2", SiteName: "s", TorrentID: "2", DownloaderID: 2, State: BrushTorrentActive, AddedAt: time.Now()}
	require.NoError(t, db.Create(mine).Error)
	require.NoError(t, db.Create(other).Error)

	active, err := repo.IsActive(mine.ID)
	require.NoError(t, err)
	assert.True(t, active)

	at := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	n, err := repo.EndActiveByHash(1, "abc", "种子带保留标签（pt-tools-keep），交还给用户", at)
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	var got BrushTorrent
	require.NoError(t, db.First(&got, mine.ID).Error)
	assert.Equal(t, BrushTorrentGone, got.State)
	assert.Equal(t, "种子带保留标签（pt-tools-keep），交还给用户", got.RemoveReason)
	active, err = repo.IsActive(mine.ID)
	require.NoError(t, err)
	assert.False(t, active)

	n, err = repo.EndActiveByHash(1, "abc", "又一次", at.Add(time.Hour))
	require.NoError(t, err)
	assert.Zero(t, n, "已经交还过")
	require.NoError(t, db.First(&got, mine.ID).Error)
	assert.Equal(t, "种子带保留标签（pt-tools-keep），交还给用户", got.RemoveReason)

	n, err = repo.EndActiveByHash(1, "abc2", "x", at)
	require.NoError(t, err)
	assert.Zero(t, n, "别的下载器上的不动")
}

// 追剧接管刷流的种子前要知道是哪个刷流任务在管（写进说明）：只看这台下载器上进行中的记录，hash 不分大小写。
func TestBrushRepository_ActiveByHash(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	task := &BrushTask{Name: "mt刷流", SiteName: "s", DownloaderID: 1}
	require.NoError(t, repo.SaveTask(task))
	mine := &BrushTorrent{TaskID: task.ID, InfoHash: "AbC", SiteName: "s", TorrentID: "1", DownloaderID: 0, State: BrushTorrentActive, AddedAt: time.Now()}
	ended := &BrushTorrent{TaskID: task.ID, InfoHash: "abc", SiteName: "s", TorrentID: "2", DownloaderID: 1, State: BrushTorrentRemoved, AddedAt: time.Now()}
	require.NoError(t, db.Create(mine).Error)
	require.NoError(t, db.Create(ended).Error)

	rows, err := repo.ActiveByHash(1, "ABC")
	require.NoError(t, err)
	require.Len(t, rows, 1, "编号为 0 的旧记录按任务的下载器；结束了的不算")
	assert.Equal(t, mine.ID, rows[0].ID)
	rows, err = repo.ActiveByHash(2, "abc")
	require.NoError(t, err)
	assert.Empty(t, rows, "别的下载器")
}

// 订阅的种子是不是刷流删的：这台下载器上这个种子的刷流记录在 since 以后被刷流删掉（removed）才算；
// 交还（gone）、还在做的、since 以前删的不算。时间按时刻比，不按存下来的文本比（订阅的时间带 +08:00，刷流的是 UTC）。
func TestBrushRepository_RemovedSince(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	task := &BrushTask{Name: "a", SiteName: "s", DownloaderID: 1}
	require.NoError(t, repo.SaveTask(task))
	removedAt := time.Date(2026, 12, 4, 14, 3, 5, 0, time.UTC)
	add := func(id, hash string, dlID uint, state string, at *time.Time) {
		require.NoError(t, db.Create(&BrushTorrent{
			TaskID: task.ID, InfoHash: hash, SiteName: "s", TorrentID: id, DownloaderID: dlID, State: state, AddedAt: time.Now(), RemovedAt: at,
		}).Error)
	}
	add("1", "AAA", 1, BrushTorrentRemoved, &removedAt)
	add("2", "bbb", 0, BrushTorrentRemoved, &removedAt) // 旧记录按任务的下载器
	add("3", "ccc", 1, BrushTorrentGone, &removedAt)
	add("4", "ddd", 1, BrushTorrentActive, nil)

	cst := time.FixedZone("CST", 8*3600)
	pushed := time.Date(2026, 12, 4, 22, 0, 28, 0, cst) // 14:00:28 UTC，刷流 3 分钟以后删的
	for _, c := range []struct {
		dl    uint
		hash  string
		since time.Time
		want  bool
		why   string
	}{
		{1, "aaa", pushed, true, "订阅记下以后刷流删的（hash 不分大小写）"},
		{1, "bbb", pushed, true, "编号为 0 的旧记录"},
		{1, "aaa", removedAt.Add(time.Second), false, "删在订阅记下以前"},
		{2, "aaa", pushed, false, "别的下载器"},
		{1, "ccc", pushed, false, "交还给用户的不算"},
		{1, "ddd", pushed, false, "还在做"},
		{1, "eee", pushed, false, "没有记录"},
	} {
		got, err := repo.RemovedSince(c.dl, c.hash, c.since)
		require.NoError(t, err)
		assert.Equal(t, c.want, got, c.why)
	}
}

func TestIsBrushTag(t *testing.T) {
	for tag, want := range map[string]bool{
		"pt-tools-brush": true, "PT-TOOLS-BRUSH": true, "pt-brush-3": true, " pt-brush-12 ": true,
		"pt-brush-": false, "pt-brush-x": false, "mteam": false, "追剧": false, "pt-tools-keep": false,
	} {
		assert.Equal(t, want, IsBrushTag(tag), tag)
	}
}

// 读不了刷流记录时报错，不当成「没有刷流在管」「不是刷流删的」：调用方据此不接管、不放开订阅的种子。
func TestBrushRepository_ByHashReadErrors(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	require.NoError(t, db.Migrator().DropTable(&BrushTorrent{}))

	rows, err := repo.ActiveByHash(1, "abc")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "读取刷流种子失败")
	assert.Nil(t, rows)

	removed, err := repo.RemovedSince(1, "abc", time.Now().Add(-time.Hour))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "读取刷流种子失败")
	assert.False(t, removed)
}
