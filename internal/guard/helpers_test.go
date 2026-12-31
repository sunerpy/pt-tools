package guard

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

const gib = int64(1) << 30

// fakeDL 是只会列、暂停、开始种子的下载器（内存里）。
type fakeDL struct {
	downloader.Downloader
	mu       sync.Mutex
	torrents map[string]*downloader.Torrent
	listErr  error
	pauseErr error
	// pauseIgnored 为真时暂停接口回成功但状态不变（读回仍在下载）
	pauseIgnored bool
	resumeErr    error
	lists        int
	pauses       [][]string
	resumes      [][]string
}

func newFakeDL() *fakeDL { return &fakeDL{torrents: map[string]*downloader.Torrent{}} }

func (f *fakeDL) GetAllTorrents() ([]downloader.Torrent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists++
	if f.listErr != nil {
		return nil, f.listErr
	}
	out := make([]downloader.Torrent, 0, len(f.torrents))
	for _, t := range f.torrents {
		out = append(out, *t)
	}
	slices.SortFunc(out, func(a, b downloader.Torrent) int { return strings.Compare(a.InfoHash, b.InfoHash) })
	return out, nil
}

func (f *fakeDL) PauseTorrents(ids []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pauses = append(f.pauses, append([]string(nil), ids...))
	if f.pauseErr != nil {
		return f.pauseErr
	}
	if f.pauseIgnored {
		return nil
	}
	for _, id := range ids {
		if t := f.torrents[strings.ToLower(id)]; t != nil {
			t.State = downloader.TorrentPaused
		}
	}
	return nil
}

func (f *fakeDL) ResumeTorrents(ids []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resumes = append(f.resumes, append([]string(nil), ids...))
	if f.resumeErr != nil {
		return f.resumeErr
	}
	for _, id := range ids {
		if t := f.torrents[strings.ToLower(id)]; t != nil {
			t.State = downloader.TorrentDownloading
			if t.Progress >= 1 {
				t.State = downloader.TorrentSeeding
			}
		}
	}
	return nil
}

func (f *fakeDL) put(t downloader.Torrent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t.InfoHash = strings.ToLower(t.InfoHash)
	if t.ID == "" {
		t.ID = t.InfoHash
	}
	if t.State == "" {
		t.State = downloader.TorrentDownloading
	}
	f.torrents[t.InfoHash] = &t
}

func (f *fakeDL) setDownloaded(hash string, n int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.torrents[hash].TotalDownloaded = n
}

func (f *fakeDL) setState(hash string, s downloader.TorrentState) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.torrents[hash].State = s
}

func (f *fakeDL) state(hash string) downloader.TorrentState {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t := f.torrents[hash]; t != nil {
		return t.State
	}
	return ""
}

func (f *fakeDL) remove(hash string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.torrents, hash)
}

func (f *fakeDL) listCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lists
}

type recNotifier struct {
	mu    sync.Mutex
	notes []Notice
}

func (r *recNotifier) Notify(_ context.Context, n Notice) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notes = append(r.notes, n)
	return nil
}

func (r *recNotifier) all() []Notice {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Notice(nil), r.notes...)
}

type env struct {
	t        *testing.T
	db       *gorm.DB
	g        *Guard
	mu       sync.Mutex
	now      time.Time
	dls      map[uint]*fakeDL
	down     map[uint]bool
	settings core.RatioGuardSettings
	notifier *recNotifier
	removal  sync.Mutex
}

// 测试用的站点定义：tracker 主机名认站点。
var testDefs = []*v2.SiteDefinition{
	{ID: "hdsky", Name: "HDSky", URLs: []string{"https://hdsky.me/"}, TrackerHosts: []string{"tracker.hdsky.me"}},
	{ID: "hdtime", Name: "HDTime", URLs: []string{"https://hdtime.org/"}},
	{ID: "mteam", Name: "M-Team", URLs: []string{"https://kp.m-team.cc/"}},
}

