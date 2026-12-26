package organize

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

// 预览和真实执行都必须看每个位置的当前文件，不能由视频是否存在推断字幕和元数据的去留。
func TestDeletePreviewRelatedFiles(t *testing.T) {
	e := newEnv(t)
	lib := e.library(LibraryInput{Name: "剧集", Kind: models.MediaKindTV, Path: e.tv})
	movie, fid := e.libFile("Show/S01E01.mkv")
	sub, sid := e.libFile("Show/S01E01.zh.ass")
	nfo, nid := e.libFile("Show/S01E01.nfo")
	image, _ := e.libFile("Show/S01E01-thumb.jpg")
	shared, sharedID := e.libFile("Show/tvshow.nfo")
	other, _ := e.libFile("Show/S01E02.mkv")
	require.NoError(t, os.Remove(movie))
	extras, err := json.Marshal([]extra{
		{Target: sub, FileID: sid, Source: "/not-for-preview/private.ass"},
		{Target: nfo, FileID: nid, Kind: extraMeta},
		{Target: image, FileID: "old", Kind: extraMeta},
		{Target: shared, FileID: sharedID, Kind: extraMeta},
	})
	require.NoError(t, err)
	r := e.putRows(models.MediaTransferHistory{
		LibraryID: lib.ID, MediaType: models.MediaKindTV, TMDBID: tlouTMDB, Season: 1, Episode: 1, Mode: models.MediaModeHardlink,
		Status: models.MediaTransferDone, TargetPath: movie, TargetFileID: fid, Extras: string(extras),
	})[0]
	files, err := e.svc.LibraryFiles(e.ctx, FileQuery{MediaType: models.MediaKindTV, TMDBID: tlouTMDB, Season: 1})
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, FileMissing, files[0].State)
	raw, err := json.Marshal(files[0])
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "/not-for-preview/")
	var view struct {
		Related []struct {
			Path        string `json:"path"`
			State       string `json:"state"`
			Kind        string `json:"kind"`
			Conditional bool   `json:"conditional"`
		} `json:"related_files"`
	}
	require.NoError(t, json.Unmarshal(raw, &view))
	got := map[string]string{}
	for _, f := range view.Related {
		got[f.Path] = f.Kind + "/" + f.State
		assert.Equal(t, f.Path == shared, f.Conditional)
	}
	assert.Equal(t, map[string]string{sub: "subtitle/ours", nfo: "meta/ours", image: "meta/changed", shared: "meta/ours"}, got)
	assert.NotContains(t, files[0].Note, "只删记录")
	_, err = e.svc.DeleteHistoryWith(e.ctx, r.ID, DeleteOptions{Files: true})
	require.NoError(t, err)
	assert.NoFileExists(t, sub)
	assert.NoFileExists(t, nfo)
	assert.FileExists(t, image)
	assert.FileExists(t, shared)
	assert.FileExists(t, other)
}

func TestDeletePreviewMatchesOwnershipCheck(t *testing.T) {
	e := newEnv(t)
	lib := e.library(LibraryInput{Name: "剧集", Kind: models.MediaKindTV, Path: e.tv})
	src, _ := e.libFile("src.mkv")
	dst := filepath.Join(e.tv, "Show.mkv")
	require.NoError(t, os.Link(src, dst))
	// 旧记录没编号。虽与源文件是同一 inode，RemoveIfOurs 也只会保留。
	r := e.putRows(models.MediaTransferHistory{
		LibraryID: lib.ID, MediaType: models.MediaKindTV, TMDBID: tlouTMDB, Season: 1, Episode: 1, Mode: models.MediaModeHardlink,
		Status: models.MediaTransferDone, SourcePath: src, TargetPath: dst,
	})[0]
	files, err := e.svc.LibraryFiles(e.ctx, FileQuery{MediaType: models.MediaKindTV, TMDBID: tlouTMDB, Season: 1})
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, FileChanged, files[0].State)
	kept, err := e.svc.DeleteHistoryWith(e.ctx, r.ID, DeleteOptions{Files: true})
	require.NoError(t, err)
	assert.NotEmpty(t, kept)
	assert.FileExists(t, dst)
}
