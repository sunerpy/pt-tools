package guard

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 计费比例：按这一刻的优惠事实。新旧两套优惠写法统一换算，认不出的按 1。
func TestInfoRate(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	cases := []struct {
		name     string
		level    string
		validity string
		end      *time.Time
		want     float64
	}{
		{"永久免费", "FREE", "free_permanent", nil, 0},
		{"2X 免费到期以前", "2XFREE", "free_until", &later, 0},
		{"旧写法 2xfree 到期以前", "2xfree", "free_until", &later, 0},
		{"免费已到期", "FREE", "free_until", &earlier, 1},
		{"刷新后不免费、免费一级没改", "FREE", "not_free", nil, 1},
		{"50% 不免费", "PERCENT_50", "not_free", nil, 0.5},
		{"旧写法 30%", "30%", "not_free", nil, 0.3},
		{"2X50", "_2X_PERCENT_50", "not_free", nil, 0.5},
		{"普通", "normal", "not_free", nil, 1},
		{"认不出的优惠", "custom", "not_free", nil, 1},
		{"有效性未知", "FREE", "unknown", &later, 1},
		{"没按新规则验证过的旧记录", "FREE", "", &later, 1},
	}
	for _, c := range cases {
		assert.InDelta(t, c.want, infoRate(c.level, c.validity, c.end, now), 1e-9, c.name)
	}
}

// 只有刷流记录时：免费且现在早于结束时间按 0；免费但没有结束时间按 1（不能推断成永久免费）；不是免费按优惠比例。
func TestBrushRate(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	assert.InDelta(t, 0.0, brushRate("FREE", &later, now), 1e-9)
	assert.InDelta(t, 1.0, brushRate("FREE", nil, now), 1e-9, "免费但结束时间未知")
	assert.InDelta(t, 1.0, brushRate("2XFREE", &earlier, now), 1e-9, "免费已到期")
	assert.InDelta(t, 0.3, brushRate("PERCENT_30", nil, now), 1e-9)
	assert.InDelta(t, 1.0, brushRate("", nil, now), 1e-9)
}

// 单站归属：一个站点的记录 → 它；同一个哈希被两个站点的记录命中 → tracker，tracker 不在其中 → 最近推送的；
// 没有记录 → tracker；再没有 → 分类或标签；都没有 → 不归属。
func TestAttribute(t *testing.T) {
	r := v2.NewTrackerResolverFrom(testDefs...)
	old, recent := time.Unix(1000, 0), time.Unix(2000, 0)
	two := []record{{site: "hdsky", at: old}, {site: "hdtime", at: recent}}
	assert.Equal(t, "hdsky", attribute(downloader.Torrent{Tracker: tracker("mteam")}, []record{{site: "hdsky"}}, r), "只有一个站点的记录：不看 tracker")
	assert.Equal(t, "hdsky", attribute(downloader.Torrent{Tracker: tracker("hdsky")}, two, r), "两个站点：按 tracker")
	assert.Equal(t, "hdtime", attribute(downloader.Torrent{Tracker: tracker("mteam")}, two, r), "tracker 不在其中：最近推送的")
	assert.Equal(t, "hdtime", attribute(downloader.Torrent{}, two, r), "解析不出 tracker：最近推送的")
	assert.Equal(t, "mteam", attribute(downloader.Torrent{Tracker: tracker("mteam")}, nil, r), "没有记录：tracker")
	assert.Equal(t, "hdtime", attribute(downloader.Torrent{Category: "movies", Tags: "pt-tools, HDTime"}, nil, r), "标签等于站点名")
	assert.Equal(t, "hdsky", attribute(downloader.Torrent{Category: "hdsky"}, nil, r), "分类等于站点名")
	assert.Empty(t, attribute(downloader.Torrent{Category: "movies", Tracker: "https://unknown.example/announce"}, nil, r))
}

