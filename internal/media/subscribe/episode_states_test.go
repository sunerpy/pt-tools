package subscribe

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 条目详情和按条目搜索都从库里认集。推送记录中的季名、范围不能覆盖同一下载器上该种子的实际选集。
func TestEpisodeStatesLinkedAndPushed(t *testing.T) {
	for _, tc := range []struct {
		name, status, title, selected string
		dl                            uint
		episode                       int
		whole                         bool
		want                          []int
	}{
		{"文件列表只选其中一集", models.MediaSubTorrentDownloading, "Show.S02.Complete", "[2]", 1, 0, true, []int{2}},
		{"不连续选集", models.MediaSubTorrentDownloading, "Show.S02E01-E03", "[1,3]", 1, 0, true, []int{1, 3}},
		{"季名的单集", models.MediaSubTorrentDownloading, "Show.S02", "", 1, 2, false, []int{2}},
		{"确实整季", models.MediaSubTorrentDownloading, "Show.S02 全3集", "", 1, 0, true, []int{1, 2, 3}},
		{"仅有季名", models.MediaSubTorrentDownloading, "Show.S02", "", 1, 0, true, nil},
		{"已经结束", models.MediaSubTorrentDone, "Show.S02E02", "[2]", 1, 2, false, nil},
		{"失败", models.MediaSubTorrentFailed, "Show.S02E02", "[2]", 1, 2, false, nil},
		{"洗版换掉", models.MediaSubTorrentReplaced, "Show.S02E02", "[2]", 1, 2, false, nil},
		{"另一下载器的同哈希", models.MediaSubTorrentDone, "Show.S02E02", "[2]", 2, 2, false, []int{2}},
		{"手动单集", "", "Show.S02E01", "", 1, 0, false, []int{1}},
		{"手动只有季名", "", "Show.S02.1080p-HHWEB", "", 1, 0, false, nil},
		{"手动未知范围", "", "Show.1080p-HHWEB", "", 1, 0, false, nil},
		{"手动完整季包", "", "Show.S02.Complete", "", 1, 0, false, []int{1, 2, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			if tc.status != "" {
				sub := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
				require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
					SubscriptionID: sub.ID, SiteName: "hdsky", TorrentID: "1", InfoHash: "HASH", DownloaderID: 1,
					Title: tc.title, Episode: tc.episode, Complete: tc.whole, CoveredEpisodes: tc.selected, Status: tc.status,
				}).Error)
			}
			pushed, hash := true, "hash"
			require.NoError(t, e.db.Create(&models.TorrentInfo{
				SiteName: "hdsky", TorrentID: "1", TorrentHash: &hash, DownloaderID: &tc.dl, Title: tc.title,
				IsPushed: &pushed, MediaType: models.MediaKindTV, TMDBID: 100088, MediaSeason: 2,
			}).Error)
			lists := e.dl.listCount()
			res := e.searchMedia(MediaSearchInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
			require.Len(t, res.Episodes, 3)
			var got []int
			for _, ep := range res.Episodes {
				if ep.State == models.MediaEpisodeDownloading {
					got = append(got, ep.Episode)
				}
			}
			assert.Equal(t, tc.want, got)
			assert.Equal(t, lists, e.dl.listCount(), "按条目搜索不向下载器查进度")
		})
	}
}

func TestEpisodeStatesNewManualPushAfterSubscription(t *testing.T) {
	for _, status := range []string{models.MediaSubTorrentFailed, models.MediaSubTorrentDone, models.MediaSubTorrentReplaced} {
		t.Run(status, func(t *testing.T) {
			e := newEnv(t)
			sub := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
			now := e.Now()
			require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
				SubscriptionID: sub.ID, SiteName: "hdsky", TorrentID: "1", InfoHash: "ABC", DownloaderID: 1,
				Title: "Show.S02E02", Episode: 2, Status: status, CreatedAt: now.Add(-time.Hour), UpdatedAt: now,
			}).Error)
			pushed, hash := true, "abc"
			row := models.TorrentInfo{
				SiteName: "hdsky", TorrentID: "1", TorrentHash: &hash, DownloaderID: ptrUint(1),
				Title: "Show.S02E02", IsPushed: &pushed, DownloadSource: "manual_push", PushTime: &now, DownloaderTaskID: hash,
				MediaType: sub.MediaType, TMDBID: sub.TMDBID, MediaSeason: sub.Season,
			}
			require.NoError(t, e.db.Create(&row).Error)
			check := func(state string) {
				t.Helper()
				res := e.searchMedia(MediaSearchInput{MediaType: sub.MediaType, TMDBID: sub.TMDBID, Season: sub.Season})
				assert.Equal(t, state, res.Episodes[1].State)
			}
			check(models.MediaEpisodeMissing)
			require.NoError(t, e.db.Model(&row).Update("push_time", now.Add(time.Minute)).Error)
			check(models.MediaEpisodeDownloading)
			require.NoError(t, e.db.Model(&row).Updates(map[string]any{"downloader_task_id": "", "is_expired": true}).Error)
			check(models.MediaEpisodeMissing)
		})
	}
}

