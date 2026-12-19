package freewatch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// searchEnv 是带搜索订阅的测试环境：Search 回 results（按站点），记下每次的查询。
type searchEnv struct {
	*env
	results map[string][]v2.TorrentItem
	errs    []v2.SearchError
	err     error
	queries []v2.MultiSiteSearchQuery
}

func newSearchEnv(t *testing.T) *searchEnv {
	t.Helper()
	e := &searchEnv{env: newEnv(t), results: map[string][]v2.TorrentItem{}}
	e.withKnownTables()
	require.NoError(t, e.db.AutoMigrate(&models.FreeWatchSearch{}))
	e.svc.cfg.Search = func(_ context.Context, q v2.MultiSiteSearchQuery) (*v2.MultiSiteSearchResult, error) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.queries = append(e.queries, q)
		if e.err != nil {
			return nil, e.err
		}
		var items []v2.TorrentItem
		for _, s := range q.Sites {
			items = append(items, e.results[s]...)
		}
		return &v2.MultiSiteSearchResult{Items: items, Errors: e.errs}, nil
	}
	return e
}

// item 是一条搜索结果；ago 是多久以前发布的。
func (e *searchEnv) item(site, id, title string, size int64, ago time.Duration, free bool) v2.TorrentItem {
	it := v2.TorrentItem{ID: id, Title: title, SizeBytes: size, SourceSite: site, UploadedAt: e.Now().Add(-ago).Unix(), DiscountLevel: v2.DiscountNone}
	if free {
		it.DiscountLevel = v2.DiscountFree
	}
	return it
}

func (e *searchEnv) input(mod func(*SearchInput)) SearchInput {
	in := SearchInput{
		Name: "测试订阅", Enabled: true, SiteName: "hdtime", MatchType: "regex", MatchPattern: `^[A-Z]{2,6}-\d{2,5}`,
		MatchField: "title", WorkKeyPattern: `(?P<key>[A-Z]{2,6}-?\d{2,5})`, DownloaderID: e.dlID,
	}
	if mod != nil {
		mod(&in)
	}
	return in
}

func (e *searchEnv) createSearch(mod func(*SearchInput)) *models.FreeWatchSearch {
	e.t.Helper()
	row, err := e.svc.CreateSearch(e.ctx, e.input(mod))
	require.NoError(e.t, err)
	return row
}

func (e *searchEnv) search(id uint) models.FreeWatchSearch {
	e.t.Helper()
	var row models.FreeWatchSearch
	require.NoError(e.t, e.db.First(&row, id).Error)
	return row
}

func (e *searchEnv) watchesOf(searchID uint) []models.FreeWatch {
	e.t.Helper()
	var rows []models.FreeWatch
	require.NoError(e.t, e.db.Where("search_id = ?", searchID).Order("id").Find(&rows).Error)
	return rows
}

// 作品键：名为 key 的组；几个组连起来；整个匹配；只留字母数字、转大写；标题没对上看副标题；都没有为空。
func TestWorkKey(t *testing.T) {
	re := func(p string) *regexp.Regexp {
		r, err := compileWorkKey(p)
		require.NoError(t, err)
		return r
	}
	assert.Equal(t, "ABC123", workKey(re(`(?P<key>[a-z]{3}-?\d{3})`), "abc-123 something", ""))
	assert.Equal(t, "ABC123", workKey(re(`([a-z]{3})[-_ ]?(\d{3})`), "ABC_123", ""))
	assert.Equal(t, "ABC123", workKey(re(`[a-z]{3}-\d{3}`), "x ABC-123 y", ""))
	assert.Equal(t, "SHOWNAME", workKey(re(`^(?P<key>.+?)[. ]S\d{2}`), "Show.Name S01E02", ""), "点与空格都去掉")
	assert.Equal(t, "XYZ999", workKey(re(`[a-z]{3}-\d{3}`), "no key here", "副标题 XYZ-999"), "标题没对上看副标题")
	assert.Empty(t, workKey(re(`[a-z]{3}-\d{3}`), "nothing", "nothing"))
	assert.Empty(t, workKey(nil, "ABC-123", ""))
	assert.Equal(t, "中文剧名", workKey(re(`^(?P<key>\p{Han}+)`), "中文剧名 第1集", ""), "中文也算字母")
	long := strings.Repeat("A", 300)
	assert.Len(t, workKey(re(`(A+)`), long, ""), maxWorkKey)
}