// 台账：第一次见到记 0；之后按增量与这一刻的优惠拆成计费与不计费；负增量记 0 并重设标记；用户自己加的按 1。
func TestLedger_DeltasAndClassification(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	now := e.clock()
	later := now.Add(48 * time.Hour)
	expired := now.Add(-time.Hour)
	// a：RSS 推送的免费种（到期以前）；b：要求免费入场、免费已经到期；c：50%；d：用户自己加的（tracker 是 hdsky）
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "1", TorrentHash: ptr("aaaa"), FreeLevel: "FREE", FreeValidity: "free_until", FreeEndTime: &later})
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "2", TorrentHash: ptr("bbbb"), FreeLevel: "FREE", FreeValidity: "free_until", FreeEndTime: &expired, RequireFree: true})
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "3", TorrentHash: ptr("cccc"), FreeLevel: "PERCENT_50", FreeValidity: "not_free"})
	for _, h := range []string{"aaaa", "bbbb", "cccc", "dddd"} {
		dl.put(downloader.Torrent{InfoHash: h, Tracker: tracker("hdsky"), TotalDownloaded: 100 * gib})
	}

	e.save("hdsky", 1000*gib, 500*gib)
	assert.Zero(t, e.cum("hdsky").PTBillableCum, "第一次见到：以前的下载不算进窗口")
	assert.Zero(t, e.cum("hdsky").PTFreeCum)

	for _, h := range []string{"aaaa", "bbbb", "cccc", "dddd"} {
		dl.setDownloaded(h, 110*gib)
	}
	e.advance(2 * time.Minute)
	e.save("hdsky", 1000*gib, 500*gib)
	c := e.cum("hdsky")
	// a 免费 10；b 到期按 1 计 10；c 50% 计 5、免费 5；d 用户自加按 1 计 10
	assert.Equal(t, 25*gib, c.PTBillableCum)
	assert.Equal(t, 15*gib, c.PTFreeCum)

	// 负增量（重新加入、下载器重置）：记 0 并重设标记，之后从新的值算
	dl.setDownloaded("dddd", 1*gib)
	e.advance(2 * time.Minute)
	e.save("hdsky", 1000*gib, 500*gib)
	assert.Equal(t, 25*gib, e.cum("hdsky").PTBillableCum)
	dl.setDownloaded("dddd", 3*gib)
	e.advance(2 * time.Minute)
	e.save("hdsky", 1000*gib, 500*gib)
	assert.Equal(t, 27*gib, e.cum("hdsky").PTBillableCum)

	var mark models.RatioGuardTorrentMark
	require.NoError(t, e.db.Where("info_hash = ?", "dddd").First(&mark).Error)
	assert.Equal(t, "hdsky", mark.Site, "没有记录的按 tracker 归属")
	assert.Equal(t, 3*gib, mark.LastDownloaded)
}

// 刷流种子按同站点同种子编号的 torrent_infos 行分类：永久免费的按 0（站点照样计费时信号会触发）；
// 找不到那一行时看刷流记录自己的优惠，免费但没有结束时间按 1。
func TestLedger_BrushTorrents(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	// p：刷流推的永久免费种，torrent_infos 里有快照（哈希没记上，按编号找）
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "77", FreeLevel: "FREE", FreeValidity: "free_permanent", DownloadSource: models.DownloadSourceBrush})
	require.NoError(t, e.db.Create(&models.BrushTorrent{TaskID: 1, InfoHash: "pppp", SiteName: "hdsky", TorrentID: "77", Discount: "FREE", DownloaderID: 1, AddedAt: e.clock()}).Error)
	// q：刷流记录没有对应的 torrent_infos 行，免费但没有结束时间
	require.NoError(t, e.db.Create(&models.BrushTorrent{TaskID: 1, InfoHash: "qqqq", SiteName: "hdsky", TorrentID: "78", Discount: "FREE", DownloaderID: 1, AddedAt: e.clock()}).Error)
	// r：刷流记录免费到明天
	tomorrow := e.clock().Add(24 * time.Hour)
	require.NoError(t, e.db.Create(&models.BrushTorrent{TaskID: 1, InfoHash: "rrrr", SiteName: "hdsky", TorrentID: "79", Discount: "2XFREE", FreeEndAt: &tomorrow, DownloaderID: 1, AddedAt: e.clock()}).Error)
	for _, h := range []string{"pppp", "qqqq", "rrrr"} {
		dl.put(downloader.Torrent{InfoHash: h, Tracker: tracker("hdsky")})
	}
	e.save("hdsky", 100*gib, 10*gib)
	for _, h := range []string{"pppp", "qqqq", "rrrr"} {
		dl.setDownloaded(h, 20*gib)
	}
	e.advance(2 * time.Minute)
	e.save("hdsky", 100*gib, 10*gib)
	c := e.cum("hdsky")
	assert.Equal(t, 20*gib, c.PTBillableCum, "只有结束时间未知的那个计费")
	assert.Equal(t, 40*gib, c.PTFreeCum)
}

