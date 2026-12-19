package scheduler

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// newReseedCleanupRig 是自动删种 + 一台假下载器 qb1（设置里有这台，辅种记录按它的编号认）。
func newReseedCleanupRig(t *testing.T) (*CleanupMonitor, *schedFakeDownloader, uint) {
	t.Helper()
	fake := newSchedFakeDownloader("qb1")
	cm := newCleanupMonitorWithFake(t, fake)
	ds := models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true}
	require.NoError(t, cm.db.Create(&ds).Error)
	return cm, fake, ds.ID
}

// reseedCfg 是按分享率删（达到 2 就删）、不保护下载中与 H&R、不限最短保种时间的设置。
func reseedCfg() *models.SettingsGlobal {
	cfg := baseCfg()
	cfg.CleanupMinRatio = 2
	cfg.CleanupProtectDL, cfg.CleanupProtectHR = false, false
	return cfg
}

// dataAt 是放在 path 这份数据上的种子（辅种与原种子的内容路径相同，共用数据）。
func dataAt(tor downloader.Torrent, path string) downloader.Torrent {
	tor.SavePath, tor.ContentPath = "/data", path
	return tor
}

// addReseed 写一条辅种记录：hash 是辅种的种子、src 是原种子。jobState 不为空时记录是 queued、带一个这个状态的任务。
func addReseed(t *testing.T, db *gorm.DB, dlID uint, hash, src, state, jobState string) {
	t.Helper()
	rec := models.ReseedRecord{
		InfoHash: hash, SiteName: "site-" + hash, TorrentID: "1", SourceHash: src, DownloaderID: dlID, Name: "R-" + hash, State: state,
	}
	if jobState != "" {
		j := models.TorrentTransferJob{
			Kind: models.JobKindReseed, SourceDownloaderID: dlID, TargetDownloaderID: dlID, InfoHash: hash, State: jobState,
		}
		require.NoError(t, db.Create(&j).Error)
		rec.State, rec.JobID = models.ReseedQueued, &j.ID
	}
	require.NoError(t, db.Create(&rec).Error)
}

// removed 是这一轮删掉的种子（按批次拼起来）。
func removed(fake *schedFakeDownloader) []string {
	var out []string
	for _, b := range fake.removedBatch {
		out = append(out, b...)
	}
	return out
}

// 原种子还在时，辅种不单独按删种条件删：校验完就被删掉，等于白读一遍硬盘、也腾不出空间。没有辅种记录时照常删（对照）。
func TestCleanup_ReseedNotDeletedWhileSourcePresent(t *testing.T) {
	setup := func(t *testing.T, record bool) (*CleanupMonitor, *schedFakeDownloader) {
		cm, fake, dlID := newReseedCleanupRig(t)
		src := dataAt(seedingTorrent("src", "hash-src", "Movie", 10, 1), "/data/Movie")
		seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 10, 3), "/data/Movie")
		fake.torrents = []downloader.Torrent{src, seed}
		if record {
			addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")
		}
		return cm, fake
	}

	cm, fake := setup(t, true)
	res := cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Empty(t, fake.removedBatch, "辅种只看原种子")
	assert.Equal(t, 1, res.Reseed)
	assert.Equal(t, 1, res.Candidates, "辅种不算在候选里")
	assert.Equal(t, 2, res.Managed)

	cm, fake = setup(t, false)
	cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Equal(t, []string{"seed"}, removed(fake), "不是辅种：照常按条件删")
}

// 原种子按条件删的时候辅种一起删：最短保种时间对它不起作用，数据没有别的种子用着，连数据删。
func TestCleanup_ReseedDeletedWithSource(t *testing.T) {
	cm, fake, dlID := newReseedCleanupRig(t)
	cfg := reseedCfg()
	cfg.CleanupMinRetainH = 24
	src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 3), "/data/Movie")
	seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 0, 0.1), "/data/Movie")
	seed.DateAdded = time.Now().Add(-time.Hour).Unix()
	fake.torrents = []downloader.Torrent{src, seed}
	addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")
	hash := "hash-seed"
	pushed := true
	dl := dlID
	require.NoError(t, cm.db.Create(&models.TorrentInfo{
		SiteName: "site-hash-seed", TorrentID: "1", TorrentHash: &hash, IsPushed: &pushed, DownloaderID: &dl, DownloaderName: "qb1",
	}).Error)

	res := cm.processDownloader(cfg, fake, "qb1")
	require.Len(t, fake.removedBatch, 1)
	assert.Equal(t, []string{"src", "seed"}, fake.removedBatch[0])
	assert.Equal(t, []bool{true}, fake.removeDataFlags, "两个一起删，数据没人用了")
	assert.Equal(t, 2, res.Deleted)
	assert.Empty(t, res.ProtectedItems, "只命中 soft 保护的辅种不列在受保护里")
	assert.Equal(t, 0, res.Protected)
	require.Len(t, res.Items, 2)
	assert.Equal(t, []string{"辅种：原种子「Movie」这一轮删除，跟着一起删"}, res.Items[1].Reasons)

	var info models.TorrentInfo
	require.NoError(t, cm.db.Where("torrent_hash = ?", "hash-seed").Take(&info).Error)
	assert.True(t, info.IsExpired, "辅种的记录也标成已过期")
}

