package freewatch

import (
	"context"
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

// 新建时的试运行（还没有编号）：手动登记后取消的同一作品不算「这个订阅里取消过」，和保存后正式运行一致（#935 P3 评审）。
func TestPreviewNewIgnoresOtherCancels(t *testing.T) {
	e := newSearchEnv(t)
	w := e.create("m1", func(in *CreateInput) { in.Title = "ABC-001 manual" })
	_, err := e.svc.Cancel(e.ctx, w.ID)
	require.NoError(t, err)
	e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "n1", "ABC-001 new", 1<<30, time.Hour, false)}
	run, err := e.svc.PreviewSearch(e.ctx, e.input(nil), 0)
	require.NoError(t, err)
	assert.Empty(t, run.Error)
	assert.Equal(t, 1, run.Created)
	row := e.createSearch(nil)
	e.svc.RunOnce(e.ctx)
	assert.Len(t, e.watchesOf(row.ID), 1, "正式运行同样登记")
}

// 设置里的最长天数改小以后，天数更大的订阅照常登记，天数按现在的上限算。
func TestSearchDaysClampedToSettings(t *testing.T) {
	e := newSearchEnv(t)
	row := e.createSearch(func(in *SearchInput) { in.Days = 30 })
	mx := 14
	_, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxDays: &mx})
	require.NoError(t, err)
	e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "1", "ABC-001", 1<<30, time.Hour, false)}
	e.svc.RunOnce(e.ctx)
	got := e.search(row.ID)
	assert.Zero(t, got.Failures, got.LastError)
	ws := e.watchesOf(row.ID)
	require.Len(t, ws, 1)
	sameInstant(t, e.Now().Add(14*24*time.Hour), ws[0].ExpiresAt)
}

// 站点停用、下载器停用、最长天数改小以后也能关掉订阅；再打开时照常校验。
func TestDisableSearchWhenEnvironmentChanged(t *testing.T) {
	for name, breakEnv := range map[string]func(e *searchEnv){
		"最长天数改小": func(e *searchEnv) {
			mx := 14
			_, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxDays: &mx})
			require.NoError(e.t, err)
		},
		"下载器停用": func(e *searchEnv) {
			require.NoError(e.t, e.db.Model(&models.DownloaderSetting{}).Where("id = ?", e.dlID).Update("enabled", false).Error)
		},
		"站点停用": func(e *searchEnv) { e.sites["hdtime"].detail = false },
	} {
		e := newSearchEnv(t)
		row := e.createSearch(func(in *SearchInput) { in.Days = 30 })
		breakEnv(e)
		off := e.input(func(in *SearchInput) { in.Days, in.Enabled = 30, false })
		got, err := e.svc.UpdateSearch(e.ctx, row.ID, off)
		require.NoError(t, err, name)
		assert.False(t, got.Enabled, name)
		assert.Nil(t, got.NextRunAt, name)
		_, err = e.svc.UpdateSearch(e.ctx, row.ID, e.input(func(in *SearchInput) { in.Days = 30 }))
		assert.ErrorIs(t, err, ErrInvalid, name+"：再打开时照常校验")
		bad := off
		bad.Keyword, bad.MatchType = "", ""
		_, err = e.svc.UpdateSearch(e.ctx, row.ID, bad)
		assert.ErrorIs(t, err, ErrInvalid, name+"：关着也要填对表单")
	}
}

// 搜索当中订阅被删掉（并取消它在等的）：这次运行不登记，也不记运行结果；被关掉也一样（#935 P3 评审）。
func TestSearchDeletedDuringRun(t *testing.T) {
	for _, del := range []bool{true, false} {
		e := newSearchEnv(t)
		row := e.createSearch(nil)
		e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "1", "ABC-001", 1<<30, time.Hour, false), e.item("hdtime", "2", "XYZ-002", 1<<30, time.Hour, false)}
		search := e.svc.cfg.Search
		e.svc.cfg.Search = func(ctx context.Context, q v2.MultiSiteSearchQuery) (*v2.MultiSiteSearchResult, error) {
			if del {
				_, err := e.svc.DeleteSearch(context.Background(), row.ID, true)
				require.NoError(t, err)
			} else {
				require.NoError(t, e.db.Model(&models.FreeWatchSearch{}).Where("id = ?", row.ID).Update("enabled", false).Error)
			}
			return search(ctx, q)
		}
		e.svc.RunOnce(e.ctx)
		var n int64
		require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("status = ?", models.FreeWatchWatching).Count(&n).Error)
		assert.Zero(t, n, "删掉=%v：不登记", del)
		if !del {
			got := e.search(row.ID)
			assert.Zero(t, got.Failures)
			assert.Nil(t, got.LastRunAt, "不记运行结果")
		}
	}
}