// 同一个哈希被两个站点的记录命中：只记给 tracker 的那个站点。
func TestLedger_SameHashTwoSites(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "1", TorrentHash: ptr("ffff"), FreeLevel: "NONE", FreeValidity: "not_free", PushTime: ptr(e.clock())})
	e.info(models.TorrentInfo{SiteName: "hdtime", TorrentID: "9", TorrentHash: ptr("ffff"), FreeLevel: "NONE", FreeValidity: "not_free", PushTime: ptr(e.clock().Add(time.Hour))})
	dl.put(downloader.Torrent{InfoHash: "ffff", Tracker: tracker("hdsky")})
	e.save("hdsky", 0, 0)
	dl.setDownloaded("ffff", 8*gib)
	e.advance(2 * time.Minute)
	e.save("hdsky", 0, 0)
	assert.Equal(t, 8*gib, e.cum("hdsky").PTBillableCum)
	assert.Zero(t, e.cum("hdtime").PTBillableCum, "只记给一个站点")
}

// 60 秒内不重复读下载器；连不上的下载器不推进它的标记（增量留到下次），样本记「有下载器没读到」。
func TestLedger_ReadIntervalAndUnreachable(t *testing.T) {
	e := newEnv(t)
	qb, tr := e.dl(1), e.dl(2)
	qb.put(downloader.Torrent{InfoHash: "aaaa", Tracker: tracker("hdsky")})
	tr.put(downloader.Torrent{InfoHash: "bbbb", Tracker: tracker("hdsky")})
	e.save("hdsky", 0, 0)
	e.advance(30 * time.Second)
	e.save("hdtime", 0, 0)
	assert.Equal(t, 1, qb.listCount(), "60 秒内只读一次")
	var n int64
	require.NoError(t, e.db.Model(&models.RatioGuardSample{}).Count(&n).Error)
	assert.EqualValues(t, 2, n, "样本照写")

	qb.setDownloaded("aaaa", 5*gib)
	tr.setDownloaded("bbbb", 7*gib)
	e.setDown(2, true)
	e.advance(time.Minute)
	e.save("hdsky", 0, 0)
	assert.Equal(t, 5*gib, e.cum("hdsky").PTBillableCum, "连不上的这次不算")
	var last models.RatioGuardSample
	require.NoError(t, e.db.Order("id DESC").First(&last).Error)
	assert.True(t, last.LedgerPartial)

	e.setDown(2, false)
	e.advance(time.Minute)
	e.save("hdsky", 0, 0)
	assert.Equal(t, 12*gib, e.cum("hdsky").PTBillableCum, "连上以后补上这段增量")
}

