package subscribe

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 优先考虑 2160p，失败后同一轮还有 1080p 备选。
func diskCandidates(e *env, primary, backup string, rejection ptinternal.PushStatus) (v2.TorrentItem, v2.TorrentItem) {
	first := e.item("mteam", "981", "Natural.High.S04"+primary+".2023.2160p.WEB-DL.H.265-HHWEB", "", 2, 90)
	second := e.item("mteam", "982", "Natural.High.S04"+backup+".2023.1080p.WEB-DL.H.264-PTerWEB", "", 1, 70)
	e.onPush = func(req ptinternal.PushTorrentRequest) {
		e.pushRes = nil
		if req.TorrentID == first.ID {
			e.pushRes = &ptinternal.PushTorrentResult{Status: rejection, Message: "首选没推上"}
		}
	}
	return first, second
}

func TestDiskFallbackKeepsNormalSchedule(t *testing.T) {
	for _, status := range []ptinternal.PushStatus{ptinternal.PushStatusRejectedDisk, ptinternal.PushStatusRejectedTooLarge, ptinternal.PushStatusRejectedCapacity} {
		t.Run(string(status), func(t *testing.T) {
			e := newEnv(t)
			e.setNow(time.Date(2026, 10, 1, 23, 0, 0, 0, time.Local))
			sub := e.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
			e.enable(nil)
			e.search.set(diskCandidates(e, "E01", "E01", status))
			e.svc.Tick(e.ctx)
			require.Equal(t, []string{"981", "982"}, pushedIDs(e))
			rows := e.linked(sub.ID)
			require.Len(t, rows, 1)
			require.Equal(t, "982", rows[0].TorrentID)
			run := e.runs(sub.ID)[0]
			assert.Contains(t, stepsOf(run), "首选没推上", "真实的失败仍留在记录里")
			assert.NotContains(t, stepsOf(run), "再搜一次")
			// E02 明天 20:00 播出，正常排在明天 22:00。
			sameTime(t, e.Now().Add(23*time.Hour), *e.subRow(sub.ID).NextSearchAt)
			e.dl.setTorrents(downloader.Torrent{ID: rows[0].InfoHash, InfoHash: rows[0].InfoHash, Name: rows[0].Title, State: downloader.TorrentDownloading})
			before := len(searchedKeywords(e))
			e.advance(retrySoonBase)
			e.svc.Tick(e.ctx)
			assert.Len(t, searchedKeywords(e), before)
		})
	}
}

func TestDiskRetryTracksUncoveredEpisodes(t *testing.T) {
	for _, tc := range []struct {
		name, primary, backup string
		wantRetry             bool
	}{
		{"E01 补齐，E02 没有候选", "E01", "E01", false},
		{"E01 仍缺，只补了 E02", "E01", "E02", true},
		{"两集都被拦，只补上一集", "E01-E02", "E01", true},
		{"两集都被拦，备选一起补上", "E01-E02", "E01-E02", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			sub := e.follow(func(in *SubscriptionInput) {
				in.LockVersion = off()
				in.Schedule = &Schedule{Kind: models.MediaScheduleInterval, IntervalMinutes: 180}
			})
			e.enable(nil)
			e.search.set(diskCandidates(e, tc.primary, tc.backup, ptinternal.PushStatusRejectedDisk))
			_, err := e.svc.SearchNow(e.ctx, sub.ID)
			require.NoError(t, err)
			require.Equal(t, []string{"981", "982"}, pushedIDs(e))
			steps := runSteps(e, sub.ID)
			if tc.wantRetry {
				assert.Contains(t, steps, "磁盘空间不够，有的集没推上")
				sameTime(t, e.Now().Add(retrySoonBase), *e.subRow(sub.ID).NextSearchAt)
			} else {
				assert.NotContains(t, steps, "再搜一次")
				sameTime(t, e.Now().Add(3*time.Hour-scheduleJitter/2), *e.subRow(sub.ID).NextSearchAt)
			}
		})
	}
}