// 保存校验（设计 4.2）：每一行一个不对的例子；默认值；启用时下一轮就跑；最多 50 条；关掉时不排下次；删除可以一起取消在等的。
func TestSearchValidation(t *testing.T) {
	e := newSearchEnv(t)
	off := models.DownloaderSetting{Name: "关着的", Type: "qbittorrent", URL: "http://off", Enabled: true}
	require.NoError(t, e.db.Create(&off).Error)
	require.NoError(t, e.db.Model(&off).Update("enabled", false).Error)
	bad := map[string]func(*SearchInput){
		"没有名字":      func(in *SearchInput) { in.Name = " " },
		"名字太长":      func(in *SearchInput) { in.Name = strings.Repeat("长", 65) },
		"没有站点":      func(in *SearchInput) { in.SiteName = "" },
		"站点不能等":     func(in *SearchInput) { in.SiteName = "unit3d" },
		"关键词太长":     func(in *SearchInput) { in.Keyword = strings.Repeat("k", 101) },
		"分区不对":      func(in *SearchInput) { in.SiteName, in.Section = "mteam", "vip" },
		"体积是负的":     func(in *SearchInput) { in.MinSizeBytes = -1 },
		"下限大于上限":    func(in *SearchInput) { in.MinSizeBytes, in.MaxSizeBytes = 10, 5 },
		"最近天数越界":    func(in *SearchInput) { in.WithinDays = 366 },
		"匹配方式不对":    func(in *SearchInput) { in.MatchType = "glob" },
		"正则写错":      func(in *SearchInput) { in.MatchPattern = "([" },
		"匹配字段不对":    func(in *SearchInput) { in.MatchField = "body" },
		"关键词和匹配都没有": func(in *SearchInput) { in.Keyword, in.MatchType = "", "" },
		"排除正则写错":    func(in *SearchInput) { in.ExcludePattern = "([" },
		"作品键正则写错":   func(in *SearchInput) { in.WorkKeyPattern = "([" },
		"作品键太长":     func(in *SearchInput) { in.WorkKeyPattern = strings.Repeat("a", 256) },
		"保留策略不对":    func(in *SearchInput) { in.KeepPolicy = "random" },
		"每次登记越界":    func(in *SearchInput) { in.MaxPerRun = 201 },
		"间隔太短":      func(in *SearchInput) { in.IntervalMinutes = 59 },
		"间隔太长":      func(in *SearchInput) { in.IntervalMinutes = 1441 },
		"没选下载器":     func(in *SearchInput) { in.DownloaderID = 0 },
		"下载器没启用":    func(in *SearchInput) { in.DownloaderID = off.ID },
		"天数越界":      func(in *SearchInput) { in.Days = 31 },
	}
	for name, mod := range bad {
		_, err := e.svc.CreateSearch(e.ctx, e.input(mod))
		assert.ErrorIs(t, err, ErrInvalid, name)
	}
	row := e.createSearch(func(in *SearchInput) {
		in.SiteName, in.Keyword, in.Section, in.MatchType = "HDTime", " 关键词 ", "adult", ""
		in.SiteFilters = v2.SearchFilters{"cat": {"401"}}
	})
	assert.Equal(t, "hdtime", row.SiteName)
	assert.Equal(t, "关键词", row.Keyword)
	assert.Empty(t, row.Section, "不是 M-Team 的站点不存分区")
	assert.Equal(t, KeepNewest, row.KeepPolicy)
	assert.Equal(t, DefaultMaxPerRun, row.MaxPerRun)
	assert.Equal(t, DefaultSearchInterval, row.IntervalMinutes)
	assert.Equal(t, DefaultDays, row.Days)
	assert.Equal(t, v2.SearchFilters{"cat": {"401"}}, SearchFiltersOf(*row))
	require.NotNil(t, row.NextRunAt)
	sameInstant(t, e.Now(), *row.NextRunAt, "启用着的下一轮就跑")

	off2, err := e.svc.UpdateSearch(e.ctx, row.ID, e.input(func(in *SearchInput) { in.Enabled = false }))
	require.NoError(t, err)
	assert.Nil(t, off2.NextRunAt, "关掉以后不排下次")
	_, err = e.svc.RunSearchNow(e.ctx, row.ID)
	assert.ErrorIs(t, err, ErrInvalid, "关着的不能立即运行")
	e.advance(time.Hour)
	on, err := e.svc.UpdateSearch(e.ctx, row.ID, e.input(nil))
	require.NoError(t, err)
	require.NotNil(t, on.NextRunAt)
	sameInstant(t, e.Now(), *on.NextRunAt, "从关到开时下一轮就跑")

	for i := range MaxSearches - 1 {
		e.createSearch(func(in *SearchInput) { in.Name = fmt.Sprintf("s%d", i) })
	}
	_, err = e.svc.CreateSearch(e.ctx, e.input(nil))
	assert.ErrorIs(t, err, ErrInvalid, "最多 50 条")

	// 删除：带取消时它登记、还在等的一起取消
	e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "11", "ABC-001 x", 1<<30, time.Hour, false)}
	run, err := e.svc.runSearch(e.ctx, *on, false)
	require.NoError(t, err)
	require.Equal(t, 1, run.Created)
	n, err := e.svc.DeleteSearch(e.ctx, on.ID, true)
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
	w := e.watchesOf(on.ID)
	require.Len(t, w, 1)
	assert.Equal(t, models.FreeWatchCanceled, w[0].Status)
	assert.Equal(t, "取消了：搜索订阅删掉了", w[0].Message)
	_, err = e.svc.GetSearch(e.ctx, on.ID)
	assert.ErrorIs(t, err, ErrNotFound)
}

