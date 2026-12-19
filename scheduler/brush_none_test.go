package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// #941：普通种带着结束时间（Rousi 等驱动对映射成无优惠的促销也给结束时间）时，「优惠剩余不少于」不拒收它，
// 加入时不记免费到期，结束时间过了、还没下完也不按「免费即将到期，尚未下完」删掉。
func TestBrushMonitor_NoneWithEndTimeHasNoFreeEnd(t *testing.T) {
	r := newBrushRig(t)
	task := r.task(t, func(bt *models.BrushTask) { bt.Discounts = "FREE,2XFREE,NONE"; bt.MinFreeRemainMin = 60 })
	r.addItem(t, "n1", func(i *v2.TorrentItem) {
		i.DiscountLevel = v2.DiscountNone
		i.DiscountEndTime = r.clock.Now().Add(30 * time.Minute)
	})

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	require.Equal(t, 1, res.Added, res.Summary())
	var bt models.BrushTorrent
	require.NoError(t, r.db.DB.Where("task_id = ?", task.ID).First(&bt).Error)
	assert.Nil(t, bt.FreeEndAt, "普通种没有免费到期")

	r.clock.Advance(time.Hour)
	r.site.items = nil
	require.Len(t, r.dl.torrents, 1)
	r.dl.torrents[0].Progress = 0.4
	r.dl.torrents[0].State = downloader.TorrentDownloading
	res, err = r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Zero(t, res.Removed, "结束时间过了也不按免费到期删")
}