func TestDiskRetryUsesSelectedFiles(t *testing.T) {
	e, sub, _ := packEnv(t, []int{3, 4})
	first, backup := diskCandidates(e, "E01-E02", "E01-E02", ptinternal.PushStatusRejectedTooLarge)
	// 备选标题写 E01–E02，但实际只有 E01 和已入库的 E03。只选 E01，仍要补 E02。
	e.site.files[backup.ID] = packBytes(backup.Title, nhFile(1), nhFile(3))
	e.dl.setFiles(e.hashOf(backup.ID), downloader.TorrentFile{Index: 0, Name: nhFile(1), Priority: 1}, downloader.TorrentFile{Index: 1, Name: nhFile(3), Priority: 1})
	e.search.set(first, backup)
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	rows := e.linked(sub.ID)
	require.Len(t, rows, 1)
	require.Equal(t, "[1]", rows[0].CoveredEpisodes)
	sameTime(t, e.Now().Add(retrySoonBase), *e.subRow(sub.ID).NextSearchAt)
}

func TestDiskRetryChecksRangeEvenWithoutFileSelection(t *testing.T) {
	e, sub, _ := packEnv(t, []int{3, 4})
	first, backup := diskCandidates(e, "E01-E02", "E01-E02", ptinternal.PushStatusRejectedDisk)
	// 标题说有两集，实际只有 E01 和字幕。没有文件需要改成不下载，E02 仍要补。
	e.site.files[backup.ID] = packBytes(backup.Title, nhFile(1), "subtitle.srt")
	e.search.set(first, backup)
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	rows := e.linked(sub.ID)
	require.Len(t, rows, 1)
	assert.Equal(t, "[1]", rows[0].CoveredEpisodes)
	assert.Empty(t, skippedOf(rows[0]), "包里没有的集不能当作设成了不下载的集")
	assert.Equal(t, []int{2}, e.ledger(sub).missing)
	sameTime(t, e.Now().Add(retrySoonBase), *e.subRow(sub.ID).NextSearchAt)
}

func TestDiskRetryRejectedRangeUsesFiles(t *testing.T) {
	e, sub, _ := packEnv(t, []int{3, 4})
	first, backup := diskCandidates(e, "E01-E02", "E01", ptinternal.PushStatusRejectedDisk)
	// 首选实际只能补 E01，E02 本来就没有资源。备选补上 E01 后不把 E02 误记成磁盘受阻。
	e.site.files[first.ID] = packBytes(first.Title, nhFile(1), nhFile(3))
	e.search.set(first, backup)
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	require.Equal(t, []string{first.ID, backup.ID}, pushedIDs(e))
	assert.Equal(t, []int{2}, e.ledger(sub).missing)
	assert.NotContains(t, runSteps(e, sub.ID), "再搜一次")
}

