package freewatch

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// withKnownTables 建批量登记查重要读的三张表：种子记录、归档、拉黑。
func (e *env) withKnownTables() {
	e.t.Helper()
	require.NoError(e.t, e.db.AutoMigrate(&models.TorrentInfo{}, &models.TorrentInfoArchive{}, &models.MediaTorrentBlock{}))
}

func items(ids ...string) []BatchItem {
	out := make([]BatchItem, 0, len(ids))
	for _, id := range ids {
		out = append(out, BatchItem{Site: "hdtime", TorrentID: id, Title: "Fake.Movie." + id, SizeBytes: 1 << 30})
	}
	return out
}

func TestCreateBatchValidation(t *testing.T) {
	e := newEnv(t)
	off := models.DownloaderSetting{Name: "关着的", Type: "qbittorrent", URL: "http://off", Enabled: true}
	require.NoError(t, e.db.Create(&off).Error)
	require.NoError(t, e.db.Model(&off).Update("enabled", false).Error)
	many := make([]BatchItem, MaxBatchItems+1)
	for i := range many {
		many[i] = BatchItem{Site: "hdtime", TorrentID: fmt.Sprint(i + 1)}
	}
	cases := map[string]BatchInput{
		"没有条目":     {BatchTarget: BatchTarget{DownloaderID: e.dlID}},
		"超过 200 条": {BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: many},
		"没选下载器":    {Items: items("1")},
		"下载器不存在":   {BatchTarget: BatchTarget{DownloaderID: 9999}, Items: items("1")},
		"下载器没启用":   {BatchTarget: BatchTarget{DownloaderID: off.ID}, Items: items("1")},
		"天数越界":     {BatchTarget: BatchTarget{DownloaderID: e.dlID, Days: MaxDays + 1}, Items: items("1")},
	}
	for name, in := range cases {
		_, err := e.svc.CreateBatch(e.ctx, in)
		assert.ErrorIs(t, err, ErrInvalid, name)
	}
	// 天数 0 是 7 天
	res, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: items("1")})
	require.NoError(t, err)
	require.Equal(t, 1, res.Created)
	w := e.row(res.Items[0].ID)
	sameInstant(t, e.Now().Add(DefaultDays*24*time.Hour), w.ExpiresAt)
	assert.Equal(t, SourceBatch, w.Source, "没写来源时按网页多选")
}

