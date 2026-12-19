package v2

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDBUserInfoRepo_EstimateBonusPerHour(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	repo, err := NewDBUserInfoRepo(db)
	require.NoError(t, err)

	ctx := context.Background()
	now := time.Now().Unix()

	// Seed initial record 1 hour ago with Bonus=100
	require.NoError(t, db.Create(&UserInfoRecord{
		Site:         "colapt",
		Username:     "u1",
		Bonus:        100,
		BonusPerHour: 0,
		Seeding:      10,
		LastUpdate:   now - 3600,
	}).Error)

	// 1. Normal increase (+12.5 over 1h) -> estimated ~12.5/h
	require.NoError(t, repo.Save(ctx, UserInfo{
		Site:         "colapt",
		Username:     "u1",
		Bonus:        112.5,
		BonusPerHour: 0,
		Seeding:      10,
	}))
	got, err := repo.Get(ctx, "colapt")
	require.NoError(t, err)
	assert.InDelta(t, 12.5, got.BonusPerHour, 0.2)

	// 2. Short-window reward spike (+500 in 10 min -> 3000/h >> 5 * 12.5/h) -> keep previous ~12.5/h
	require.NoError(t, db.Model(&UserInfoRecord{}).Where("site = ?", "colapt").Update("last_update", now-600).Error)
	require.NoError(t, repo.Save(ctx, UserInfo{
		Site:         "colapt",
		Username:     "u1",
		Bonus:        612.5,
		BonusPerHour: 0,
		Seeding:      10,
	}))
	got, err = repo.Get(ctx, "colapt")
	require.NoError(t, err)
	assert.InDelta(t, 12.5, got.BonusPerHour, 0.2)

	// 3. Spending bonus (Bonus drops to 200 within 24h) -> preserve previous ~12.5/h instead of dropping to 0
	require.NoError(t, db.Model(&UserInfoRecord{}).Where("site = ?", "colapt").Update("last_update", now-1800).Error)
	require.NoError(t, repo.Save(ctx, UserInfo{
		Site:         "colapt",
		Username:     "u1",
		Bonus:        200,
		BonusPerHour: 0,
		Seeding:      10,
	}))
	got, err = repo.Get(ctx, "colapt")
	require.NoError(t, err)
	assert.InDelta(t, 12.5, got.BonusPerHour, 0.2)
}