// 查询的样子：只搜一个站点、带关键词、分区、分类筛选、体积，原样标题、不合并。
func TestSearchQueryShape(t *testing.T) {
	e := newSearchEnv(t)
	row := e.createSearch(func(in *SearchInput) {
		in.SiteName, in.Keyword, in.Section = "mteam", "kw", "adult"
		in.MinSizeBytes, in.MaxSizeBytes = 1<<30, 20<<30
		in.SiteFilters = v2.SearchFilters{"categories_adult": {"410"}}
	})
	_, err := e.svc.runSearch(e.ctx, *row, true)
	require.NoError(t, err)
	require.Len(t, e.queries, 1)
	q := e.queries[0]
	assert.Equal(t, []string{"mteam"}, q.Sites)
	assert.Equal(t, "kw", q.Keyword)
	assert.Equal(t, v2.MTeamSectionAdult, q.Section)
	assert.EqualValues(t, 1<<30, q.MinSizeBytes)
	assert.EqualValues(t, 20<<30, q.MaxSizeBytes)
	assert.True(t, q.RawTitles)
	assert.True(t, q.KeepDuplicates)
	assert.Equal(t, map[string]v2.SearchFilters{"mteam": {"categories_adult": {"410"}}}, q.SiteFilters)
}

// 本地筛、同一作品留哪个、和已有记录比、替换、每次上限：一次运行覆盖设计 4.4 的各条规则。运行本身从不推送。
func TestSearchRunRules(t *testing.T) {
	e := newSearchEnv(t)
	yes := true
	row := e.createSearch(func(in *SearchInput) {
		in.WithinDays, in.ExcludePattern = 3, "VR"
	})
	// 已有的记录：手动登记在等的 DEF-001；推送过的 GHI-001；这个订阅里用户取消过的 JKL-001
	e.create("manual-1", func(in *CreateInput) { in.Title = "DEF-001 manual" })
	require.NoError(t, e.db.Create(&models.FreeWatch{SiteName: "mteam", TorrentID: "p1", Title: "GHI-001 pushed", Status: models.FreeWatchPushed, ExpiresAt: e.Now()}).Error)
	require.NoError(t, e.db.Create(&models.FreeWatch{SiteName: "hdtime", TorrentID: "c1", Title: "JKL-001 old", Status: models.FreeWatchCanceled, EndReason: models.FreeWatchEndUser, SearchID: row.ID, Source: SourceSearch, ExpiresAt: e.Now()}).Error)
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "hdtime", TorrentID: "r1", IsPushed: &yes}).Error)
	e.results["hdtime"] = []v2.TorrentItem{
		e.item("hdtime", "1", "ABC-001 new", 2<<30, time.Hour, true),
		e.item("hdtime", "2", "ABC-001 older", 3<<30, 2*time.Hour, false),
		e.item("hdtime", "3", "no key title", 1<<30, time.Hour, false),
		e.item("hdtime", "4", "XYZ-002 VR", 1<<30, time.Hour, false),
		e.item("hdtime", "5", "OLD-003 x", 1<<30, 5*24*time.Hour, false),
		e.item("hdtime", "6", "DEF-001 again", 1<<30, time.Hour, false),
		e.item("hdtime", "7", "GHI-001 again", 1<<30, time.Hour, false),
		e.item("hdtime", "8", "JKL-001 again", 1<<30, time.Hour, false),
		e.item("hdtime", "r1", "MNO-004 rss", 1<<30, time.Hour, false),
		e.item("mteam", "9", "PQR-005 other site", 1<<30, time.Hour, false),
	}
	run, err := e.svc.runSearch(e.ctx, *row, false)
	require.NoError(t, err)
	got := map[string]SearchRunItem{}
	for _, it := range run.Items {
		got[it.TorrentID] = it
	}
	expect := map[string][2]string{
		"1":  {RunCreate, ""},
		"2":  {RunSkip, RunNotChosen},
		"3":  {RunFiltered, RunNoMatch},
		"4":  {RunFiltered, RunExcluded},
		"5":  {RunFiltered, RunTooOld},
		"6":  {RunSkip, RunWorkWatching},
		"7":  {RunSkip, RunWorkPushed},
		"8":  {RunSkip, RunWorkCanceled},
		"r1": {RunSkip, SkipPushed},
	}
	for id, want := range expect {
		assert.Equal(t, want, [2]string{got[id].Result, got[id].Reason}, id)
	}
	assert.NotContains(t, got, "9", "只看这个站点的结果")
	assert.Equal(t, 9, run.Found)
	assert.Equal(t, 6, run.Matched, "本地对上的（去掉没对上、排除、太旧的）")
	assert.Equal(t, 1, run.Created)
	assert.Equal(t, "ABC001", got["1"].WorkKey)
	assert.Empty(t, e.pushes, "运行本身从不推送")
	mine := e.watchesOf(row.ID)
	require.Len(t, mine, 2) // c1（取消过的）与新登记的
	nw := mine[1]
	assert.Equal(t, SourceSearch, nw.Source)
	assert.Equal(t, "ABC001", nw.WorkKey)
	require.NotNil(t, nw.PublishedAt)
	require.NotNil(t, nw.FreeHintAt, "列表里看到免费的记下")

	// 下一次：同一作品出了更新的版本，换掉自己登记的；更旧的不换；手动登记的不动
	e.advance(time.Hour)
	e.results["hdtime"] = []v2.TorrentItem{
		e.item("hdtime", "20", "ABC-001 newest", 1<<30, time.Minute, false),
		e.item("hdtime", "21", "DEF-001 newer", 1<<30, time.Minute, false),
	}
	run, err = e.svc.runSearch(e.ctx, *row, false)
	require.NoError(t, err)
	assert.Equal(t, 1, run.Replaced)
	old := e.row(nw.ID)
	assert.Equal(t, models.FreeWatchCanceled, old.Status)
	assert.Equal(t, models.FreeWatchEndReplaced, old.EndReason)
	assert.Contains(t, old.Message, "换成同一作品的新版本「ABC-001 newest」（#")
	assert.Equal(t, RunWorkWatching, run.Items[1].Reason, "手动登记的同一作品不动、也不登记")
	e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "22", "ABC-001 older again", 1<<30, 3*time.Hour, false)}
	run, err = e.svc.runSearch(e.ctx, *row, false)
	require.NoError(t, err)
	assert.Equal(t, RunNotBetter, run.Items[0].Reason)

	// 每次上限：上限 2 条时第三条记 run_limit
	row2 := e.createSearch(func(in *SearchInput) { in.Name, in.MaxPerRun, in.WorkKeyPattern = "上限", 2, "" })
	e.results["hdtime"] = []v2.TorrentItem{
		e.item("hdtime", "31", "AAA-001", 1<<30, time.Minute, false),
		e.item("hdtime", "32", "BBB-001", 1<<30, 2*time.Minute, false),
		e.item("hdtime", "33", "CCC-001", 1<<30, 3*time.Minute, false),
	}
	run, err = e.svc.runSearch(e.ctx, *row2, false)
	require.NoError(t, err)
	assert.Equal(t, 2, run.Created)
	assert.Equal(t, map[string]int{SkipRunLimit: 1}, run.Skipped)
	assert.Equal(t, "33", func() string {
		for _, it := range run.Items {
			if it.Reason == SkipRunLimit {
				return it.TorrentID
			}
		}
		return ""
	}(), "按发布时间从新到旧登记，最旧的被挡下")
}