// 逐条的跳过原因，按顺序判断：写错、同批重复、站点不能等、已有记录（不论状态）、推送过（含 RSS 记录与归档）、拉黑、满了。
func TestCreateBatchSkipReasons(t *testing.T) {
	e := newEnv(t)
	e.withKnownTables()
	expired := e.create("old-expired", nil)
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", expired.ID).Update("status", models.FreeWatchExpired).Error)
	canceled := e.create("old-canceled", nil)
	_, err := e.svc.Cancel(e.ctx, canceled.ID)
	require.NoError(t, err)
	watching := e.create("old-watching", nil)
	yes := true
	hash := strings.Repeat("ab", 20)
	// RSS 建的记录：torrent_id 是 RSS 条目的 GUID（NexusPHP 是 40 位哈希），站内编号在 detail_id
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "HDTime", TorrentID: strings.Repeat("cd", 20), DetailID: "rss-pushed", IsPushed: &yes, DownloadSource: "filter_rule", DownloaderName: "家里的 qB"}).Error)
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "hdtime", TorrentID: "pushed", IsPushed: &yes, DownloadSource: "manual_push"}).Error)
	require.NoError(t, e.db.Create(&models.TorrentInfoArchive{SiteName: "hdtime", TorrentID: "archived", IsPushed: &yes, DownloadSource: "free_download"}).Error)
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "mteam", TorrentID: "other", TorrentHash: &hash, IsPushed: &yes}).Error)
	notPushed := false
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "hdtime", TorrentID: "seen-only", IsPushed: &notPushed}).Error)
	require.NoError(t, e.db.Create(&models.MediaTorrentBlock{SiteName: "HDTIME", TorrentID: "blocked", Reason: "画质差"}).Error)
	require.NoError(t, e.db.Create(&models.MediaTorrentBlock{SiteName: "hdtime", TorrentID: "blocked-for-one", TMDBID: 603, MediaType: "movie"}).Error)

	in := BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: []BatchItem{
		{Site: "hdtime", TorrentID: "a/b"},
		{Site: "hdtime", TorrentID: "new-1"},
		{Site: "HDTime", TorrentID: "new-1"},
		{Site: "unit3d", TorrentID: "9"},
		{Site: "hdtime", TorrentID: "old-watching"},
		{Site: "hdtime", TorrentID: "old-expired"},
		{Site: "hdtime", TorrentID: "old-canceled"},
		{Site: "hdtime", TorrentID: "rss-pushed"},
		{Site: "hdtime", TorrentID: "pushed"},
		{Site: "hdtime", TorrentID: "archived"},
		{Site: "hdtime", TorrentID: "by-hash", InfoHash: strings.ToUpper(hash)},
		{Site: "hdtime", TorrentID: "seen-only"},
		{Site: "hdtime", TorrentID: "blocked"},
		{Site: "hdtime", TorrentID: "blocked-for-one"},
	}}
	res, err := e.svc.CreateBatch(e.ctx, in)
	require.NoError(t, err)
	got := map[string]BatchItemResult{}
	for i, r := range res.Items {
		got[fmt.Sprintf("%d:%s", i, r.TorrentID)] = r
	}
	expect := []struct {
		key, result, reason, msg string
	}{
		{"0:a/b", ResultSkipped, SkipInvalid, "编号只能是"},
		{"1:new-1", ResultCreated, "", ""},
		{"2:new-1", ResultSkipped, SkipDuplicate, "前面已经有"},
		{"3:9", ResultSkipped, SkipSiteUnsupported, "不能等免费"},
		{"4:old-watching", ResultSkipped, SkipExists, fmt.Sprintf("#%d，在等", watching.ID)},
		{"5:old-expired", ResultSkipped, SkipExists, "到期了"},
		{"6:old-canceled", ResultSkipped, SkipExists, "取消了"},
		{"7:rss-pushed", ResultSkipped, SkipPushed, "来源 filter_rule，下载器 家里的 qB"},
		{"8:pushed", ResultSkipped, SkipPushed, "来源 manual_push"},
		{"9:archived", ResultSkipped, SkipPushed, "推送过"},
		{"10:by-hash", ResultSkipped, SkipPushed, "推送过"},
		{"11:seen-only", ResultCreated, "", ""},
		{"12:blocked", ResultSkipped, SkipBlocked, "拉黑了：画质差"},
		{"13:blocked-for-one", ResultCreated, "", "只对某个条目的拉黑不挡"},
	}
	for _, x := range expect {
		r, ok := got[x.key]
		require.True(t, ok, x.key)
		assert.Equal(t, x.result, r.Result, x.key)
		assert.Equal(t, x.reason, r.Reason, x.key)
		if x.reason != "" {
			assert.Contains(t, r.Message, x.msg, x.key)
		}
	}
	assert.Equal(t, watching.ID, got["4:old-watching"].ID, "exists 时给已有那条的编号")
	assert.Equal(t, 3, res.Created)
	assert.Equal(t, map[string]int{SkipInvalid: 1, SkipDuplicate: 1, SkipSiteUnsupported: 1, SkipExists: 3, SkipPushed: 4, SkipBlocked: 1}, res.Skipped)
	assert.Empty(t, e.pushes, "批量登记从不推送")

	// 满了：在等的到上限以后跳过
	require.NoError(t, e.db.Where("1 = 1").Delete(&models.FreeWatch{}).Error)
	rows := make([]models.FreeWatch, 0, MaxWatching-1)
	for i := range MaxWatching - 1 {
		rows = append(rows, models.FreeWatch{SiteName: "hdtime", TorrentID: fmt.Sprintf("w%d", i), Status: models.FreeWatchWatching, ExpiresAt: e.Now()})
	}
	require.NoError(t, e.db.CreateInBatches(rows, 100).Error)
	res, err = e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: items("x1", "x2")})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Created)
	assert.Equal(t, SkipLimit, res.Items[1].Reason)
	assert.EqualValues(t, MaxWatching, res.Watching)
}

