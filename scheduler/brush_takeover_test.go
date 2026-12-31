package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

// 追剧从刷流接过来的种子（见 internal/push_takeover.go），刷流之后不再删它，即使按刷流的规则已经该删（分享率达标）：
//   - 接管做完：刷流记录交还（gone），种子移进追剧的目录、改成追剧的分类、去掉刷流的标签。刷流一轮又一轮都不删、不暂停，
//     记录与交还的原因不变；
//   - 接管时种子已经挪走、刷流的标签已经去掉，刷流记录没交还成（库写失败）：刷流下一轮看到没有任务标签，交还给用户，不删。
//
// 对照：没接管的同一个种子这一轮就删（连数据）。
func TestBrushMonitor_LeavesTakenOverTorrent(t *testing.T) {
	const reason = "交给追剧「风生水起」：移到 /medias/initial/Tv"
	for _, c := range []struct {
		name     string
		ended    bool // 接管时刷流记录交还成了
		moved    bool // 接管时种子挪走、改了分类与标签
		removed  bool
		state    string
		reason   string
		removedN int
		goneN    int
	}{
		{name: "对照：没接管", state: models.BrushTorrentRemoved, removed: true, removedN: 1},
		{name: "接管做完", ended: true, moved: true, state: models.BrushTorrentGone, reason: reason},
		{name: "刷流记录没交还成", moved: true, state: models.BrushTorrentGone, reason: "种子不再带任务标签，交还给用户", goneN: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, task, bt := brushKeepRig(t, ",自己的")
			repo := models.NewBrushRepository(r.db.DB)
			if c.moved {
				r.dl.torrents[0].Tags = "hdsky,自己的,追剧"
				r.dl.torrents[0].Category = "追剧"
				r.dl.torrents[0].SavePath = "/medias/initial/Tv"
			}
			if c.ended {
				n, err := repo.EndActiveByHash(1, bt.InfoHash, reason, r.clock.Now())
				require.NoError(t, err)
				require.Equal(t, 1, n)
			}

			res, err := r.mon.RunTask(context.Background(), task.ID)
			require.NoError(t, err)
			assert.Equal(t, c.removedN, res.Removed)
			assert.Equal(t, c.goneN, res.Gone)
			if c.removed {
				assert.Equal(t, []string{"h1"}, r.dl.removedSingle)
				assert.Equal(t, []bool{true}, r.dl.removeDataFlags)
			} else {
				assert.Empty(t, r.dl.removedSingle, "接过来的种子刷流不删")
			}
			assert.Empty(t, r.dl.pausedIDs)
			row := brushRow(t, r, bt.ID)
			assert.Equal(t, c.state, row.State)
			if c.reason != "" {
				assert.Equal(t, c.reason, row.RemoveReason)
			}
			if c.removed {
				return
			}

			// 再跑一轮：记录已是终态，刷流不再碰它
			r.clock.Advance(10 * time.Minute)
			res, err = r.mon.RunTask(context.Background(), task.ID)
			require.NoError(t, err)
			assert.Zero(t, res.Removed)
			assert.Zero(t, res.Gone)
			assert.Zero(t, res.Sampled)
			assert.Empty(t, r.dl.removedSingle)
			assert.Equal(t, c.reason, brushRow(t, r, bt.ID).RemoveReason, "交还的原因不变")
		})
	}
}