// 事务失败整体不生效（标记不前进、累计值不变、没有样本），下次重算同一段增量，不重复计也不丢。
func TestLedger_TransactionFailureReplays(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	dl.put(downloader.Torrent{InfoHash: "aaaa", Tracker: tracker("hdsky")})
	e.save("hdsky", 0, 0)
	dl.setDownloaded("aaaa", 4*gib)
	e.advance(2 * time.Minute)

	beforeLedgerCommit = func(*gorm.DB) error { return errors.New("磁盘满了") }
	t.Cleanup(func() { beforeLedgerCommit = nil })
	e.save("hdsky", 0, 0)
	assert.Zero(t, e.cum("hdsky").PTBillableCum)
	var mark models.RatioGuardTorrentMark
	require.NoError(t, e.db.Where("info_hash = ?", "aaaa").First(&mark).Error)
	assert.Zero(t, mark.LastDownloaded, "标记没有前进")
	var n int64
	require.NoError(t, e.db.Model(&models.RatioGuardSample{}).Count(&n).Error)
	assert.EqualValues(t, 1, n, "失败的那次没有样本")

	beforeLedgerCommit = nil
	e.advance(10 * time.Second)
	e.save("hdsky", 0, 0)
	assert.Equal(t, 4*gib, e.cum("hdsky").PTBillableCum, "重放：只计一次")
	e.advance(2 * time.Minute)
	e.save("hdsky", 0, 0)
	assert.Equal(t, 4*gib, e.cum("hdsky").PTBillableCum)
}

// 多个 OnSaved 同时进来（批量同步）：台账锁让它们串行，累计值与串行时一样。
func TestLedger_ConcurrentOnSaved(t *testing.T) {
	e := newEnv(t)
	qb, tr := e.dl(1), e.dl(2)
	for i := range 20 {
		qb.put(downloader.Torrent{InfoHash: fmt.Sprintf("a%03d", i), Tracker: tracker("hdsky")})
		tr.put(downloader.Torrent{InfoHash: fmt.Sprintf("b%03d", i), Tracker: tracker("hdtime")})
	}
	e.save("hdsky", 0, 0)
	for round := 1; round <= 5; round++ {
		for i := range 20 {
			qb.setDownloaded(fmt.Sprintf("a%03d", i), int64(round)*gib)
			tr.setDownloaded(fmt.Sprintf("b%03d", i), int64(round)*2*gib)
		}
		e.advance(2 * time.Minute)
		var wg sync.WaitGroup
		for _, site := range []string{"hdsky", "hdtime", "mteam", "hdsky", "hdtime"} {
			wg.Go(func() { e.save(site, 0, 0) })
		}
		wg.Wait()
	}
	assert.Equal(t, 100*gib, e.cum("hdsky").PTBillableCum)
	assert.Equal(t, 200*gib, e.cum("hdtime").PTBillableCum)
	var n int64
	require.NoError(t, e.db.Model(&models.RatioGuardSample{}).Count(&n).Error)
	assert.EqualValues(t, 1+5*5, n)
}

// 部分结果（上传或下载量沿用上一次的）不写样本、不判断。
func TestOnSaved_PartialIgnored(t *testing.T) {
	e := newEnv(t)
	e.g.OnUserInfoSaved(t.Context(), "hdsky", v2.UserInfo{Uploaded: 1, Downloaded: 1}, true)
	var n int64
	require.NoError(t, e.db.Model(&models.RatioGuardSample{}).Count(&n).Error)
	assert.Zero(t, n)
	var nilGuard *Guard
	nilGuard.OnUserInfoSaved(t.Context(), "hdsky", v2.UserInfo{}, false)
}