// 试算与正式登记同一段判断：汇总相同，试算不写库；合计体积与体积不明的个数；站点级 H&R 与条目给的小时数。
func TestCreateBatchDryRunMatchesRealAndTotals(t *testing.T) {
	e := newEnv(t)
	e.withKnownTables()
	e.svc.cfg.HR = func(site string, size int64) (bool, int) { return site == "mteam", 72 }
	in := BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID, Days: 14, Tags: "free-watch"}, Items: []BatchItem{
		{Site: "hdtime", TorrentID: "1", SizeBytes: 3 << 30},
		{Site: "hdtime", TorrentID: "2"},
		{Site: "mteam", TorrentID: "3", SizeBytes: 1 << 30, InfoHash: strings.Repeat("EF", 20)},
		{Site: "hdtime", TorrentID: "4", SizeBytes: 1 << 30, HasHR: true, HRSeedTimeH: 36},
		{Site: "unit3d", TorrentID: "5"},
	}, DryRun: true, Source: SourceApp}
	dry, err := e.svc.CreateBatch(e.ctx, in)
	require.NoError(t, err)
	var n int64
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Count(&n).Error)
	assert.Zero(t, n, "试算不写库")
	assert.Equal(t, ResultWouldCreate, dry.Items[0].Result)
	in.DryRun = false
	real, err := e.svc.CreateBatch(e.ctx, in)
	require.NoError(t, err)
	assert.Equal(t, dry.Created, real.Created)
	assert.Equal(t, dry.Skipped, real.Skipped)
	assert.Equal(t, dry.TotalSizeBytes, real.TotalSizeBytes)
	assert.Equal(t, 4, real.Created)
	assert.EqualValues(t, 5<<30, real.TotalSizeBytes)
	assert.Equal(t, 1, real.UnknownSize)
	assert.EqualValues(t, 0, dry.Watching)
	assert.EqualValues(t, 4, real.Watching)
	byID := map[string]models.FreeWatch{}
	for _, r := range real.Items {
		if r.Result == ResultCreated {
			byID[r.TorrentID] = e.row(r.ID)
		}
	}
	assert.True(t, byID["3"].HasHR, "站点定义开了 H&R")
	assert.Equal(t, 72, byID["3"].HRSeedTimeH)
	assert.Equal(t, strings.Repeat("ef", 20), byID["3"].KnownHash)
	assert.True(t, byID["4"].HasHR)
	assert.Equal(t, 36, byID["4"].HRSeedTimeH, "条目给了小时数就用它")
	assert.False(t, byID["1"].HasHR)
	assert.Zero(t, byID["1"].HRSeedTimeH)
	assert.Equal(t, SourceApp, byID["1"].Source)
	assert.Equal(t, "free-watch", byID["1"].Tags)
	sameInstant(t, e.Now().Add(14*24*time.Hour), byID["1"].ExpiresAt)
	assert.Empty(t, e.pushes)
}

// 插入时出错：整批都不写。
func TestCreateBatchAtomic(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.db.Exec("CREATE TRIGGER no_third BEFORE INSERT ON free_watches WHEN NEW.torrent_id = 'b3' BEGIN SELECT RAISE(ABORT, 'boom'); END").Error)
	_, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: items("b1", "b2", "b3")})
	require.Error(t, err)
	var n int64
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Count(&n).Error)
	assert.Zero(t, n)
}

