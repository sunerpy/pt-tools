package organize

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/probe"
	"github.com/sunerpy/pt-tools/models"
)

// fakeProber 按文件名回结果；没有的回 errNoSuch。calls 记下读过哪些文件。
type fakeProber struct {
	mu      sync.Mutex
	absent  bool
	results map[string]probe.Result
	calls   []string
}

var errNoSuch = errors.New("mediainfo 读不了这个文件: 坏文件")

func (f *fakeProber) Available() bool { return !f.absent }

func (f *fakeProber) Probe(_ context.Context, file string) (probe.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, file)
	if r, ok := f.results[filepath.Base(file)]; ok {
		return r, nil
	}
	return probe.Result{}, errNoSuch
}

func (f *fakeProber) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// doneRow 记一条整理成的记录，target 在 e.root 下（存在与否由 write 决定）。
func (e *env) doneRow(name string, write bool) models.MediaTransferHistory {
	e.t.Helper()
	target := filepath.Join(e.root, "media", "movies", name)
	if write {
		require.NoError(e.t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(e.t, os.WriteFile(target, []byte("x"), 0o644))
	}
	row := models.MediaTransferHistory{
		SourcePath: filepath.Join(e.dlDir, name), TargetPath: target, Status: models.MediaTransferDone,
		MediaType: models.MediaKindMovie, Title: name, CreatedAt: e.Now(), UpdatedAt: e.Now(),
	}
	require.NoError(e.t, e.db.Create(&row).Error)
	return row
}

func (e *env) historyRow(id uint) models.MediaTransferHistory {
	e.t.Helper()
	var row models.MediaTransferHistory
	require.NoError(e.t, e.db.First(&row, id).Error)
	return row
}

// 后台实测：整理成的记录（新的先）按库里的文件实测，写进记录；文件不在库里时读源文件；都不在的、读不了的写明原因，
// 一天以后再试；没成的记录不测；测过的不再测。没装 mediainfo 时什么都不做。
func TestProbePending(t *testing.T) {
	e := newEnv(t)
	p8 := probe.Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{probe.HDRDolbyVision, probe.HDR10}, DVProfile: "8.1"}
	sdr := probe.Result{Width: 1920, Height: 1080, Codec: "AVC", BitDepth: 8}
	fp := &fakeProber{results: map[string]probe.Result{"a.mkv": p8, "b.mkv": sdr}}
	e.svc.cfg.Prober = fp

	a := e.doneRow("a.mkv", true)
	b := e.doneRow("b.mkv", false) // 库里没有：读源文件
	require.NoError(t, os.WriteFile(filepath.Join(e.dlDir, "b.mkv"), []byte("x"), 0o644))
	gone := e.doneRow("gone.mkv", false)
	bad := e.doneRow("bad.mkv", true)
	failed := e.doneRow("failed.mkv", true)
	require.NoError(t, e.db.Model(&models.MediaTransferHistory{}).Where("id = ?", failed.ID).Update("status", models.MediaTransferFailed).Error)

	e.svc.probePending(e.ctx)

	ra := e.historyRow(a.ID)
	assert.Equal(t, 3840, ra.ProbeWidth)
	assert.Equal(t, 2160, ra.ProbeHeight)
	assert.Equal(t, "HEVC", ra.ProbeCodec)
	assert.Equal(t, "DV,HDR10", ra.ProbeHDR)
	assert.Equal(t, "8.1", ra.ProbeDVProfile)
	assert.Equal(t, "2160p · HEVC · 杜比视界 P8.1 · HDR10", ra.ProbeSummary)
	assert.Empty(t, ra.ProbeNote)
	require.NotNil(t, ra.ProbedAt)

	assert.Equal(t, "1080p · AVC · SDR", e.historyRow(b.ID).ProbeSummary, "库里没有时读源文件")
	rg := e.historyRow(gone.ID)
	assert.Equal(t, "库里和下载目录里都没有这个文件", rg.ProbeNote)
	require.NotNil(t, rg.ProbedAt)
	assert.Contains(t, e.historyRow(bad.ID).ProbeNote, "坏文件")
	assert.Nil(t, e.historyRow(failed.ID).ProbedAt, "没整理成的不测")
	assert.NotContains(t, fp.called(), filepath.Join(e.root, "media", "movies", "failed.mkv"))
	calls := fp.called()
	require.Len(t, calls, 3, "不在的文件不调 mediainfo")
	assert.Equal(t, bad.TargetPath, calls[0], "新的先测")

	// 再来一轮：测过的不再测，没测成的不到一天不再试
	e.svc.probePending(e.ctx)
	assert.Len(t, fp.called(), 3)
	e.advance(25 * time.Hour)
	fp.mu.Lock()
	fp.results["bad.mkv"] = sdr
	fp.mu.Unlock()
	e.svc.probePending(e.ctx)
	rb := e.historyRow(bad.ID)
	assert.Equal(t, "1080p · AVC · SDR", rb.ProbeSummary, "一天以后再试，这次成了")
	assert.Empty(t, rb.ProbeNote)

	// 没装 mediainfo：不测
	fp.mu.Lock()
	fp.absent = true
	fp.mu.Unlock()
	n := len(fp.called())
	e.doneRow("c.mkv", true)
	e.svc.probePending(e.ctx)
	assert.Len(t, fp.called(), n)

	// 没接实测：不测、不报错
	e.svc.cfg.Prober = nil
	e.svc.probePending(e.ctx)
}

// 设置里写明装没装 mediainfo。
func TestSettingsProbeAvailable(t *testing.T) {
	e := newEnv(t)
	set, err := e.svc.Settings(e.ctx)
	require.NoError(t, err)
	assert.False(t, set.ProbeAvailable, "没接实测")
	e.svc.cfg.Prober = &fakeProber{}
	set, err = e.svc.Settings(e.ctx)
	require.NoError(t, err)
	assert.True(t, set.ProbeAvailable)
	e.svc.cfg.Prober = &fakeProber{absent: true}
	set, err = e.svc.Settings(e.ctx)
	require.NoError(t, err)
	assert.False(t, set.ProbeAvailable)
}

// 读着读着 mediainfo 没了（被卸载）：这一轮停下，没读的不记；路径为空的跳过。
func TestProbePendingStopsWhenUnavailable(t *testing.T) {
	e := newEnv(t)
	e.svc.cfg.Prober = &goneProber{}
	a := e.doneRow("a.mkv", true)
	e.svc.probePending(e.ctx)
	assert.Nil(t, e.historyRow(a.ID).ProbedAt, "mediainfo 没了：不记")
	assert.Empty(t, existingFile("", filepath.Join(e.root, "nope")))
	assert.Empty(t, existingFile(e.root), "目录不算")
}

type goneProber struct{}

func (goneProber) Available() bool { return true }

func (goneProber) Probe(context.Context, string) (probe.Result, error) {
	return probe.Result{}, probe.ErrUnavailable
}