// E02 已入库，旧种子曾跳过 E01。补下 E01 会复用同一行，搜索结束时台账和排期都应看到它。
func TestDiskFallbackRepushUpdatesLedger(t *testing.T) {
	for _, trigger := range []string{"主动搜索", "推送时重排", "RSS"} {
		t.Run(trigger, func(t *testing.T) {
			e := newEnv(t)
			e.setNow(time.Date(2026, 10, 2, 23, 0, 0, 0, time.Local))
			sub := e.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
			e.enable(nil)
			first, backup := diskCandidates(e, "E01", "E01-E02", ptinternal.PushStatusRejectedDisk)
			e.site.files[backup.ID] = packBytes(backup.Title, nhFile(1), nhFile(2))
			hash := e.hashOf(backup.ID)
			e.organizedAt(hash, 2, e.Now().Add(-time.Hour))
			previous := models.MediaSubscriptionTorrent{
				SubscriptionID: sub.ID, SiteName: backup.SourceSite, TorrentID: backup.ID, InfoHash: hash, Title: backup.Title,
				DownloaderID: 1, Status: models.MediaSubTorrentDone, Episode: 1, EpisodeEnd: 2, CoveredEpisodes: "[2]", SkippedEpisodes: "[1]",
			}
			require.NoError(t, e.db.Create(&previous).Error)
			e.dl.setFiles(hash, downloader.TorrentFile{Index: 0, Name: nhFile(1), Priority: 0}, downloader.TorrentFile{Index: 1, Name: nhFile(2), Priority: 1})
			changed := e.Now().Add(8 * time.Hour)
			push := e.onPush
			e.onPush = func(req ptinternal.PushTorrentRequest) {
				push(req)
				if req.TorrentID == backup.ID {
					e.pushRes = &ptinternal.PushTorrentResult{Success: true, Skipped: true}
					if trigger == "推送时重排" {
						require.NoError(t, e.db.Model(sub).UpdateColumn("next_search_at", changed).Error)
					}
				}
			}
			if trigger == "RSS" {
				require.NoError(t, e.db.Model(sub).UpdateColumn("next_search_at", changed).Error)
				e.svc.considerOffer(e.ctx, Candidate{Site: backup.SourceSite, Item: backup, From: fromRSS, SeenAt: e.Now()})
				require.Equal(t, []string{backup.ID}, pushedIDs(e))
			} else {
				e.search.set(first, backup)
				_, err := e.svc.SearchNow(e.ctx, sub.ID)
				require.NoError(t, err)
				require.Equal(t, []string{first.ID, backup.ID}, pushedIDs(e))
			}
			row := e.linkOf(sub.ID, backup.ID)
			require.Equal(t, previous.ID, row.ID)
			require.Equal(t, "[1]", row.CoveredEpisodes)
			assert.Equal(t, models.MediaEpisodeDownloading, e.state(sub, 1), "直接读持久化台账，不触发重建")
			assert.NotContains(t, runSteps(e, sub.ID), "再搜一次")
			if trigger == "主动搜索" {
				// E03 还要几天才播，E01 已补上，无需按缺集间隔再搜。
				expectSchedule(t, e, sub.ID, e.Now().Add(followCheckInterval))
			} else {
				expectSchedule(t, e, sub.ID, changed)
			}
		})
	}
}

func TestDiskFallbackRangeTracksRealReleases(t *testing.T) {
	for _, tc := range []struct {
		name         string
		files        []string
		another      bool
		wantEpisodes string
		wantSamples  []string
	}{
		{"范围齐全", []string{nhFile(1), nhFile(2)}, false, "第 1–2 集", []string{"982", "982"}},
		{"缺 E02", []string{nhFile(1), "subtitle.srt"}, false, "第 1 集", []string{"982"}},
		{"缺 E02 且后面还有单集", []string{nhFile(1), "subtitle.srt"}, true, "第 1 集", []string{"982", "983"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.setNow(time.Date(2026, 10, 2, 23, 0, 0, 0, time.Local))
			sub := e.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
			e.enable(func(s *Settings) { s.NotifyChannels = []uint{3} })
			first, backup := diskCandidates(e, "E01-E02", "E01-E02", ptinternal.PushStatusRejectedDisk)
			e.site.files[backup.ID] = packBytes(backup.Title, tc.files...)
			items := []v2.TorrentItem{first, backup}
			if tc.another {
				items = append(items, e.item("mteam", "983", "Natural.High.S04E02.2023.1080p.WEB-DL.H.264-PTerWEB", "", 1, 10))
			}
			e.search.set(items...)
			_, err := e.svc.SearchNow(e.ctx, sub.ID)
			require.NoError(t, err)
			found := e.noticesOf(NoticeFollowFound)
			require.NotEmpty(t, found)
			assert.Equal(t, tc.wantEpisodes, found[0].Event.Fields["episodes"])
			var samples []string
			require.NoError(t, e.db.Model(&models.MediaReleaseSample{}).Where("subscription_id = ?", sub.ID).Order("episode").Pluck("torrent_id", &samples).Error)
			assert.Equal(t, tc.wantSamples, samples, "按实际推送的集和来源学习发布时间")
			if len(tc.wantSamples) == 2 {
				assert.Equal(t, models.MediaEpisodeDownloading, e.state(sub, 2))
				assert.NotContains(t, runSteps(e, sub.ID), "再搜一次")
			} else {
				assert.Equal(t, models.MediaEpisodeMissing, e.state(sub, 2))
				expectSchedule(t, e, sub.ID, e.Now().Add(retrySoonBase))
			}
		})
	}
}