// 单条登记仍只挡「在等的」：到期的种子可以单个重新等（批量不行）。
func TestCreateKeepsWatchingOnlyDedup(t *testing.T) {
	e := newEnv(t)
	w := e.create("again", nil)
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", w.ID).Update("status", models.FreeWatchExpired).Error)
	w2 := e.create("again", nil)
	assert.NotEqual(t, w.ID, w2.ID)
	assert.Equal(t, SourceManual, w2.Source)
}

func TestCancelWithReason(t *testing.T) {
	e := newEnv(t)
	w := e.create("c1", nil)
	row, err := e.svc.CancelWithReason(e.ctx, w.ID, " 已入库 ")
	require.NoError(t, err)
	assert.Equal(t, "取消了：已入库", row.Message)
	assert.Equal(t, models.FreeWatchCanceled, row.Status)
	_, err = e.svc.CancelWithReason(e.ctx, w.ID, "")
	assert.ErrorIs(t, err, ErrNotWatching)
	assert.True(t, errors.Is(err, ErrInvalid), "网页仍回 400")
	_, err = e.svc.CancelWithReason(e.ctx, 9999, "")
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = e.svc.CancelWithReason(e.ctx, e.create("c2", nil).ID, strings.Repeat("长", 101))
	assert.ErrorIs(t, err, ErrInvalid)
}

func TestPage(t *testing.T) {
	e := newEnv(t)
	for i := range 5 {
		e.create(fmt.Sprintf("p%d", i), func(in *CreateInput) { in.Title = fmt.Sprintf("Show_%d 100%%", i) })
		e.advance(time.Hour)
	}
	_, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: []BatchItem{{Site: "mteam", TorrentID: "m1", Title: "Other"}}, Source: SourceApp})
	require.NoError(t, err)
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("torrent_id = ?", "p0").Update("source", "").Error)

	page, err := e.svc.Page(e.ctx, Query{Limit: 2})
	require.NoError(t, err)
	assert.EqualValues(t, 6, page.Total)
	require.Len(t, page.Items, 2)
	assert.Equal(t, "m1", page.Items[0].TorrentID, "新建的在前")
	assert.EqualValues(t, 6, page.Counts[models.FreeWatchWatching])

	page, err = e.svc.Page(e.ctx, Query{Source: SourceManual, Limit: 10})
	require.NoError(t, err)
	assert.EqualValues(t, 5, page.Total, "manual 也认以前空串的记录")
	page, err = e.svc.Page(e.ctx, Query{Site: "MTEAM", Limit: 10})
	require.NoError(t, err)
	assert.EqualValues(t, 1, page.Total, "站点不分大小写")
	page, err = e.svc.Page(e.ctx, Query{Keyword: "_3 100%", Limit: 10})
	require.NoError(t, err)
	require.EqualValues(t, 1, page.Total, "% 与 _ 按字面找")
	assert.Equal(t, "p3", page.Items[0].TorrentID)
	page, err = e.svc.Page(e.ctx, Query{TorrentID: "p1", Status: models.FreeWatchWatching, Limit: 10, Offset: 0})
	require.NoError(t, err)
	assert.EqualValues(t, 1, page.Total)
	_, err = e.svc.Page(e.ctx, Query{Keyword: strings.Repeat("k", 101)})
	assert.ErrorIs(t, err, ErrInvalid)
}

// 站点按小写认：同一批里大小写混写（先小写后大写、先大写后小写）都能登记，记录里写小写，后台检查找得到站点。
func TestCreateBatchSiteCase(t *testing.T) {
	for _, order := range [][2]string{{"hdtime", "HDTime"}, {"HDTime", "hdtime"}} {
		e := newEnv(t)
		res, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: []BatchItem{
			{Site: order[0], TorrentID: "1"}, {Site: order[1], TorrentID: "2"},
		}})
		require.NoError(t, err)
		require.Equal(t, 2, res.Created, order)
		for _, it := range res.Items {
			assert.Equal(t, "hdtime", it.Site, order)
			assert.Equal(t, "hdtime", e.row(it.ID).SiteName, order)
		}
		e.setSnap("2", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
		e.svc.RunOnce(e.ctx)
		require.Len(t, e.pushes, 1, order)
		assert.Equal(t, "hdtime", e.pushes[0].SiteID)
	}
}