func newEnv(t *testing.T) *env {
	t.Helper()
	tdb, err := core.OpenTestDB(t)
	require.NoError(t, err)
	db := tdb.DB
	require.NoError(t, db.AutoMigrate(&models.ActionAudit{}, &models.FreeWatch{}, &models.MediaSubscription{}, &models.NotificationConf{}))
	for _, name := range []string{"hdsky", "hdtime", "mteam"} {
		require.NoError(t, db.Create(&models.SiteSetting{Name: name, AuthMethod: "cookie", Enabled: true}).Error)
	}
	e := &env{
		t: t, db: db, now: time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC),
		dls: map[uint]*fakeDL{1: newFakeDL()}, down: map[uint]bool{},
		settings: core.DefaultRatioGuardSettings(), notifier: &recNotifier{},
	}
	e.g = e.newGuard()
	return e
}

// newGuard 建一个和 e 共用库、下载器、时钟的保护（测试「重启」时再建一个）。
func (e *env) newGuard() *Guard {
	return New(Config{
		DB:       e.db,
		Settings: func() (core.RatioGuardSettings, error) { e.mu.Lock(); defer e.mu.Unlock(); return e.settings, nil },
		Downloaders: func(context.Context) ([]Downloader, []DownloaderError, error) {
			e.mu.Lock()
			defer e.mu.Unlock()
			var out []Downloader
			var failed []DownloaderError
			for _, id := range []uint{1, 2, 3} {
				dl, ok := e.dls[id]
				if !ok {
					continue
				}
				name := map[uint]string{1: "qb", 2: "tr", 3: "qb2"}[id]
				if e.down[id] {
					failed = append(failed, DownloaderError{ID: id, Name: name, Err: errors.New("连不上")})
					continue
				}
				out = append(out, Downloader{ID: id, Name: name, DL: dl})
			}
			return out, failed, nil
		},
		Resolver: func() *v2.TrackerResolver { return v2.NewTrackerResolverFrom(testDefs...) },
		LockRemoval: func(context.Context) (func(), error) {
			e.removal.Lock()
			return e.removal.Unlock, nil
		},
		Notifier: e.notifier,
		Now:      e.clock,
	})
}

func (e *env) clock() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *env) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

func (e *env) setDown(id uint, down bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.down[id] = down
}

func (e *env) dl(id uint) *fakeDL {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.dls[id] == nil {
		e.dls[id] = newFakeDL()
	}
	return e.dls[id]
}

// save 模拟一次站点用户信息保存。
func (e *env) save(site string, up, down int64) {
	e.g.OnUserInfoSaved(context.Background(), site, v2.UserInfo{Site: site, Username: "u", Uploaded: up, Downloaded: down}, false)
}

func (e *env) cum(site string) models.RatioGuardCum {
	var c models.RatioGuardCum
	require.NoError(e.t, e.db.Where("site = ?", site).Limit(1).Find(&c).Error)
	return c
}

func (e *env) state(site string) models.RatioGuardState {
	var s models.RatioGuardState
	require.NoError(e.t, e.db.Where("site = ?", site).Limit(1).Find(&s).Error)
	return s
}

func (e *env) pausedRows(site string) map[string]string {
	var rows []models.RatioGuardPaused
	require.NoError(e.t, e.db.Where("site = ?", site).Find(&rows).Error)
	out := map[string]string{}
	for _, r := range rows {
		out[r.InfoHash] = r.State
	}
	return out
}

func ptr[T any](v T) *T { return &v }

// info 写一条 pt-tools 推送过的记录。
func (e *env) info(ti models.TorrentInfo) {
	if ti.IsPushed == nil {
		ti.IsPushed = ptr(true)
	}
	require.NoError(e.t, e.db.Create(&ti).Error)
}

func tracker(site string) string {
	switch site {
	case "hdsky":
		return "https://tracker.hdsky.me/announce.php?passkey=x"
	case "hdtime":
		return "https://hdtime.org/announce.php"
	case "mteam":
		return "https://kp.m-team.cc/announce"
	}
	return ""
}
