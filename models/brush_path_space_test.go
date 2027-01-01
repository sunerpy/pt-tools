package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrushPathSpaceMigration(t *testing.T) {
	db := newMemDB(t, &BrushTask{}, &DownloaderDirectory{})
	require.True(t, db.Migrator().HasColumn(&BrushTask{}, "path_space"))
	require.True(t, db.Migrator().HasColumn(&DownloaderDirectory{}, "volume_group"))
	// 给已经存在的任务和目录补列，保留原来按默认盘检查的行为。
	require.NoError(t, db.Migrator().DropColumn(&BrushTask{}, "path_space"))
	require.NoError(t, db.Migrator().DropColumn(&DownloaderDirectory{}, "volume_group"))
	require.NoError(t, db.Exec("INSERT INTO brush_tasks(id,name,site_name,downloader_id,save_path,enabled) VALUES(1,'old','hdsky',2,'/data/brush',1)").Error)
	require.NoError(t, db.Exec("INSERT INTO downloader_directories(id,downloader_id,path,alias,is_default) VALUES(1,2,'/data','媒体',1)").Error)
	require.NoError(t, db.AutoMigrate(&BrushTask{}, &DownloaderDirectory{}))
	var got struct {
		Enabled     bool
		SavePath    string
		PathSpace   bool
		IsDefault   bool
		Alias       string
		VolumeGroup string
	}
	require.NoError(t, db.Raw("SELECT enabled,save_path,path_space,is_default,alias,volume_group FROM brush_tasks JOIN downloader_directories USING (downloader_id)").Scan(&got).Error)
	assert.True(t, got.Enabled)
	assert.Equal(t, "/data/brush", got.SavePath)
	assert.False(t, got.PathSpace)
	assert.True(t, got.IsDefault)
	assert.Equal(t, "媒体", got.Alias)
	assert.Empty(t, got.VolumeGroup)
}