// 登记时没有标题（App 只带了站点与编号）：免费了推送时用种子文件里的名字，并补记到这一条上。
func TestCheckFillsTitleFromTorrentFile(t *testing.T) {
	e := newEnv(t)
	e.sites["hdtime"].file = []byte("d4:infod6:lengthi1048576e4:name14:Fake.Movie.mkv12:piece lengthi16384eee")
	res, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: []BatchItem{{Site: "hdtime", TorrentID: "7"}}, Source: SourceApp})
	require.NoError(t, err)
	require.Equal(t, 1, res.Created)
	assert.Empty(t, e.row(res.Items[0].ID).Title)
	e.setSnap("7", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.svc.RunOnce(e.ctx)
	require.Len(t, e.pushes, 1)
	assert.Equal(t, "Fake.Movie.mkv", e.pushes[0].Title)
	assert.Equal(t, "Fake.Movie.mkv", e.row(res.Items[0].ID).Title)
}

// 默认的站点级 H&R（defaultHR）：整站 H&R 的站点算 H&R 与小时数；单个种子有 H&R 的站点（定义里写了时长、没开整站）
// 只在条目标了 H&R 时算，小时数照定义。
func TestCreateBatchDefaultHR(t *testing.T) {
	v2.GetDefinitionRegistry().Register(&v2.SiteDefinition{ID: "fwhrall", Name: "整站 H&R", HREnabled: true, HRSeedTimeHours: 72})
	v2.GetDefinitionRegistry().Register(&v2.SiteDefinition{ID: "fwhrone", Name: "单种 H&R", HRSeedTimeHours: 120})
	e := newEnv(t)
	e.sites["fwhrall"], e.sites["fwhrone"] = &fakeSite{detail: true}, &fakeSite{detail: true}
	res, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: []BatchItem{
		{Site: "fwhrall", TorrentID: "1"},
		{Site: "fwhrone", TorrentID: "2", HasHR: true},
		{Site: "fwhrone", TorrentID: "3"},
	}})
	require.NoError(t, err)
	require.Equal(t, 3, res.Created)
	got := func(i int) [2]any { w := e.row(res.Items[i].ID); return [2]any{w.HasHR, w.HRSeedTimeH} }
	assert.Equal(t, [2]any{true, 72}, got(0))
	assert.Equal(t, [2]any{true, 120}, got(1))
	assert.Equal(t, [2]any{false, 0}, got(2))
}

func TestWatchHRMarkOnly(t *testing.T) {
	if reg := v2.GetDefinitionRegistry(); reg.GetOrDefault("fwhrmarkonly") == nil {
		reg.Register(&v2.SiteDefinition{ID: "fwhrmarkonly", Name: "整站与标记", HREnabled: true, HRSeedTimeHours: 96})
	}
	e := newEnv(t)
	require.NoError(t, e.db.AutoMigrate(&models.SiteSetting{}))
	require.NoError(t, e.db.Create(&models.SiteSetting{Name: "fwhrmarkonly", AuthMethod: "cookie", HRMarkOnly: true}).Error)
	e.sites["fwhrmarkonly"] = &fakeSite{detail: true}
	b, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: []BatchItem{
		{Site: "fwhrmarkonly", TorrentID: "7", HRKnown: true}, {Site: "fwhrmarkonly", TorrentID: "8", HasHR: true},
	}})
	require.NoError(t, err)
	require.Equal(t, 2, b.Created)
	plain, marked := e.row(b.Items[0].ID), e.row(b.Items[1].ID)
	require.False(t, plain.HasHR)
	require.Equal(t, models.NewHRSource(true, false), plain.HRSource)
	require.True(t, marked.HasHR)
	require.Equal(t, models.NewHRSource(true, true), marked.HRSource)
	require.Equal(t, 96, marked.HRSeedTimeH)
	w, err := e.svc.Create(e.ctx, CreateInput{Site: "fwhrmarkonly", TorrentID: "9", Title: "test", DownloaderID: e.dlID, HasHR: true})
	require.NoError(t, err)
	require.Equal(t, models.NewHRSource(true, true), w.HRSource)
	require.Equal(t, 96, w.HRSeedTimeH)
}

