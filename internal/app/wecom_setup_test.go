package app

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

func TestWeComSetupConcurrentChange(t *testing.T) {
	db := setupBindingChannelsDB(t)
	svc := NewNotificationService(db, nil, 0)
	ctx := t.Context()
	row := createConf(t, db, "wecom_aibot", "企微", `{"bot_id":"NewBot","secret":"hidden","admin_users":[]}`)
	snap, err := svc.WeComSetup(ctx, row.ID)
	require.NoError(t, err)
	assert.False(t, snap.HasAdmin)
	assert.False(t, snap.HasRecipient)
	view, err := json.Marshal(snap)
	require.NoError(t, err)
	assert.NotContains(t, string(view), "hidden")
	assert.NotContains(t, string(view), row.ConfigJSON)
	patch, err := snap.AdminUpdate("scanned")
	require.NoError(t, err)
	require.NoError(t, svc.UpdateConf(ctx, row.ID, UpdateConfReq{ConfigJSON: json.RawMessage(`{"admin_users":["existing"]}`)}))
	require.ErrorIs(t, svc.UpdateConf(ctx, row.ID, patch), ErrInvalidConf)
	got, err := svc.GetConf(ctx, row.ID)
	require.NoError(t, err)
	assert.JSONEq(t, `{"bot_id":"NewBot","secret":"hidden","admin_users":["existing"]}`, string(got.ConfigJSON))
	snap, err = svc.WeComSetup(ctx, row.ID)
	require.NoError(t, err)
	assert.True(t, snap.HasAdmin)
	assert.True(t, snap.HasRecipient)
	_, err = snap.AdminUpdate("new")
	assert.ErrorIs(t, err, ErrInvalidConf)
}

func TestWeComSetupBindingAndDisable(t *testing.T) {
	db := setupBindingChannelsDB(t)
	svc := NewNotificationService(db, nil, 0)
	ctx := t.Context()
	row := createConf(t, db, "wecom_aibot", "企微", `{"bot_id":"new","secret":"private"}`)
	require.NoError(t, db.Create(&models.ChannelBinding{NotificationConfID: row.ID, ChannelType: row.ChannelType, ChannelUserID: "bound", PtAdmin: true, Allowed: true}).Error)
	snap, err := svc.WeComSetup(ctx, row.ID)
	require.NoError(t, err)
	assert.True(t, snap.HasRecipient)
	assert.False(t, snap.HasAdmin)
	patch, err := snap.AdminUpdate("other")
	require.NoError(t, err)
	off := false
	require.NoError(t, svc.UpdateConf(ctx, row.ID, UpdateConfReq{Enabled: &off}))
	assert.ErrorIs(t, svc.UpdateConf(ctx, row.ID, patch), ErrInvalidConf)
	snap, err = svc.WeComSetup(ctx, row.ID)
	require.NoError(t, err)
	assert.False(t, snap.HasAdmin)
	assert.False(t, snap.Enabled)
	_, err = snap.AdminUpdate("new")
	assert.ErrorIs(t, err, ErrInvalidConf)
}