// 带 hard 保护（保留标签、保护标签、H&R）的辅种不跟着删：原种子只删种子、保留数据。
// H&R 删除前不复查（标签会复查），要在判断时就挡住。
func TestCleanup_ReseedHardProtectedStays(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, db *gorm.DB, cfg *models.SettingsGlobal, seed *downloader.Torrent)
	}{
		{"保留标签", func(_ *testing.T, _ *gorm.DB, _ *models.SettingsGlobal, seed *downloader.Torrent) {
			seed.Tags = models.KeepTag
		}},
		{"H&R 没做满", func(t *testing.T, db *gorm.DB, cfg *models.SettingsGlobal, _ *downloader.Torrent) {
			cfg.CleanupProtectHR = true
			hash := "hash-seed"
			require.NoError(t, db.Create(&models.TorrentInfo{
				SiteName: "site-hash-seed", TorrentID: "1", TorrentHash: &hash, HasHR: true, HRSeedTimeH: 72,
			}).Error)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cm, fake, dlID := newReseedCleanupRig(t)
			cfg := reseedCfg()
			src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 3), "/data/Movie")
			seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 1, 0.1), "/data/Movie")
			tc.setup(t, cm.db, cfg, &seed)
			fake.torrents = []downloader.Torrent{src, seed}
			addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")

			res := cm.processDownloader(cfg, fake, "qb1")
			assert.Equal(t, []string{"src"}, removed(fake))
			assert.Equal(t, []bool{false}, fake.removeDataFlags, "辅种还用着数据")
			assert.Equal(t, 0, res.Reseed)
			require.Len(t, res.ProtectedItems, 1, "带 hard 保护的辅种照常列在受保护里")
			assert.Equal(t, "hash-seed", res.ProtectedItems[0].InfoHash)
		})
	}
}

// 原种子不在了（手动删的、刷流删的、转走的）、记录对不上数据（数据挪走了、同一个种子后来另外下了一份）的辅种按普通种子管。
func TestCleanup_ReseedManagedNormallyWithoutSource(t *testing.T) {
	cases := []struct {
		name     string
		torrents func(src, seed downloader.Torrent) []downloader.Torrent
	}{
		{"原种子不在了", func(_, seed downloader.Torrent) []downloader.Torrent { return []downloader.Torrent{seed} }},
		{"不共用数据", func(src, seed downloader.Torrent) []downloader.Torrent {
			return []downloader.Torrent{src, dataAt(seed, "/data/Other")}
		}},
		{"和别的种子共用、不和原种子共用", func(src, seed downloader.Torrent) []downloader.Torrent {
			other := dataAt(seedingTorrent("other", "hash-other", "Other", 10, 1), "/data/Other")
			return []downloader.Torrent{src, other, dataAt(seed, "/data/Other")}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cm, fake, dlID := newReseedCleanupRig(t)
			src := dataAt(seedingTorrent("src", "hash-src", "Movie", 10, 1), "/data/Movie")
			seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 10, 3), "/data/Movie")
			fake.torrents = tc.torrents(src, seed)
			addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")

			res := cm.processDownloader(reseedCfg(), fake, "qb1")
			assert.Equal(t, []string{"seed"}, removed(fake))
			assert.Equal(t, 0, res.Reseed)
		})
	}
}