// 同一作品这一页留哪个：newest 留发布晚的（没有时间时比编号），largest 留体积大的，first 留发布早的。
func TestSearchKeepPolicy(t *testing.T) {
	for _, c := range []struct {
		policy, want string
	}{{KeepNewest, "1"}, {KeepLargest, "2"}, {KeepFirst, "3"}} {
		e := newSearchEnv(t)
		row := e.createSearch(func(in *SearchInput) { in.KeepPolicy = c.policy })
		e.results["hdtime"] = []v2.TorrentItem{
			e.item("hdtime", "1", "ABC-001 a", 1<<30, time.Minute, false),
			e.item("hdtime", "2", "ABC-001 b", 9<<30, 2*time.Hour, false),
			e.item("hdtime", "3", "ABC-001 c", 2<<30, 3*time.Hour, false),
		}
		run, err := e.svc.runSearch(e.ctx, *row, true)
		require.NoError(t, err)
		var created []string
		for _, it := range run.Items {
			if it.Result == RunCreate {
				created = append(created, it.TorrentID)
			}
		}
		assert.Equal(t, []string{c.want}, created, c.policy)
	}
	assert.True(t, newer(0, "100", 0, "99"), "没有时间时编号大的新")
	assert.False(t, newer(0, "a", 0, "b"))
}