// 一页结果本地筛完超过 200 条（Gazelle 站点按种子展开）：照常登记到每次的上限，不整次失败。
func TestSearchMoreThanBatchLimit(t *testing.T) {
	e := newSearchEnv(t)
	mx := 2000
	_, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxWatching: &mx})
	require.NoError(t, err)
	row := e.createSearch(func(in *SearchInput) { in.WorkKeyPattern, in.MaxPerRun = "", 20 })
	for i := range 201 {
		e.results["hdtime"] = append(e.results["hdtime"], e.item("hdtime", fmt.Sprint(1000+i), fmt.Sprintf("ABC-%03d", i), 1<<30, time.Hour, false))
	}
	e.svc.RunOnce(e.ctx)
	got := e.search(row.ID)
	assert.Zero(t, got.Failures, got.LastError)
	assert.Len(t, e.watchesOf(row.ID), 20)
	// 网页、接口的批量请求照旧最多 200 条
	items := make([]BatchItem, 201)
	for i := range items {
		items[i] = BatchItem{Site: "hdtime", TorrentID: fmt.Sprint(5000 + i)}
	}
	_, err = e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: items})
	assert.ErrorIs(t, err, ErrInvalid)
}

// 站点停用以后订阅按失败记（标红、退避），不当成搜到 0 条。
func TestSearchSiteDisabledIsFailure(t *testing.T) {
	e := newSearchEnv(t)
	row := e.createSearch(nil)
	e.sites["hdtime"].detail = false
	e.svc.RunOnce(e.ctx)
	got := e.search(row.ID)
	assert.Equal(t, 1, got.Failures)
	assert.Contains(t, got.LastError, "站点 hdtime 没有启用或读不了种子详情")
	assert.Empty(t, e.queries, "不去搜")
}

// 统计里有「换成新版本」；上次结果里「跳过」只数对上了、没登记的，没对上的另写。
func TestSearchStatsReplacedAndSummary(t *testing.T) {
	e := newSearchEnv(t)
	row := e.createSearch(nil)
	e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "1", "ABC-001", 1<<30, 2*time.Hour, false)}
	e.svc.RunOnce(e.ctx)
	e.advance(3 * time.Hour)
	e.results["hdtime"] = []v2.TorrentItem{
		e.item("hdtime", "2", "ABC-001 v2", 1<<30, time.Hour, false),
		e.item("hdtime", "3", "nothing here", 1<<30, time.Hour, false),
		e.item("hdtime", "4", "another one", 1<<30, time.Hour, false),
	}
	require.NoError(t, e.db.Model(&models.FreeWatchSearch{}).Where("id = ?", row.ID).Update("next_run_at", e.Now()).Error)
	e.svc.RunOnce(e.ctx)
	st, err := e.svc.Stats(e.ctx, 7)
	require.NoError(t, err)
	assert.Equal(t, 1, st.Total.Replaced)
	assert.Equal(t, 2, st.Total.Registered)
	assert.Equal(t, 1, st.Total.Watching)
	got := e.search(row.ID)
	assert.True(t, strings.HasPrefix(got.LastResult, "搜到 3 条，本地对上 1 条（没对上 2 条），分成 1 个作品：新登记 0 条，替换 1 条"), got.LastResult)
	assert.True(t, strings.HasSuffix(got.LastResult, "跳过 0 条"), got.LastResult)
}

// 结果超过 200 条（Items 只列 200 条）：last_result 里的「没对上」「跳过」按总数算（#935 P3 第二轮评审）。
func TestSearchSummaryCountsBeyondListLimit(t *testing.T) {
	for _, matchedFirst := range []bool{true, false} {
		e := newSearchEnv(t)
		mx := 2000
		_, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxWatching: &mx})
		require.NoError(t, err)
		row := e.createSearch(func(in *SearchInput) { in.WorkKeyPattern, in.MaxPerRun = "", 20 })
		var ok, bad []v2.TorrentItem
		for i := range 150 {
			ok = append(ok, e.item("hdtime", fmt.Sprint(1000+i), fmt.Sprintf("ABC-%03d", i), 1<<30, time.Hour, false))
		}
		for i := range 100 {
			bad = append(bad, e.item("hdtime", fmt.Sprint(3000+i), fmt.Sprintf("other %d", i), 1<<30, time.Hour, false))
		}
		if matchedFirst {
			e.results["hdtime"] = append(ok, bad...)
		} else {
			e.results["hdtime"] = append(bad, ok...)
		}
		e.svc.RunOnce(e.ctx)
		got := e.search(row.ID)
		assert.Equal(t, "搜到 250 条，本地对上 150 条（没对上 100 条），分成 150 个作品：新登记 20 条，替换 0 条，提前检查 0 条，跳过 130 条",
			got.LastResult, "对上的在前=%v", matchedFirst)
	}
}