// 只认留下了种子的辅种记录（同站点做种容量）：辅种成了、任务还在且没有撤回失败取消；还要是加进这台下载器的。
func TestCleanup_ReseedRecordStates(t *testing.T) {
	cases := []struct {
		name            string
		state, jobState string
		otherDL         bool
		follows         bool
	}{
		{name: "辅种成了", state: models.ReseedDone, follows: true},
		{name: "任务在校验", jobState: models.TransferChecking, follows: true},
		{name: "任务完成还没归档", jobState: models.TransferDone, follows: true},
		{name: "任务撤回", jobState: models.TransferRolledBack},
		{name: "任务失败", jobState: models.TransferFailed},
		{name: "任务取消", jobState: models.TransferCanceled},
		{name: "任务没了", state: models.ReseedQueued},
		{name: "失败", state: models.ReseedFailed},
		{name: "已撤回", state: models.ReseedRolledBack},
		{name: "已取消", state: models.ReseedCanceled},
		{name: "在等原种子", state: models.ReseedWaiting},
		{name: "别的下载器", state: models.ReseedDone, otherDL: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cm, fake, dlID := newReseedCleanupRig(t)
			src := dataAt(seedingTorrent("src", "hash-src", "Movie", 10, 1), "/data/Movie")
			seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 10, 3), "/data/Movie")
			fake.torrents = []downloader.Torrent{src, seed}
			id := dlID
			if tc.otherDL {
				other := models.DownloaderSetting{Name: "qb2", Type: "qbittorrent", URL: "http://127.0.0.1:2", Enabled: true}
				require.NoError(t, cm.db.Create(&other).Error)
				id = other.ID
			}
			addReseed(t, cm.db, id, "hash-seed", "hash-src", tc.state, tc.jobState)

			res := cm.processDownloader(reseedCfg(), fake, "qb1")
			if tc.follows {
				assert.Empty(t, fake.removedBatch)
				assert.Equal(t, 1, res.Reseed)
				return
			}
			assert.Equal(t, []string{"seed"}, removed(fake))
			assert.Equal(t, 0, res.Reseed)
		})
	}
}

// 辅种的辅种一层层跟：原种子删了，跟着它的辅种删，跟着那个辅种的也删；中间那个不删（hard 保护）时，后面的也不删。
func TestCleanup_ReseedChain(t *testing.T) {
	setup := func(t *testing.T, keepMiddle bool) (*CleanupMonitor, *schedFakeDownloader) {
		cm, fake, dlID := newReseedCleanupRig(t)
		src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 3), "/data/Movie")
		mid := dataAt(seedingTorrent("mid", "hash-mid", "Movie", 10, 0.1), "/data/Movie")
		last := dataAt(seedingTorrent("last", "hash-last", "Movie", 1, 0.1), "/data/Movie")
		if keepMiddle {
			mid.Tags = models.KeepTag
		}
		fake.torrents = []downloader.Torrent{last, mid, src}
		addReseed(t, cm.db, dlID, "hash-mid", "hash-src", models.ReseedDone, "")
		addReseed(t, cm.db, dlID, "hash-last", "hash-mid", models.ReseedDone, "")
		return cm, fake
	}

	cm, fake := setup(t, false)
	cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.ElementsMatch(t, []string{"src", "mid", "last"}, removed(fake))
	assert.Equal(t, []bool{true}, fake.removeDataFlags)

	cm, fake = setup(t, true)
	cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Equal(t, []string{"src"}, removed(fake), "跟着的辅种还在：它的辅种不删")
	assert.Equal(t, []bool{false}, fake.removeDataFlags)
}

// 辅种连成环（原种子删了以后又被辅种加回来）：最早加进下载器的那个当原种子，按条件判断；另一个跟着它。
func TestCleanup_ReseedCycle(t *testing.T) {
	setup := func(t *testing.T, oldRatio, newRatio float64) (*CleanupMonitor, *schedFakeDownloader) {
		cm, fake, dlID := newReseedCleanupRig(t)
		old := dataAt(seedingTorrent("old", "hash-old", "Movie", 100, oldRatio), "/data/Movie")
		young := dataAt(seedingTorrent("young", "hash-young", "Movie", 10, newRatio), "/data/Movie")
		fake.torrents = []downloader.Torrent{young, old}
		addReseed(t, cm.db, dlID, "hash-old", "hash-young", models.ReseedDone, "")
		addReseed(t, cm.db, dlID, "hash-young", "hash-old", models.ReseedDone, "")
		return cm, fake
	}

	cm, fake := setup(t, 3, 0.1)
	res := cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.ElementsMatch(t, []string{"old", "young"}, removed(fake))
	assert.Equal(t, 1, res.Reseed)

	cm, fake = setup(t, 0.1, 3)
	res = cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Empty(t, fake.removedBatch, "后加的那个跟着先加的")
	assert.Equal(t, 1, res.Reseed)
}