// 在后台跑：到点的才跑，搜索计入用量，提前检查在等的免费种子并在同一轮先查；成功后排下一次（间隔加往后的抖动）；
// 失败时次数加一、错误里的 passkey 遮住、按退避推后；这一小时的请求用完时推到下一小时；试运行不写库。
func TestSearchInRound(t *testing.T) {
	e := newSearchEnv(t)
	manual := e.create("hint-1", func(in *CreateInput) { in.Title = "Manual watch" })
	future := e.Now().Add(20 * time.Minute)
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", manual.ID).Updates(map[string]any{"next_check_at": future}).Error)
	row := e.createSearch(nil)
	e.results["hdtime"] = []v2.TorrentItem{
		e.item("hdtime", "hint-1", "Manual watch", 1<<30, time.Hour, true),
		e.item("hdtime", "new-1", "ABC-777 free now", 1<<30, time.Hour, true),
	}
	e.setSnap("hint-1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.setSnap("new-1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.svc.RunOnce(e.ctx)
	assert.Len(t, e.queries, 1)
	assert.ElementsMatch(t, []string{"hdtime/hint-1", "hdtime/new-1"}, e.order, "提前检查的与新登记的都在这一轮读了")
	assert.Len(t, e.pushes, 2, "推送只在检查里，各一次")
	for _, p := range e.pushes {
		assert.True(t, p.Policy.RequireFree)
	}
	got := e.search(row.ID)
	assert.Contains(t, got.LastResult, "新登记 1 条")
	assert.Contains(t, got.LastResult, "提前检查 1 条")
	require.NotNil(t, got.NextRunAt)
	sameInstant(t, e.Now().Add(120*time.Minute+12*time.Minute), *got.NextRunAt, "间隔 120 分钟加抖动（测试里取中间：12 分钟）")
	var u models.FreeWatchUsage
	require.NoError(t, e.db.Where("site_name = ?", "hdtime").First(&u).Error)
	assert.Equal(t, 1, u.Searches)

	// 没到点不跑
	e.svc.RunOnce(e.ctx)
	assert.Len(t, e.queries, 1)

	// 失败：次数加一，passkey 遮住，30 分钟后再试
	e.advance(3 * time.Hour)
	e.err = errors.New("GET https://hdtime.example/torrents.php?passkey=0123456789abcdef0123456789abcdef: 502")
	e.svc.RunOnce(e.ctx)
	got = e.search(row.ID)
	assert.Equal(t, 1, got.Failures)
	assert.NotContains(t, got.LastError, "0123456789abcdef0123456789abcdef")
	sameInstant(t, e.Now().Add(30*time.Minute), *got.NextRunAt)
	e.err = nil
	e.errs = []v2.SearchError{{Site: "hdtime", Error: "超时"}}
	e.advance(31 * time.Minute)
	e.svc.RunOnce(e.ctx)
	got = e.search(row.ID)
	assert.Equal(t, 2, got.Failures, "这个站点的搜索出错也算失败")
	sameInstant(t, e.Now().Add(time.Hour), *got.NextRunAt, "第二次失败等 1 小时")
	e.errs = nil

	// 这一小时的请求用完：推到下一个整点（加 0–5 分钟），不搜
	_, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{SiteHourlyRequests: intp(10)})
	require.NoError(t, err)
	hour := e.Now().Truncate(time.Hour).Unix()
	require.NoError(t, e.db.Where("site_name = ? AND hour = ?", "hdtime", hour).Delete(&models.FreeWatchUsage{}).Error)
	require.NoError(t, e.db.Create(&models.FreeWatchUsage{SiteName: "hdtime", Hour: hour, Reads: 10}).Error)
	_, err = e.svc.RunSearchNow(e.ctx, row.ID)
	require.NoError(t, err)
	before := len(e.queries)
	e.svc.RunOnce(e.ctx)
	assert.Len(t, e.queries, before)
	got = e.search(row.ID)
	assert.Equal(t, "这一小时的请求用完了，下一小时再搜", got.LastResult)
	sameInstant(t, e.Now().Truncate(time.Hour).Add(time.Hour+150*time.Second), *got.NextRunAt)
}

