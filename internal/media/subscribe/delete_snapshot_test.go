package subscribe

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/models"
)

func TestDeleteItemStaleSubscriptionStopsBeforeRemovingData(t *testing.T) {
	for _, action := range []string{DeleteSubPause, DeleteSubDelete, DeleteSubKeep} {
		t.Run(action, func(t *testing.T) {
			e := newEnv(t)
			f := e.delFixture()
			prev, err := e.svc.PreviewDelete(e.ctx, season2())
			require.NoError(t, err)
			require.Len(t, prev.Subscriptions, 1)
			require.NoError(t, e.svc.DeleteSubscription(e.ctx, f.sub.ID))
			current := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
			require.NotEqual(t, prev.Subscriptions[0].ID, current.ID)

			var req DeleteRequest
			body := fmt.Sprintf(`{"media_type":"tv","tmdb_id":100088,"season":2,"history_ids":[%d],
				"torrents":[{"downloader_id":1,"hash":"h1","delete_data":true}],
				"subscription":%q,"expected_subscription_ids":[%d]}`, f.e01.ID, action, prev.Subscriptions[0].ID)
			require.NoError(t, json.Unmarshal([]byte(body), &req))
			res, err := e.svc.DeleteItem(e.ctx, req)
			assert.ErrorContains(t, err, "重新预览")
			assert.Nil(t, res)
			assert.Empty(t, e.dl.removed)
			assert.FileExists(t, f.e01.TargetPath)
			assert.Equal(t, models.MediaSubActive, e.subRow(current.ID).Status)
		})
	}
}

type changeSubDuringPurge struct {
	LibraryDeleter
	replace func()
}

func (d changeSubDuringPurge) CheckLinkScan(context.Context, string, organize.LinkScope) (organize.LinkScanView, error) {
	return organize.LinkScanView{}, nil
}

func (d changeSubDuringPurge) PurgeCheck(context.Context, string) (*organize.PurgeCheck, error) {
	d.replace()
	return &organize.PurgeCheck{}, nil
}

func TestDeleteItemStaleSubscriptionDuringPurge(t *testing.T) {
	e := newEnv(t)
	f := e.delFixture()
	var current *models.MediaSubscription
	e.svc.cfg.Deleter = changeSubDuringPurge{
		LibraryDeleter: e.svc.cfg.Deleter,
		replace: func() {
			require.NoError(t, e.svc.DeleteSubscription(e.ctx, f.sub.ID))
			current = e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
		},
	}
	res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{
		DeleteSelector: season2(), HistoryIDs: []uint{f.e01.ID, f.e02.ID},
		ExpectedSubscriptionIDs: []uint{f.sub.ID}, Subscription: DeleteSubDelete, Purge: true, LinkScanID: "scan",
	})
	require.NotNil(t, current)
	assert.ErrorIs(t, err, ErrSubscriptionChanged)
	assert.Nil(t, res)
	assert.FileExists(t, f.e01.TargetPath)
	assert.FileExists(t, f.e02.TargetPath)
	assert.Equal(t, models.MediaSubActive, e.subRow(current.ID).Status)
}