// 紧急清理：辅种跟着原种子整组挑（只命中 soft 保护也一样），不单独挑；辅种带 hard 保护时整组不挑，删原种子腾不出空间。
func TestCleanup_ReseedEmergency(t *testing.T) {
	setup := func(t *testing.T, keepSeed bool) (*CleanupMonitor, *schedFakeDownloader) {
		cm, fake, dlID := newReseedCleanupRig(t)
		src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 0.5), "/data/Movie")
		src.TotalSize = 100 << 30
		seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 0, 0.1), "/data/Movie")
		seed.TotalSize, seed.DateAdded = 100<<30, time.Now().Add(-time.Hour).Unix()
		if keepSeed {
			seed.Tags = models.KeepTag
		}
		other := dataAt(seedingTorrent("other", "hash-other", "Other", 50, 0.1), "/data/Other")
		other.TotalSize = 100 << 30
		fake.torrents = []downloader.Torrent{seed, src, other}
		fake.diskInfo = downloader.DiskInfo{FreeSpace: 10 << 30}
		addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")
		return cm, fake
	}
	cfg := reseedCfg()
	cfg.CleanupMinRatio = 0
	cfg.CleanupMaxSeedTimeH = 1000
	cfg.CleanupMinRetainH = 24
	cfg.CleanupDiskProtect, cfg.CleanupMinDiskSpaceGB = true, 50

	// 原种子分数最高（做种最久）：整组挑上，辅种的原因写跟着原种子
	cm, fake := setup(t, false)
	res := cm.processDownloader(cfg, fake, "qb1")
	assert.ElementsMatch(t, []string{"src", "seed"}, removed(fake))
	assert.True(t, res.Emergency)
	reasons := map[string][]string{}
	for _, it := range res.Items {
		reasons[it.InfoHash] = it.Reasons
	}
	assert.Equal(t, []string{"辅种：原种子「Movie」这一轮删除，跟着一起删"}, reasons["hash-seed"])
	assert.Contains(t, reasons["hash-src"][0], "紧急清理")

	cm, fake = setup(t, true)
	cm.processDownloader(cfg, fake, "qb1")
	assert.Equal(t, []string{"other"}, removed(fake), "辅种留着，删原种子腾不出空间")
}

// 删除前复查：原种子刚带上保留标签、不删了，跟着它的辅种也不删。
func TestCleanup_ReseedRecheckKeepsFollower(t *testing.T) {
	cm, fake, dlID := newReseedCleanupRig(t)
	src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 3), "/data/Movie")
	seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 1, 0.1), "/data/Movie")
	solo := dataAt(seedingTorrent("solo", "hash-solo", "Solo", 100, 3), "/data/Solo")
	fake.torrents = []downloader.Torrent{src, seed, solo}
	addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")
	fake.beforeSecondList = func() {
		kept := src
		kept.Tags = models.KeepTag
		fake.torrents = []downloader.Torrent{kept, seed, solo}
	}

	res := cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Equal(t, []string{"solo"}, removed(fake))
	assert.Equal(t, []string{
		"1 个种子删除前不在下载器里了，或者带上了保留、保护标签，没有删",
		"1 个辅种跟着的原种子这一轮没有删，它们也没有删",
	}, res.Notes, "辅种不是因为标签没删的，分开写")
	require.Len(t, res.Items, 1)
	assert.Equal(t, "hash-solo", res.Items[0].InfoHash)
}

// 删除前复查：一串辅种（辅种的辅种……）跟着原种子删，原种子不删了时一个也不删。
func TestCleanup_ReseedRecheckKeepsChain(t *testing.T) {
	cm, fake, dlID := newReseedCleanupRig(t)
	src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 3), "/data/Movie")
	chain := []downloader.Torrent{src}
	prev := "hash-src"
	for _, id := range []string{"r1", "r2", "r3", "r4", "r5"} {
		r := dataAt(seedingTorrent(id, "hash-"+id, "Movie", 1, 0.1), "/data/Movie")
		chain = append(chain, r)
		addReseed(t, cm.db, dlID, r.InfoHash, prev, models.ReseedDone, "")
		prev = r.InfoHash
	}
	fake.torrents = chain
	fake.beforeSecondList = func() {
		fresh := append([]downloader.Torrent{}, chain...)
		fresh[0].Tags = models.KeepTag
		fake.torrents = fresh
	}

	res := cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Empty(t, fake.removedBatch)
	assert.Equal(t, []string{
		"1 个种子删除前不在下载器里了，或者带上了保留、保护标签，没有删",
		"5 个辅种跟着的原种子这一轮没有删，它们也没有删",
	}, res.Notes)
}

