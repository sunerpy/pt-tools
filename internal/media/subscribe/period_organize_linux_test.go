//go:build linux

package subscribe

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 搜索匹配、自动整理、记录和下一次搜索要认同一集。真实整理服务与硬链接，其余外部依赖均为测试替身。
func TestFollowPeriodPartsThroughLibrary(t *testing.T) {
	r := newRealOrganize(t, true, organize.SettingsInput{})
	r.org.SetMediaFor(r.svc.MediaFor)
	sub := r.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
	_, err := r.svc.SaveEpisodeRule(r.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRulePeriodPart})
	require.NoError(t, err)
	r.search.set(
		r.item("hdsky", "1101", "Natural.High.S04E01.Part1.2160p.WEB-DL-GRP", "", 2, 8),
		r.item("hdsky", "1102", "Natural.High.S04E01.Part2.2160p.WEB-DL-GRP", "", 2, 8),
		r.item("hdsky", "1103", "Natural.High.S04E02.Part1.2160p.WEB-DL-GRP", "", 2, 8),
		r.item("hdsky", "1104", "Natural.High.S04E02.Part2.2160p.WEB-DL-GRP", "", 2, 8),
	)
	msg, err := r.svc.SearchNow(r.ctx, sub.ID)
	require.NoError(t, err)
	linked := r.linked(sub.ID)
	require.Len(t, linked, 4, msg)
	var live []downloader.Torrent
	for _, tor := range linked {
		assert.Equal(t, fmt.Sprintf("110%d", tor.Episode), tor.TorrentID)
		r.downloaded(tor, downloader.TorrentSeeding, func(dt *downloader.Torrent) { live = append(live, *dt) })
	}
	r.dl.setTorrents(live...)
	r.advance(11 * time.Minute)
	r.svc.refresh(r.ctx)
	r.svc.refresh(r.ctx)
	files := r.libraryFiles()
	require.Len(t, files, 4)
	for _, tor := range r.linked(sub.ID) {
		assert.Equal(t, models.MediaSubTorrentDone, tor.Status)
		var h models.MediaTransferHistory
		require.NoError(t, r.db.Where("info_hash = ?", tor.InfoHash).First(&h).Error)
		assert.Equal(t, tor.Episode, h.Episode, tor.Title)
		assert.Equal(t, models.MediaTransferDone, h.Status)
		assert.Contains(t, h.TargetPath, fmt.Sprintf("S04E%02d", tor.Episode))
		assert.Equal(t, models.MediaEpisodeLibrary, epState(r.env, sub.ID, tor.Episode))
	}
	require.Empty(t, r.ledger(sub).missing)
}