func TestUnverifiedSeasonDoesNotClaimEpisodesOrCauseRepush(t *testing.T) {
	e := newEnv(t)
	e.setNow(time.Date(2025, 4, 20, 22, 0, 0, 0, time.Local))
	e.enable(nil)
	sub := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	title := "The.Last.of.Us.S02.1080p-HHWEB"
	linked := models.MediaSubscriptionTorrent{
		SubscriptionID: sub.ID, SiteName: "hdsky", TorrentID: "1", InfoHash: "pack", DownloaderID: 1,
		Title: title, Complete: true, Status: models.MediaSubTorrentDownloading,
	}
	require.NoError(t, e.db.Create(&linked).Error)
	pushed, hash := true, "pack"
	require.NoError(t, e.db.Create(&models.TorrentInfo{
		SiteName: "hdsky", TorrentID: "1", TorrentHash: &hash, DownloaderID: ptrUint(1), Title: title,
		IsPushed: &pushed, MediaType: sub.MediaType, TMDBID: sub.TMDBID, MediaSeason: sub.Season,
	}).Error)
	e.dl.setTorrents(downloader.Torrent{InfoHash: hash, Progress: .9, State: downloader.TorrentDownloading})
	e.search.set(e.item("mteam", "2", "The.Last.of.Us.S02E02.1080p-HHWEB", "", 2, 4))
	_, searchErr := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, searchErr)
	assert.Empty(t, e.gotPushes(), "后台仍等原有季包，不能因集数不明就重复推送")
	check := func(state string, pct float64) {
		t.Helper()
		lg := e.ledger(sub)
		assert.Equal(t, state, progressOf(lg, true).Episodes[1].State)
		p, err := e.svc.progress(e.ctx, sub, true)
		require.NoError(t, err)
		assert.Equal(t, state, p.States[1])
		assert.Equal(t, models.MediaEpisodeUpcoming, p.States[2])
		cal, err := e.svc.HomeCalendar(e.ctx)
		require.NoError(t, err)
		require.Len(t, cal.Today, 1)
		assert.Equal(t, state, cal.Today[0].State)
		assert.Equal(t, pct, cal.Today[0].Percent)
	}
	check(models.MediaEpisodeMissing, 0)
	refs, err := e.svc.itemRefs(e.ctx, sub.MediaType, sub.TMDBID, []models.MediaSubscription{*sub}, nil)
	require.NoError(t, err)
	require.Len(t, refs, 1)
	assert.False(t, refs[0].whole)
	assert.Empty(t, refs[0].eps)
	more, why := season2(2).coversMore(refs[0])
	assert.True(t, more, "范围不明的种子在只删一集时仍受保护")
	assert.Contains(t, why, "不知道")
	// 不明季包不能抢走有明确集号的进度。
	require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
		SubscriptionID: sub.ID, SiteName: "mteam", TorrentID: "2", InfoHash: "single", DownloaderID: 1,
		Episode: 2, Title: "The.Last.of.Us.S02E02", Status: models.MediaSubTorrentDownloading,
	}).Error)
	e.advance(time.Minute)
	e.dl.setTorrents(downloader.Torrent{InfoHash: hash, Progress: .9}, downloader.Torrent{InfoHash: "single", Progress: .25})
	check(models.MediaEpisodeDownloading, 25)
}

func TestUnconfirmedPackSkippedEpisodes(t *testing.T) {
	e := newEnv(t)
	e.tmdb.set("/3/tv/100088/season/2", `{"season_number":2,"episodes":[
		{"episode_number":1,"air_date":"2025-04-13"},{"episode_number":2,"air_date":"2025-04-20"},{"episode_number":3}]}`)
	start := 2
	sub := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, StartEpisode: &start})
	require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
		SubscriptionID: sub.ID, SiteName: "hdsky", TorrentID: "1", InfoHash: "pack", DownloaderID: 1,
		Title: "Show.S02", Complete: true, Status: models.MediaSubTorrentDownloading,
	}).Error)
	e.ledger(sub)
	require.NoError(t, e.db.Model(&models.MediaSubscriptionEpisode{}).Where("subscription_id = ? AND episode = 2", sub.ID).
		Update("manual_skip", true).Error)
	lg := e.ledger(sub)
	read, err := e.svc.progress(e.ctx, sub, true)
	require.NoError(t, err)
	for _, p := range []*Progress{progressOf(lg, true), read} {
		assert.Equal(t, []string{EpisodeSkipped, EpisodeSkipped, EpisodeUpcoming}, p.States)
		assert.Equal(t, 1, p.Required)
		assert.Equal(t, 2, p.Skipped)
		assert.Empty(t, p.Missing)
		assert.Zero(t, p.Aired)
	}
}