// 设置里查不到这台下载器时认不出哪些辅种是加进它的：都按普通种子管。
func TestCleanup_ReseedUnknownDownloader(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	cm := newCleanupMonitorWithFake(t, fake)
	src := dataAt(seedingTorrent("src", "hash-src", "Movie", 10, 1), "/data/Movie")
	seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 10, 3), "/data/Movie")
	fake.torrents = []downloader.Torrent{src, seed}
	addReseed(t, cm.db, 7, "hash-seed", "hash-src", models.ReseedDone, "")

	res := cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Equal(t, []string{"seed"}, removed(fake))
	assert.Equal(t, 0, res.Reseed)
}

// 紧急清理不挑硬链接进媒体库的辅种：它的原种子整组挑不上（删了库里的链接还占着空间）。
func TestCleanup_ReseedEmergencyLinkedFollower(t *testing.T) {
	cm, fake, dlID := newReseedCleanupRig(t)
	require.NoError(t, cm.db.AutoMigrate(&models.MediaTransferHistory{}, &models.MediaOrganizeSetting{}))
	src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 0.5), "/data/Movie")
	seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 100, 0.1), "/data/Movie")
	other := dataAt(seedingTorrent("other", "hash-other", "Other", 50, 0.1), "/data/Other")
	for _, tor := range []*downloader.Torrent{&src, &seed, &other} {
		tor.TotalSize = 100 << 30
	}
	fake.torrents = []downloader.Torrent{seed, src, other}
	fake.diskInfo = downloader.DiskInfo{FreeSpace: 10 << 30}
	addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")
	require.NoError(t, cm.db.Create(&models.MediaTransferHistory{
		DownloaderName: "qb1", InfoHash: "hash-seed", SourcePath: "/data/Movie/a.mkv", Status: models.MediaTransferDone,
		Mode: models.MediaModeHardlink,
	}).Error)
	cfg := reseedCfg()
	cfg.CleanupMinRatio, cfg.CleanupMaxSeedTimeH = 0, 1000
	cfg.CleanupDiskProtect, cfg.CleanupMinDiskSpaceGB = true, 50

	cm.processDownloader(cfg, fake, "qb1")
	assert.Equal(t, []string{"other"}, removed(fake))
}

// 紧急清理（qBittorrent 不建子文件夹的多文件种子，按文件认共用）：组里有辅种、它的原种子却不在组里时整组不挑；
// 挑上的组里有原种子、跟着它的辅种却不在组里（文件不和组里别的种子重叠）时，辅种也跟着删。
func TestCleanup_ReseedEmergencyFlatFiles(t *testing.T) {
	flat := func(id string, seedH int) downloader.Torrent {
		tor := seedingTorrent(id, "hash-"+id, id, seedH, 0.1)
		tor.SavePath, tor.ContentPath, tor.TotalSize = "/data", "/data", 100<<30
		return tor
	}
	setup := func(t *testing.T, files map[string][]downloader.TorrentFile, torrents ...downloader.Torrent) (*CleanupMonitor, *schedFakeDownloader) {
		cm, fake, dlID := newReseedCleanupRig(t)
		fake.torrents, fake.files = torrents, files
		fake.diskInfo = downloader.DiskInfo{FreeSpace: 10 << 30}
		addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")
		return cm, fake
	}
	cfg := reseedCfg()
	cfg.CleanupMinRatio, cfg.CleanupMaxSeedTimeH = 0, 1000
	cfg.CleanupDiskProtect, cfg.CleanupMinDiskSpaceGB = true, 50
	file := func(names ...string) []downloader.TorrentFile {
		var out []downloader.TorrentFile
		for _, n := range names {
			out = append(out, downloader.TorrentFile{Name: n})
		}
		return out
	}

	// big 分数最高，和辅种共用 a；辅种和原种子共用 b，big 和原种子不共用：big 那组缺原种子，不挑，改挑原种子那组
	cm, fake := setup(t, map[string][]downloader.TorrentFile{
		"big": file("a"), "seed": file("a", "b"), "src": file("b"),
	}, flat("big", 300), flat("seed", 1), flat("src", 100))
	cm.processDownloader(cfg, fake, "qb1")
	assert.ElementsMatch(t, []string{"src", "seed"}, removed(fake), "辅种不跟着别的种子删")

	// big 和原种子共用 a，原种子和辅种共用 b：挑上 big 那组（含原种子），辅种跟着原种子删
	cm, fake = setup(t, map[string][]downloader.TorrentFile{
		"big": file("a"), "src": file("a", "b"), "seed": file("b"),
	}, flat("big", 300), flat("src", 100), flat("seed", 1))
	res := cm.processDownloader(cfg, fake, "qb1")
	assert.ElementsMatch(t, []string{"big", "src", "seed"}, removed(fake))
	for _, it := range res.Items {
		if it.InfoHash == "hash-seed" {
			assert.Equal(t, []string{"辅种：原种子「src」这一轮删除，跟着一起删"}, it.Reasons)
		}
	}
}