// 试运行：不写库（没有新记录、不提前检查、订阅不变），搜索计入用量；带编号时能算出替换。
func TestPreviewSearch(t *testing.T) {
	e := newSearchEnv(t)
	row := e.createSearch(nil)
	manual := e.create("m1", nil)
	e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "1", "ABC-001", 1<<30, time.Hour, true), e.item("hdtime", "m1", "x", 1, time.Hour, true)}
	_, err := e.svc.runSearch(e.ctx, *row, false)
	require.NoError(t, err)
	before := e.watchesOf(row.ID)
	hint := e.row(manual.ID).FreeHintAt
	e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "2", "ABC-001 newer", 1<<30, time.Minute, true), e.item("hdtime", "m1", "x", 1, time.Hour, true)}
	e.advance(time.Hour)
	run, err := e.svc.PreviewSearch(e.ctx, e.input(nil), row.ID)
	require.NoError(t, err)
	assert.True(t, run.DryRun)
	assert.Equal(t, 1, run.Replaced)
	assert.Equal(t, 1, run.Hinted)
	assert.Equal(t, before, e.watchesOf(row.ID), "试运行不写库")
	assert.Equal(t, hint, e.row(manual.ID).FreeHintAt, "试运行不提前检查")
	var u models.FreeWatchUsage
	require.NoError(t, e.db.Where("site_name = ?", "hdtime").First(&u).Error)
	assert.Equal(t, 1, u.Searches, "试运行的搜索也计入用量")

	e.err = errors.New("站点出错")
	run, err = e.svc.PreviewSearch(e.ctx, e.input(nil), 0)
	require.NoError(t, err)
	assert.Equal(t, "站点出错", run.Error)
	_, err = e.svc.PreviewSearch(e.ctx, e.input(nil), 9999)
	assert.ErrorIs(t, err, ErrNotFound)
}

// 替换的时候旧记录刚被取消：这一条不登记，记 work_changed。
func TestSearchReplaceRaceWithCancel(t *testing.T) {
	e := newSearchEnv(t)
	row := e.createSearch(nil)
	e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "1", "ABC-001", 1<<30, time.Hour, false)}
	_, err := e.svc.runSearch(e.ctx, *row, false)
	require.NoError(t, err)
	old := e.watchesOf(row.ID)[0]
	rows := []*models.FreeWatch{{SiteName: "hdtime", TorrentID: "2", Title: "ABC-001 newer", Status: models.FreeWatchWatching, ExpiresAt: e.Now()}}
	_, err = e.svc.Cancel(e.ctx, old.ID)
	require.NoError(t, err)
	changed, err := e.svc.saveBatch(e.ctx, rows, []uint{old.ID}, e.Now())
	require.NoError(t, err)
	assert.Equal(t, []bool{true}, changed)
	var n int64
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("torrent_id = ?", "2").Count(&n).Error)
	assert.Zero(t, n, "旧的不在等了，新的不插入")
	assert.Equal(t, models.FreeWatchEndUser, e.row(old.ID).EndReason)
}