func TestSeasonItemPartialSeasonAndOldPush(t *testing.T) {
	e := newEnv(t)
	total := 40
	sub := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, TotalEpisodes: &total})
	require.NoError(t, e.db.Create(&models.MediaTransferHistory{
		SourcePath: "/dl/s02.mkv", MediaType: sub.MediaType, TMDBID: sub.TMDBID, Season: sub.Season,
		Episode: 1, EpisodeEnd: 23, Status: models.MediaTransferDone,
	}).Error)
	require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
		SubscriptionID: sub.ID, SiteName: "mteam", TorrentID: "24", DownloaderID: 1, InfoHash: "old", Title: "Show.S02",
		Complete: true, CoveredEpisodes: "[24]", Status: models.MediaSubTorrentDownloading,
	}).Error)
	// 旧版推送记录没记哈希：按同站编号匹配，不能按标题再算成整季。
	pushed := true
	row := models.TorrentInfo{
		SiteName: "mteam", TorrentID: "24", IsPushed: &pushed, DownloaderID: ptrUint(1), Title: "Show.S02.Complete",
		MediaType: sub.MediaType, TMDBID: sub.TMDBID, MediaSeason: sub.Season,
	}
	require.NoError(t, e.db.Create(&row).Error)
	e.dl.setTorrents(downloader.Torrent{InfoHash: "old", Progress: 1, ETA: 8640000, State: downloader.TorrentSeeding})
	d, err := e.svc.SeasonItem(e.ctx, sub.TMDBID, sub.Season)
	require.NoError(t, err)
	require.Len(t, d.Episodes, total)
	for _, ep := range d.Episodes {
		switch {
		case ep.Episode <= 23:
			assert.Equal(t, models.MediaEpisodeLibrary, ep.State)
		case ep.Episode == 24:
			assert.Equal(t, models.MediaEpisodeDownloading, ep.State)
			assert.Equal(t, 100.0, ep.Percent)
		default:
			assert.Equal(t, models.MediaEpisodeUpcoming, ep.State)
			assert.Zero(t, ep.Percent)
		}
		assert.Zero(t, ep.ETASeconds)
	}
	// 同站编号换成另一个种子时，不能把新的手动单集当作之前的推送。
	require.NoError(t, e.db.Model(&row).Updates(map[string]any{"torrent_hash": "new", "title": "Show.S02E25"}).Error)
	d, err = e.svc.SeasonItem(e.ctx, sub.TMDBID, sub.Season)
	require.NoError(t, err)
	assert.Equal(t, models.MediaEpisodeDownloading, episodeOf(t, d, 25).State)
}

func TestSeasonItemDownloadETA(t *testing.T) {
	e := newEnv(t)
	sub := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	now := e.Now()
	linked := models.MediaSubscriptionTorrent{
		SubscriptionID: sub.ID, SiteName: "hdsky", TorrentID: "1", InfoHash: "one", DownloaderID: 1,
		Title: "Show.S02", Complete: true, CoveredEpisodes: "[1]", Status: models.MediaSubTorrentDownloading, DownloadedAt: &now,
	}
	require.NoError(t, e.db.Create(&linked).Error)
	pushTLOU(t, e, "one", 2, now)
	pushTLOU(t, e, "two", 2, now)
	e.dl.setTorrents(
		downloader.Torrent{InfoHash: "one", Progress: 1, ETA: 600, State: downloader.TorrentSeeding},
		downloader.Torrent{InfoHash: "two", Progress: 0.25, ETA: 8640000, State: downloader.TorrentDownloading},
	)
	lists := e.dl.listCount()
	d, err := e.svc.SeasonItem(e.ctx, 100088, 2)
	require.NoError(t, err)
	assert.Equal(t, lists+1, e.dl.listCount())
	one, two := episodeOf(t, d, 1), episodeOf(t, d, 2)
	assert.Equal(t, models.MediaEpisodeDownloading, one.State, "已下完、未入库仍占选中的集")
	assert.Equal(t, 100.0, one.Percent)
	assert.Zero(t, one.ETASeconds)
	assert.Equal(t, 25.0, two.Percent, "另一个种子的进度不被占用")
	assert.Zero(t, two.ETASeconds)
	assert.Equal(t, models.MediaEpisodeUpcoming, episodeOf(t, d, 3).State)
	var card TodayItem
	h := homeLookup{s: e.svc, ctx: e.ctx}
	h.progress(&card, models.MediaSubscriptionEpisode{Ref: fmt.Sprint(linked.ID)})
	assert.Equal(t, 100.0, card.Percent)
	assert.Zero(t, card.ETASeconds)
	v := ItemTorrent{}
	liveView(&v, downloader.Torrent{State: downloader.TorrentDownloading, Progress: .5, ETA: 8640000})
	assert.Zero(t, v.ETASeconds)
}