// 上次读下载器以后才加进来的种子：第一次见到时它的下载全发生在上次读以后，全部算进来（QA C3：两次检测之间推送、
// 下了一大段的付费种不能当成无法解释的计费）；上次读以前就有、只是没读到的仍记 0；重新加入（负增量且加入时间在上次见到以后）
// 按新的累计值算。下载器第一次读（没有任何标记）时一律记 0。
func TestLedger_AddedSinceLastRead(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	now := e.clock()
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "9", TorrentHash: ptr("eeee"), FreeLevel: "NONE", FreeValidity: "not_free"})
	// 下载器第一次读：加入时间再新也记 0（保护刚装上时不追算）
	dl.put(downloader.Torrent{InfoHash: "aaaa", Tracker: tracker("hdsky"), TotalDownloaded: 5 * gib, DateAdded: now.Add(time.Minute).Unix()})
	e.save("hdsky", 1000*gib, 500*gib)
	assert.Zero(t, e.cum("hdsky").PTBillableCum)

	// 两次读之间推送的付费种下了 60 GiB；另一个上次读以前就加了、没读到的旧种子不追算
	e.advance(30 * time.Minute)
	dl.put(downloader.Torrent{InfoHash: "eeee", Tracker: tracker("hdsky"), TotalDownloaded: 60 * gib, DateAdded: e.clock().Add(-10 * time.Minute).Unix()})
	dl.put(downloader.Torrent{InfoHash: "ffff", Tracker: tracker("hdsky"), TotalDownloaded: 70 * gib, DateAdded: now.Add(-48 * time.Hour).Unix()})
	e.save("hdsky", 1000*gib, 560*gib)
	assert.Equal(t, 60*gib, e.cum("hdsky").PTBillableCum, "上次读以后加进来的种子按全部下载量算")

	// 重新加入：累计值变小、加入时间在上次见到以后，按新的累计值算
	e.advance(30 * time.Minute)
	dl.setDownloaded("aaaa", 2*gib)
	dl.torrents["aaaa"].DateAdded = e.clock().Add(-5 * time.Minute).Unix()
	e.save("hdsky", 1000*gib, 562*gib)
	assert.Equal(t, 62*gib, e.cum("hdsky").PTBillableCum)
}

// 空下载器也记下读过的时间：之后第一次推送进来的付费种按全部下载量算。
func TestLedger_EmptyDownloaderRemembersRead(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "9", TorrentHash: ptr("eeee"), FreeLevel: "NONE", FreeValidity: "not_free"})
	e.save("hdsky", 1000*gib, 500*gib)
	e.advance(30 * time.Minute)
	dl.put(downloader.Torrent{InfoHash: "eeee", Tracker: tracker("hdsky"), TotalDownloaded: 60 * gib, DateAdded: e.clock().Add(-10 * time.Minute).Unix()})
	e.save("hdsky", 1000*gib, 560*gib)
	assert.Equal(t, 60*gib, e.cum("hdsky").PTBillableCum)
}

// 重新加入、新累计值比旧标记大（QA X1 的 Q）：加入时间变了就按新的累计值算，不只算差值。
func TestLedger_ReaddedLargerTotal(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "9", TorrentHash: ptr("qqqq"), FreeLevel: "NONE", FreeValidity: "not_free"})
	dl.put(downloader.Torrent{InfoHash: "zzzz", Tracker: tracker("hdsky")}) // 让下载器先有读取记录
	e.save("hdsky", 1000*gib, 500*gib)
	e.advance(10 * time.Minute)
	dl.put(downloader.Torrent{InfoHash: "qqqq", Tracker: tracker("hdsky"), TotalDownloaded: 10 * gib, DateAdded: e.clock().Add(-time.Minute).Unix()})
	e.save("hdsky", 1000*gib, 510*gib)
	require.Equal(t, 10*gib, e.cum("hdsky").PTBillableCum)
	// 删掉连数据重新加入，重下到 30 GiB
	e.advance(30 * time.Minute)
	dl.setDownloaded("qqqq", 30*gib)
	dl.torrents["qqqq"].DateAdded = e.clock().Add(-20 * time.Minute).Unix()
	e.save("hdsky", 1000*gib, 540*gib)
	assert.Equal(t, 40*gib, e.cum("hdsky").PTBillableCum, "重新加入以后下的 30 GiB 全算")
}