// 读不到辅种记录时分不清哪些是辅种：这一轮不删。
func TestCleanup_ReseedLinksErrorSkipsRound(t *testing.T) {
	cm, fake, _ := newReseedCleanupRig(t)
	fake.torrents = []downloader.Torrent{dataAt(seedingTorrent("solo", "hash-solo", "Solo", 100, 3), "/data/Solo")}
	require.NoError(t, cm.db.Migrator().DropTable(&models.ReseedRecord{}))

	res := cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Contains(t, res.Error, "读取辅种记录失败")
	assert.Contains(t, res.Error, "这一轮不删")
	assert.Empty(t, fake.removedBatch)
}

// 刷流任务正在管的种子按刷流任务的规则删，就算有辅种记录也不当成跟着原种子的辅种。
func TestCleanup_ReseedBrushOwnedIsBrush(t *testing.T) {
	cm, fake, dlID := newReseedCleanupRig(t)
	src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 3), "/data/Movie")
	seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 1, 0.1), "/data/Movie")
	fake.torrents = []downloader.Torrent{src, seed}
	addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")
	addActiveBrush(t, cm.db, "qb1", "hash-seed")

	res := cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Equal(t, []string{"src"}, removed(fake), "刷流的种子不跟着删")
	assert.Equal(t, 1, res.Brush)
	assert.Equal(t, 0, res.Reseed)
}

// 预览的个数：管理范围里的 = 受保护的 + 候选 + 跟着原种子的辅种。
func TestCleanup_ReseedCounts(t *testing.T) {
	cm, fake, dlID := newReseedCleanupRig(t)
	cfg := reseedCfg()
	cfg.CleanupMinRetainH = 24
	src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 1), "/data/Movie")
	young := dataAt(seedingTorrent("young", "hash-young", "Movie", 0, 3), "/data/Movie")
	young.DateAdded = time.Now().Unix()
	kept := dataAt(seedingTorrent("kept", "hash-kept", "Movie", 100, 3), "/data/Movie")
	kept.Tags = models.KeepTag
	solo := dataAt(seedingTorrent("solo", "hash-solo", "Solo", 0, 0.1), "/data/Solo")
	solo.DateAdded = time.Now().Unix()
	fake.torrents = []downloader.Torrent{src, young, kept, solo}
	addReseed(t, cm.db, dlID, "hash-young", "hash-src", models.ReseedDone, "")
	addReseed(t, cm.db, dlID, "hash-kept", "hash-src", models.ReseedDone, "")

	res, plan := cm.decideOn(cfg, fake, "qb1", fake.torrents)
	assert.Equal(t, 4, res.Managed)
	assert.Equal(t, 1, res.Reseed, "刚加的辅种只命中最短保种时间：跟着原种子")
	assert.Equal(t, 2, res.Protected, "带保留标签的辅种与刚加的普通种子")
	assert.Equal(t, 1, res.Candidates)
	assert.Equal(t, res.Managed, res.Protected+res.Candidates+res.Reseed)
	assert.Empty(t, res.Items)
	assert.Empty(t, plan.withData)
}

func TestReseedFollows(t *testing.T) {
	tor := func(hash, path string, added int64) downloader.Torrent {
		return downloader.Torrent{ID: hash, InfoHash: hash, SavePath: "/d", ContentPath: path, DateAdded: added}
	}
	all := []downloader.Torrent{
		tor("a", "/d/x", 1), tor("b", "/d/x", 2), tor("c", "/d/x", 3),
		tor("p", "/d/y", 5), tor("q", "/d/y", 4),
	}
	links := map[string]string{
		"b": "a", "c": "b", // 一条链
		"p": "q", "q": "p", // 一个环：q 先加进下载器
		"a": "gone", // 原种子不在了
	}
	got := reseedFollows(all, links, downloader.NewDataSharing(all, nil))
	assert.Equal(t, map[string]string{"b": "a", "c": "b", "p": "q"}, got)
	assert.Nil(t, reseedFollows(all, nil, downloader.NewDataSharing(all, nil)))

	// 同时加进下载器的按 info hash：小的当原种子
	same := []downloader.Torrent{tor("n", "/d/z", 7), tor("m", "/d/z", 7)}
	got = reseedFollows(same, map[string]string{"m": "n", "n": "m"}, downloader.NewDataSharing(same, nil))
	assert.Equal(t, map[string]string{"n": "m"}, got)
}

