package subscribe

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
)

// 空清单也要回传并核对。旧预览之后出现的库文件必须在任何一项操作开始前拦住。
func TestDeleteItemAddedLibraryFile(t *testing.T) {
	for _, add := range []string{"主文件", "字幕", "NFO"} {
		t.Run(add, func(t *testing.T) {
			e := newEnv(t)
			f := e.delFixture()
			require.NoError(t, os.Remove(f.e01.TargetPath))
			prev, err := e.svc.PreviewDelete(e.ctx, season2(1))
			require.NoError(t, err)
			require.Len(t, prev.Files, 1)
			require.Equal(t, organize.FileMissing, prev.Files[0].State)
			require.Empty(t, prev.Files[0].RelatedFiles)
			require.Equal(t, []string{}, prev.Files[0].RemovalKeys)

			name := f.e01.TargetPath
			switch add {
			case "主文件":
				require.NoError(t, os.Link(f.e01.SourcePath, name))
			default:
				name = filepath.Join(filepath.Dir(name), "S02E01.zh.ass")
				kind := ""
				if add == "NFO" {
					name = f.e01.TargetPath + ".nfo"
					kind = "meta"
				}
				require.NoError(t, os.WriteFile(name, []byte("new"), 0o600))
				fid, ferr := transfer.FileID(name)
				require.NoError(t, ferr)
				extras, jerr := json.Marshal([]map[string]string{{"target": name, "file_id": fid, "kind": kind}})
				require.NoError(t, jerr)
				require.NoError(t, e.db.Model(&f.e01).Update("extras", string(extras)).Error)
			}
			req := DeleteRequest{
				DeleteSelector: season2(1), HistoryIDs: []uint{f.e01.ID},
				Subscription: DeleteSubDelete, ExpectedSubscriptionIDs: []uint{f.sub.ID},
				Torrents: []DeleteTorrentReq{{TorrentKey: TorrentKey{1, "h1"}, DeleteData: true}},
			}
			require.NoError(t, json.Unmarshal([]byte(`{"expected_removal_keys":[]}`), &req))
			res, err := e.svc.DeleteItem(e.ctx, req)
			assert.ErrorIs(t, err, organize.ErrStale)
			assert.Nil(t, res)
			assert.FileExists(t, name)
			assert.Empty(t, e.dl.removed)
			assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status)
		})
	}
}

type replaceDuringLibraryCheck struct {
	LibraryDeleter
	replace func()
}

func (d replaceDuringLibraryCheck) LibraryFiles(ctx context.Context, q organize.FileQuery) ([]organize.LibraryFile, error) {
	d.replace()
	return d.LibraryDeleter.LibraryFiles(ctx, q)
}

func TestDeleteItemStaleSubscriptionDuringLibraryCheck(t *testing.T) {
	e := newEnv(t)
	f := e.delFixture()
	prev, err := e.svc.PreviewDelete(e.ctx, season2(1))
	require.NoError(t, err)
	require.Len(t, prev.Files, 1)
	var current *models.MediaSubscription
	e.svc.cfg.Deleter = replaceDuringLibraryCheck{
		LibraryDeleter: e.svc.cfg.Deleter,
		replace: func() {
			require.NoError(t, e.svc.DeleteSubscription(e.ctx, f.sub.ID))
			current = e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
		},
	}
	res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{
		DeleteSelector: season2(1), HistoryIDs: []uint{f.e01.ID}, ExpectedRemovalKeys: prev.Files[0].RemovalKeys,
		ExpectedSubscriptionIDs: []uint{f.sub.ID}, Subscription: DeleteSubDelete,
	})
	require.NotNil(t, current)
	assert.ErrorIs(t, err, ErrSubscriptionChanged)
	assert.Nil(t, res)
	assert.FileExists(t, f.e01.TargetPath)
	assert.Equal(t, models.MediaSubActive, e.subRow(current.ID).Status)
}