func TestUnknownWatchHRKeepsSite(t *testing.T) {
	if reg := v2.GetDefinitionRegistry(); reg.GetOrDefault("watchmissing") == nil {
		reg.Register(&v2.SiteDefinition{ID: "watchmissing", Name: "无搜索结果", HREnabled: true, HRSeedTimeHours: 72})
	}
	e := newEnv(t)
	require.NoError(t, e.db.AutoMigrate(&models.SiteSetting{}))
	require.NoError(t, e.db.Create(&models.SiteSetting{Name: "watchmissing", AuthMethod: "cookie", HRMarkOnly: true}).Error)
	e.sites["watchmissing"] = &fakeSite{detail: true}
	b, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: []BatchItem{{Site: "watchmissing", TorrentID: "77"}}, Source: SourceApp})
	require.NoError(t, err)
	require.Equal(t, 1, b.Created)
	w := e.row(b.Items[0].ID)
	require.True(t, w.HasHR)
	require.True(t, w.HRSite)
	require.Nil(t, w.HRMarked)
}

func TestWatchHRDoesNotShortenSiteHours(t *testing.T) {
	reg := v2.GetDefinitionRegistry()
	const site = "fwsitetier"
	if reg.GetOrDefault(site) == nil {
		reg.Register(&v2.SiteDefinition{ID: site, Name: "分档站点", HREnabled: true, HRSeedTimeRules: []v2.HRSeedTimeRule{{MinSizeGB: 20, SeedTimeH: 72}}})
	}
	e := newEnv(t)
	require.NoError(t, e.db.AutoMigrate(&models.SiteSetting{}))
	for _, tc := range []struct{ given, want int }{{24, 72}, {0, 72}, {96, 96}} {
		_, hr, hours := e.svc.watchHR(site, 25<<30, false, true, tc.given)
		require.True(t, hr)
		require.Equal(t, tc.want, hours)
	}
}

func TestWatchHRRechecksTorrentSizeAtPush(t *testing.T) {
	const site = "fwsizeatpush"
	if reg := v2.GetDefinitionRegistry(); reg.GetOrDefault(site) == nil {
		reg.Register(&v2.SiteDefinition{ID: site, Name: "实际体积", HREnabled: true, HRSeedTimeRules: []v2.HRSeedTimeRule{
			{MinSizeGB: 0, MaxSizeGB: 10, SeedTimeH: 24}, {MinSizeGB: 10, SeedTimeH: 72},
		}})
	}
	e := newEnv(t)
	require.NoError(t, e.db.AutoMigrate(&models.SiteSetting{}))
	e.sites[site] = &fakeSite{detail: true, file: []byte("d4:infod6:lengthi26843545600e4:name4:test12:piece lengthi16384e6:pieces0:ee")}
	w, err := e.svc.Create(e.ctx, CreateInput{Site: site, TorrentID: "42", Title: "test", SizeBytes: 9 << 30, DownloaderID: e.dlID})
	require.NoError(t, err)
	require.Equal(t, 24, w.HRSeedTimeH)
	e.setSnap("42", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.svc.RunOnce(e.ctx)
	require.Len(t, e.pushes, 1)
	require.Equal(t, int64(25<<30), e.pushes[0].Meta.SizeBytes)
	require.Equal(t, 72, e.pushes[0].Meta.HRSeedTimeH)
}
