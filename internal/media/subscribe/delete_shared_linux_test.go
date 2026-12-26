//go:build linux

package subscribe

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 辅种只删任务时，最后一步清理其他硬链接也要尊重已经作出的保留决定。
func TestDeleteItemPurgeRespectsRetainedLink(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	sel := season2()
	start, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
	require.NoError(t, err)
	scan := e.waitItemScan(start.ID)
	require.Len(t, scan.LinkedTorrents, 1)
	require.Equal(t, "x9", scan.LinkedTorrents[0].Hash)
	ts := purgeTorrents("h1", "h2", "x9")
	ts[2].DeleteData = false
	res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{
		DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID, f.e02.ID}, Torrents: ts,
		Purge: true, LinkScanID: start.ID, Subscription: DeleteSubKeep,
	})
	require.NoError(t, err)
	assert.Zero(t, res.Failed)
	assert.Contains(t, e.dl.removed, "id-x9:false")
	assert.True(t, linkStep(t, res, f.copies).Skipped)
	assert.FileExists(t, f.copies)
	assert.NoFileExists(t, f.backup)
}