// 搜着的时候关掉了：这一页没有要登记的、搜索出错时也不写运行结果、不排下次运行（#935 P3 第二轮评审）。
func TestSearchSwitchedOffDuringRunWritesNothing(t *testing.T) {
	for name, searchErr := range map[string]error{"没有要登记的": nil, "搜索出错": errors.New("站点超时")} {
		e := newSearchEnv(t)
		row := e.createSearch(nil)
		e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "1", "no match here", 1<<30, time.Hour, false)}
		search := e.svc.cfg.Search
		e.svc.cfg.Search = func(ctx context.Context, q v2.MultiSiteSearchQuery) (*v2.MultiSiteSearchResult, error) {
			_, err := e.svc.UpdateSearch(context.Background(), row.ID, e.input(func(in *SearchInput) { in.Enabled = false }))
			require.NoError(t, err)
			if searchErr != nil {
				return nil, searchErr
			}
			return search(ctx, q)
		}
		e.svc.RunOnce(e.ctx)
		got := e.search(row.ID)
		assert.False(t, got.Enabled, name)
		assert.Nil(t, got.LastRunAt, name)
		assert.Nil(t, got.NextRunAt, name)
		assert.Zero(t, got.Failures, name)
		assert.Empty(t, got.LastError, name)
		assert.Empty(t, got.LastResult, name)
	}
}

// 最长天数改小以后，按存着的条件试运行（列表上的「试运行」）照正式运行的规则按上限算，不报越界；新建时照旧严格校验。
func TestPreviewSavedSearchClampsDays(t *testing.T) {
	e := newSearchEnv(t)
	row := e.createSearch(func(in *SearchInput) { in.Days = 30 })
	mx := 14
	_, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxDays: &mx})
	require.NoError(t, err)
	e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "1", "ABC-001", 1<<30, time.Hour, false)}
	saved := e.input(func(in *SearchInput) { in.Days = 30 })
	run, err := e.svc.PreviewSearch(e.ctx, saved, row.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, run.Created)
	_, err = e.svc.PreviewSearch(e.ctx, saved, 0)
	assert.ErrorIs(t, err, ErrInvalid, "新建的表单照旧按上限校验")
}

// 改订阅只写表单里的项：读出来以后、写回去以前后台写了运行结果，不被旧值盖掉；这期间被删掉了的不会被重新建出来
// （以前用 Save：更新不到行时改成插入）（#935 P3 第二轮评审）。
func TestUpdateSearchDoesNotResurrectOrClobber(t *testing.T) {
	// during 在 UpdateSearch 读出订阅以后、写回以前执行一次（校验表单时会问站点能不能等免费）
	hook := func(e *searchEnv, during func()) {
		site := e.svc.cfg.Site
		once := false
		e.svc.cfg.Site = func(name string) v2.Site {
			if !once {
				once = true
				during()
			}
			return site(name)
		}
	}
	e := newSearchEnv(t)
	row := e.createSearch(nil)
	hook(e, func() {
		require.NoError(t, e.db.Model(&models.FreeWatchSearch{}).Where("id = ?", row.ID).
			Updates(map[string]any{"last_result": "搜到 3 条", "failures": 2, "last_error": "站点超时"}).Error)
	})
	got, err := e.svc.UpdateSearch(e.ctx, row.ID, e.input(func(in *SearchInput) { in.Name = "改了名字" }))
	require.NoError(t, err)
	assert.Equal(t, "改了名字", got.Name)
	assert.Equal(t, "搜到 3 条", got.LastResult, "后台写的运行结果留着")
	assert.Equal(t, 2, got.Failures)
	assert.Equal(t, "站点超时", e.search(row.ID).LastError)

	f := newSearchEnv(t)
	frow := f.createSearch(nil)
	hook(f, func() {
		_, derr := f.svc.DeleteSearch(context.Background(), frow.ID, false)
		require.NoError(t, derr)
	})
	_, err = f.svc.UpdateSearch(f.ctx, frow.ID, f.input(nil))
	assert.ErrorIs(t, err, ErrNotFound)
	var n int64
	require.NoError(t, f.db.Model(&models.FreeWatchSearch{}).Count(&n).Error)
	assert.Zero(t, n, "不重新建出来")
}

// 每条订阅开跑前重读：同一轮里前面那条搜着的时候后面那条被删掉或关掉，就不再去站点搜它（#935 P3 第二轮评审）。
func TestSearchRereadBeforeEachRun(t *testing.T) {
	for _, del := range []bool{true, false} {
		e := newSearchEnv(t)
		first := e.createSearch(func(in *SearchInput) { in.Name = "第一条" })
		second := e.createSearch(func(in *SearchInput) { in.Name = "第二条" })
		e.results["hdtime"] = []v2.TorrentItem{e.item("hdtime", "1", "no match", 1<<30, time.Hour, false)}
		search := e.svc.cfg.Search
		calls := 0
		e.svc.cfg.Search = func(ctx context.Context, q v2.MultiSiteSearchQuery) (*v2.MultiSiteSearchResult, error) {
			calls++
			if calls == 1 {
				if del {
					_, err := e.svc.DeleteSearch(context.Background(), second.ID, false)
					require.NoError(t, err)
				} else {
					_, err := e.svc.UpdateSearch(context.Background(), second.ID, e.input(func(in *SearchInput) { in.Name, in.Enabled = "第二条", false }))
					require.NoError(t, err)
				}
			}
			return search(ctx, q)
		}
		e.svc.RunOnce(e.ctx)
		assert.Equal(t, 1, calls, "删掉=%v：后面那条不再搜", del)
		assert.NotNil(t, e.search(first.ID).LastRunAt)
	}
}
