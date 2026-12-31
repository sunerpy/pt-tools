package scheduler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

// 推送前辅种（#933）：辅种后台每一拍把等原种子下完到期的记录改成没成（可以重试），没到期的不动。
func TestReseedWorker_ExpiresPushWaits(t *testing.T) {
	w, _, db := newReseedWorkerForTest(t)
	past := time.Now().Add(-time.Minute)
	future := time.Now().Add(time.Hour)
	due := models.ReseedRecord{InfoHash: "a", SiteName: "hdsky", State: models.ReseedWaiting, Origin: "rss", WaitUntil: &past}
	later := models.ReseedRecord{InfoHash: "b", SiteName: "hdsky", State: models.ReseedWaiting, Origin: "rss", WaitUntil: &future}
	require.NoError(t, db.Create(&due).Error)
	require.NoError(t, db.Create(&later).Error)
	w.Start()
	require.Eventually(t, func() bool {
		var r models.ReseedRecord
		return db.First(&r, due.ID).Error == nil && r.State == models.ReseedFailed
	}, 5*time.Second, 10*time.Millisecond)
	var r models.ReseedRecord
	require.NoError(t, db.First(&r, due.ID).Error)
	assert.True(t, r.Retryable)
	var l models.ReseedRecord
	require.NoError(t, db.First(&l, later.ID).Error)
	assert.Equal(t, models.ReseedWaiting, l.State, "没到期的不动")
}
