package organize

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

func removalSnapshot(t *testing.T, e *env, count int) DeleteOptions {
	t.Helper()
	files, err := e.svc.LibraryFiles(e.ctx, FileQuery{MediaType: models.MediaKindTV, TMDBID: tlouTMDB, Season: 1})
	require.NoError(t, err)
	opts := DeleteOptions{Files: true, ExpectedRemovalKeys: map[string]bool{}}
	for _, f := range files {
		require.NotNil(t, f.RemovalKeys)
		for _, k := range f.RemovalKeys {
			assert.Len(t, k, 22)
			opts.ExpectedRemovalKeys[k] = true
		}
		raw, encodeErr := json.Marshal(f)
		require.NoError(t, encodeErr)
		assert.NotContains(t, string(raw), "/private-source")
		assert.NotContains(t, string(raw), "file_id")
	}
	require.Len(t, opts.ExpectedRemovalKeys, count)
	return opts
}

func TestDeleteHistoryWithRemovalSnapshot(t *testing.T) {
	e := newEnv(t)
	lib := e.library(LibraryInput{Name: "剧集", Kind: models.MediaKindTV, Path: e.tv})
	video, fid := e.libFile("Show/S01E01.mkv")
	row := e.putRows(models.MediaTransferHistory{
		LibraryID: lib.ID, MediaType: models.MediaKindTV, TMDBID: tlouTMDB, Season: 1, Episode: 1, Mode: models.MediaModeCopy,
		Status: models.MediaTransferDone, TargetPath: video, TargetFileID: fid,
	})[0]
	opts := removalSnapshot(t, e, 1)
	// 组合操作先核对过。轮到这个文件时，另一轮整理已经放入了新字幕。
	sub, sid := e.libFile("Show/S01E01.ass")
	require.NoError(t, e.db.Model(&row).Update("extras", encodeExtras([]extra{{Target: sub, FileID: sid, Source: "/private-source"}})).Error)
	_, err := e.svc.DeleteHistoryWith(e.ctx, row.ID, opts)
	require.ErrorIs(t, err, ErrStale)
	assert.FileExists(t, video)
	assert.FileExists(t, sub)
	// 同一记录和路径，文件已经换过且新文件归属也已更新。旧确认不能顺带删除新版本。
	opts = removalSnapshot(t, e, 2)
	require.NoError(t, os.Rename(video, video+".old"))
	_, newID := e.libFile("Show/S01E01.mkv")
	require.NotEqual(t, fid, newID)
	require.NoError(t, e.db.Model(&row).Update("target_file_id", newID).Error)
	_, err = e.svc.DeleteHistoryWith(e.ctx, row.ID, opts)
	require.ErrorIs(t, err, ErrStale)
	assert.FileExists(t, video)
	assert.FileExists(t, sub)
}

func TestDeleteHistoryWithRemovalSnapshotHandover(t *testing.T) {
	e := newEnv(t)
	lib := e.library(LibraryInput{Name: "剧集", Kind: models.MediaKindTV, Path: e.tv})
	first, fid := e.libFile("Show/S01E01.mkv")
	second, sid := e.libFile("Show/S01E02.mkv")
	sub, subID := e.libFile("Show/S01E01.ass")
	poster, pid := e.libFile("Show/poster.jpg")
	rows := e.putRows(models.MediaTransferHistory{
		LibraryID: lib.ID, MediaType: models.MediaKindTV, TMDBID: tlouTMDB, Season: 1, Episode: 1, Mode: models.MediaModeCopy,
		Status: models.MediaTransferDone, TargetPath: first, TargetFileID: fid,
		Extras: encodeExtras([]extra{{Target: sub, FileID: subID}, {Target: poster, FileID: pid, Kind: extraMeta}}),
	}, models.MediaTransferHistory{
		LibraryID: lib.ID, MediaType: models.MediaKindTV, TMDBID: tlouTMDB, Season: 1, Episode: 2, Mode: models.MediaModeCopy,
		Status: models.MediaTransferDone, TargetPath: second, TargetFileID: sid,
	})
	opts := removalSnapshot(t, e, 4)
	// 先删种子后主文件与字幕已消失。剩下的目录海报继续由本批的第二条记录接管。
	require.NoError(t, os.Remove(first))
	require.NoError(t, os.Remove(sub))
	_, err := e.svc.DeleteHistoryWith(e.ctx, rows[0].ID, opts)
	require.NoError(t, err)
	require.FileExists(t, poster)
	_, err = e.svc.DeleteHistoryWith(e.ctx, rows[1].ID, opts)
	require.NoError(t, err)
	assert.NoFileExists(t, second)
	assert.NoFileExists(t, poster)
}