func TestReseedFollowersTogether(t *testing.T) {
	f := reseedFollowers{of: map[string]string{"seed": "src"}}
	seed := downloader.Torrent{ID: "seed", InfoHash: "seed"}
	src := downloader.Torrent{ID: "src", InfoHash: "src"}
	assert.False(t, f.together([]downloader.Torrent{seed}, map[string]bool{}), "原种子不删：辅种不单独删")
	assert.True(t, f.together([]downloader.Torrent{seed, src}, map[string]bool{}))
	assert.True(t, f.together([]downloader.Torrent{seed}, map[string]bool{"src": true}), "原种子已经要删")
	assert.True(t, reseedFollowers{}.together([]downloader.Torrent{seed}, nil))
}

// 原种子有进行中的辅种任务（新种子在校验，或者还没加进下载器）时这一轮不删它：删了任务就没有数据，
// 推送前辅种的入口会接着整份下载。在校验的新种子跟着原种子，也不单独删。任务结束以后照常一起删。
func TestCleanup_ReseedBusySourceHeld(t *testing.T) {
	cases := []struct {
		name     string
		jobState string
		present  bool
		deleted  []string
		reseed   int
	}{
		{name: "新种子在校验", jobState: models.TransferChecking, present: true, reseed: 1},
		{name: "新种子还没加进下载器", jobState: models.TransferExported},
		{name: "任务完成了", jobState: models.TransferDone, present: true, deleted: []string{"src", "seed"}, reseed: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cm, fake, dlID := newReseedCleanupRig(t)
			cfg := reseedCfg()
			cfg.CleanupMinRetainH, cfg.CleanupProtectDL = 24, true
			src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 3), "/data/Movie")
			fake.torrents = []downloader.Torrent{src}
			if tc.present {
				seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 0, 0), "/data/Movie")
				seed.State, seed.Progress, seed.DateAdded = downloader.TorrentChecking, 0.4, time.Now().Unix()
				fake.torrents = append(fake.torrents, seed)
			}
			addReseed(t, cm.db, dlID, "hash-seed", "hash-src", "", tc.jobState)

			res := cm.processDownloader(cfg, fake, "qb1")
			assert.ElementsMatch(t, tc.deleted, removed(fake))
			assert.Equal(t, tc.reseed, res.Reseed)
			if tc.deleted != nil {
				return
			}
			assert.Equal(t, 1, res.Protected)
			require.Len(t, res.ProtectedItems, 1)
			assert.Equal(t, "hash-src", res.ProtectedItems[0].InfoHash)
			assert.Equal(t, []string{"有进行中的辅种任务（「R-hash-seed」）要用它的数据，任务结束以后再判断"}, res.ProtectedItems[0].Reasons)
		})
	}
}

// 有进行中的辅种任务要用它数据的辅种不跟着它的原种子删：原种子只删种子、保留数据；只命中 soft 保护的原因改成辅种任务，
// hard 保护的原因照旧。
func TestCleanup_ReseedBusyFollowerStays(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*downloader.Torrent)
		why  string
	}{
		{"只命中最短保种时间", func(tor *downloader.Torrent) { tor.DateAdded = time.Now().Unix() }, "有进行中的辅种任务（「R-hash-new」）要用它的数据，任务结束以后再判断"},
		{"候选", func(*downloader.Torrent) {}, "有进行中的辅种任务（「R-hash-new」）要用它的数据，任务结束以后再判断"},
		{"带保留标签", func(tor *downloader.Torrent) { tor.Tags = models.KeepTag }, "带保留标签（pt-tools-keep）"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cm, fake, dlID := newReseedCleanupRig(t)
			cfg := reseedCfg()
			cfg.CleanupMinRetainH = 24
			root := dataAt(seedingTorrent("root", "hash-root", "Movie", 100, 3), "/data/Movie")
			mid := dataAt(seedingTorrent("mid", "hash-mid", "Movie", 50, 0.1), "/data/Movie")
			tc.mod(&mid)
			fake.torrents = []downloader.Torrent{root, mid}
			addReseed(t, cm.db, dlID, "hash-mid", "hash-root", models.ReseedDone, "")
			addReseed(t, cm.db, dlID, "hash-new", "hash-mid", "", models.TransferExported)

			res := cm.processDownloader(cfg, fake, "qb1")
			assert.Equal(t, []string{"root"}, removed(fake))
			assert.Equal(t, []bool{false}, fake.removeDataFlags, "辅种任务要用的数据留着")
			assert.Equal(t, 0, res.Reseed)
			require.Len(t, res.ProtectedItems, 1)
			assert.Equal(t, []string{tc.why}, res.ProtectedItems[0].Reasons)
		})
	}
}