func TestDiskRetryReseedFallback(t *testing.T) {
	for _, status := range []ptinternal.PushStatus{ptinternal.PushStatusReseedWaiting, ptinternal.PushStatusReseedQueued} {
		t.Run(string(status), func(t *testing.T) {
			e := newEnv(t)
			sub := e.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
			e.enable(nil)
			first, backup := diskCandidates(e, "E01", "E01", ptinternal.PushStatusRejectedDisk)
			e.search.set(first, backup)
			push := e.onPush
			e.onPush = func(req ptinternal.PushTorrentRequest) {
				push(req)
				if req.TorrentID == backup.ID {
					e.pushRes = &ptinternal.PushTorrentResult{Status: status, Reseed: &ptinternal.PushReseedResult{DownloaderID: 1}}
				}
			}
			_, err := e.svc.SearchNow(e.ctx, sub.ID)
			require.NoError(t, err)
			require.Equal(t, []string{first.ID, backup.ID}, pushedIDs(e))
			if status == ptinternal.PushStatusReseedWaiting {
				assert.Empty(t, e.linked(sub.ID))
				sameTime(t, e.Now().Add(retrySoonBase), *e.subRow(sub.ID).NextSearchAt)
			} else {
				require.Len(t, e.linked(sub.ID), 1)
				assert.NotContains(t, runSteps(e, sub.ID), "再搜一次")
			}
		})
	}
}

func TestMovieDiskRejectionRetriesSooner(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	sub := e.sub(SubscriptionInput{MediaType: models.MediaKindMovie, TMDBID: 693134})
	e.search.set(e.item("hdsky", "985", "Dune.Part.Two.2024.2160p.WEB-DL.H265-X", "", 20, 10))
	e.pushRes = &ptinternal.PushTorrentResult{Status: ptinternal.PushStatusRejectedDisk}
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	sameTime(t, e.Now().Add(retrySoonBase), *e.subRow(sub.ID).NextSearchAt)
}

func TestDiskFallbackPreservesOtherRetryCauses(t *testing.T) {
	e := newEnv(t)
	sub := e.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
	e.enable(nil)
	first, backup := diskCandidates(e, "E01", "E01", ptinternal.PushStatusRejectedDisk)
	bad := e.item("hdsky", "983", "Natural.High.S04E02.2023.1080p.WEB-DL.H.264-HHWEB", "", 1, 20)
	delete(e.site.files, bad.ID)
	e.search.set(first, backup, bad)
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	require.Equal(t, []string{first.ID, backup.ID}, pushedIDs(e))
	assert.Contains(t, runSteps(e, sub.ID), "1 个种子文件没下载下来，")
	sameTime(t, e.Now().Add(retrySoonBase), *e.subRow(sub.ID).NextSearchAt)
}

func TestOfferDiskRejectionPullsSearch(t *testing.T) {
	e := newEnv(t)
	sub := e.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
	e.enable(nil)
	require.NoError(t, e.db.Model(sub).Update("next_search_at", e.Now().Add(6*time.Hour)).Error)
	first, _ := diskCandidates(e, "E01", "E01", ptinternal.PushStatusRejectedDisk)
	e.svc.considerOffer(e.ctx, Candidate{Site: first.SourceSite, Item: first, From: fromRSS, SeenAt: e.Now()})
	assert.Contains(t, runSteps(e, sub.ID), "主动搜一次")
	sameTime(t, e.Now().Add(retrySoonBase), *e.subRow(sub.ID).NextSearchAt)
}