// 紧急清理不挑有进行中的辅种任务要用它数据的种子那一组。
func TestCleanup_ReseedBusyEmergency(t *testing.T) {
	cm, fake, dlID := newReseedCleanupRig(t)
	src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 0.5), "/data/Movie")
	other := dataAt(seedingTorrent("other", "hash-other", "Other", 50, 0.1), "/data/Other")
	src.TotalSize, other.TotalSize = 100<<30, 100<<30
	fake.torrents = []downloader.Torrent{src, other}
	fake.diskInfo = downloader.DiskInfo{FreeSpace: 10 << 30}
	addReseed(t, cm.db, dlID, "hash-new", "hash-src", "", models.TransferExported)
	cfg := reseedCfg()
	cfg.CleanupMinRatio, cfg.CleanupMaxSeedTimeH = 0, 1000
	cfg.CleanupDiskProtect, cfg.CleanupMinDiskSpaceGB = true, 50

	res := cm.processDownloader(cfg, fake, "qb1")
	assert.Equal(t, []string{"other"}, removed(fake))
	assert.True(t, res.Emergency)
}

// 判断以后、删除以前刚建的辅种任务要用原种子的数据：删除锁里再读一次，原种子和跟着它的辅种都不删，别的照删。
func TestCleanup_ReseedBusyAtRecheck(t *testing.T) {
	cm, fake, dlID := newReseedCleanupRig(t)
	src := dataAt(seedingTorrent("src", "hash-src", "Movie", 100, 3), "/data/Movie")
	seed := dataAt(seedingTorrent("seed", "hash-seed", "Movie", 1, 0.1), "/data/Movie")
	solo := dataAt(seedingTorrent("solo", "hash-solo", "Solo", 100, 3), "/data/Solo")
	fake.torrents = []downloader.Torrent{src, seed, solo}
	addReseed(t, cm.db, dlID, "hash-seed", "hash-src", models.ReseedDone, "")
	fake.beforeSecondList = func() { addReseed(t, cm.db, dlID, "hash-new", "hash-src", "", models.TransferExported) }

	res := cm.processDownloader(reseedCfg(), fake, "qb1")
	assert.Equal(t, []string{"solo"}, removed(fake))
	assert.Equal(t, []string{
		"1 个种子删除前有了进行中的辅种任务要用它的数据，没有删",
		"1 个辅种跟着的原种子这一轮没有删，它们也没有删",
	}, res.Notes)
	require.Len(t, res.Items, 1)
	assert.Equal(t, "hash-solo", res.Items[0].InfoHash)
	assert.Equal(t, 1, res.Deleted)
}

// 读不到进行中的辅种任务时分不清哪些数据还要用：这一轮不删（判断时与删除前都一样）。
func TestCleanup_ReseedBusyErrorSkipsRound(t *testing.T) {
	for _, failAt := range []int{1, 2} {
		t.Run(map[int]string{1: "判断时", 2: "删除前"}[failAt], func(t *testing.T) {
			cm, fake, _ := newReseedCleanupRig(t)
			fake.torrents = []downloader.Torrent{dataAt(seedingTorrent("solo", "hash-solo", "Solo", 100, 3), "/data/Solo")}
			orig := pendingReseedSources
			t.Cleanup(func() { pendingReseedSources = orig })
			calls := 0
			pendingReseedSources = func(db *gorm.DB, id uint) (map[string]string, error) {
				calls++
				if calls == failAt {
					return nil, errors.New("读取进行中的辅种任务失败: boom")
				}
				return orig(db, id)
			}

			res := cm.processDownloader(reseedCfg(), fake, "qb1")
			assert.Empty(t, fake.removedBatch)
			want := map[int]string{
				1: "读取进行中的辅种任务失败: boom，这一轮不删",
				2: "删除前读取进行中的辅种任务失败: boom，这一轮不删",
			}[failAt]
			assert.Equal(t, want, res.Error)
		})
	}
}

func TestBusyWhy(t *testing.T) {
	assert.Equal(t, "有进行中的辅种任务（「Movie」）要用它的数据，任务结束以后再判断", busyWhy("Movie"))
	assert.Equal(t, "有进行中的辅种任务要用它的数据，任务结束以后再判断", busyWhy(""), "辅种记录没有名字时不写空括号")
}
