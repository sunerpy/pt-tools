package probe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	require.NoError(t, err)
	return b
}

// 解析 mediainfo --Output=JSON：real_ 开头的是库里真实文件（前 16 MB，mediainfo 24.04）的输出去掉文件名与标识，
// synthetic_ 开头的是按 mediainfo 的字段写法写的（库里没有这样的文件）。
func TestParse(t *testing.T) {
	for _, c := range []struct {
		name    string
		want    Result
		summary string
	}{
		{"real_dv_p5_mweb", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDRDolbyVision}, DVProfile: "5"}, "2160p · HEVC · 杜比视界 P5（没有 HDR10）"},
		{"real_dv_p5_hhweb", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDRDolbyVision}, DVProfile: "5"}, "2160p · HEVC · 杜比视界 P5（没有 HDR10）"},
		{"real_hdr_vivid_mweb", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDRVivid}}, "2160p · HEVC · HDR Vivid"},
		{"real_hdr_vivid_chdweb", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDRVivid}}, "2160p · HEVC · HDR Vivid"},
		{"real_hdr10_uhd_remux", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDR10}}, "2160p · HEVC · HDR10"},
		{"real_hdr10_web_mp4", Result{Width: 3840, Height: 1920, Codec: "HEVC", BitDepth: 10, HDR: []string{HDR10}}, "2160p · HEVC · HDR10"},
		{"real_hdr10_encode_scope", Result{Width: 3840, Height: 1598, Codec: "HEVC", BitDepth: 10, HDR: []string{HDR10}}, "2160p · HEVC · HDR10"},
		{"real_sdr_2160p", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 8}, "2160p · HEVC · SDR"},
		{"real_sdr_1080p_avc", Result{Width: 1920, Height: 1080, Codec: "AVC", BitDepth: 8}, "1080p · AVC · SDR"},
		{"synthetic_dv_p81_hdr10", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDRDolbyVision, HDR10}, DVProfile: "8.1"}, "2160p · HEVC · 杜比视界 P8.1 · HDR10"},
		{"synthetic_dv_p7_bluray", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDRDolbyVision, HDR10}, DVProfile: "7"}, "2160p · HEVC · 杜比视界 P7 · HDR10"},
		{"synthetic_dv_p84_hlg", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDRDolbyVision, HDRHLG}, DVProfile: "8.4"}, "2160p · HEVC · 杜比视界 P8.4 · HLG"},
		{"synthetic_hdr10plus", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDR10Plus, HDR10}}, "2160p · HEVC · HDR10+ · HDR10"},
		{"synthetic_hlg", Result{Width: 3840, Height: 2160, Codec: "HEVC", BitDepth: 10, HDR: []string{HDRHLG}}, "2160p · HEVC · HLG"},
		{"synthetic_av1_pq_no_metadata", Result{Width: 3840, Height: 2160, Codec: "AV1", BitDepth: 10, HDR: []string{HDR10}}, "2160p · AV1 · HDR10"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Parse(fixture(t, c.name))
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
			assert.Equal(t, c.summary, got.Summary())
		})
	}

	_, err := Parse(fixture(t, "synthetic_no_video"))
	assert.ErrorIs(t, err, ErrNoVideo)
	_, err = Parse([]byte("not json"))
	assert.Error(t, err)
}

// 只有杜比视界、没有 HDR10 回退的是 P5：OnlyDolbyVision 为真；带 HDR10、HLG 的不是。
func TestOnlyDolbyVision(t *testing.T) {
	p5, err := Parse(fixture(t, "real_dv_p5_mweb"))
	require.NoError(t, err)
	assert.True(t, p5.OnlyDolbyVision())
	p8, err := Parse(fixture(t, "synthetic_dv_p81_hdr10"))
	require.NoError(t, err)
	assert.False(t, p8.OnlyDolbyVision())
	sdr, err := Parse(fixture(t, "real_sdr_1080p_avc"))
	require.NoError(t, err)
	assert.False(t, sdr.OnlyDolbyVision())
}

// 分辨率按宽和高里更像的那一档：宽银幕的 3840×1598 也是 2160p。
func TestResolution(t *testing.T) {
	for _, c := range []struct {
		w, h int
		want string
	}{
		{3840, 2160, "2160p"},
		{3840, 1598, "2160p"},
		{4096, 1716, "2160p"},
		{1920, 1080, "1080p"},
		{1920, 800, "1080p"},
		{1440, 1080, "1080p"},
		{1280, 720, "720p"},
		{1280, 534, "720p"},
		{720, 576, "576p"},
		{720, 480, "480p"},
		{0, 0, ""},
		{7680, 4320, "4320p"},
	} {
		assert.Equal(t, c.want, Result{Width: c.w, Height: c.h}.Resolution(), "%dx%d", c.w, c.h)
	}
}

// skipNoShell 跳过要用 sh 脚本当假 mediainfo 的测试（Windows 上没有 sh，脚本也不能直接执行）。
func skipNoShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("假的 mediainfo 是 sh 脚本，Windows 上跑不了")
	}
}

// Runner：没装 mediainfo 时回 ErrUnavailable；有的时候按 --ParseSpeed=0 --Output=JSON 读一个文件。测试里用假的 mediainfo。
func TestRunner(t *testing.T) {
	r := &Runner{look: func(string) (string, error) { return "", errors.New("not found") }}
	_, err := r.Probe(context.Background(), "/x.mkv")
	assert.ErrorIs(t, err, ErrUnavailable)
	assert.False(t, r.Available())
	skipNoShell(t)

	dir := t.TempDir()
	script := filepath.Join(dir, "mediainfo")
	fx, err := filepath.Abs(filepath.Join("testdata", "real_hdr10_uhd_remux.json"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(script, []byte(`#!/bin/sh
if [ "$1" = "--Version" ]; then echo "MediaInfo Command line,"; echo "MediaInfoLib - v24.04"; exit 0; fi
[ "$1" = "--ParseSpeed=0" ] && [ "$2" = "--Output=JSON" ] || { echo "bad args: $*" >&2; exit 3; }
case "$3" in */missing.mkv) echo "no such file" >&2; exit 1 ;; esac
cat '`+fx+`'
`), 0o755))
	r = &Runner{look: func(string) (string, error) { return script, nil }, timeout: 5 * time.Second}
	assert.True(t, r.Available())
	assert.Equal(t, "24.04", r.Version(context.Background()))
	got, err := r.Probe(context.Background(), filepath.Join(dir, "a.mkv"))
	require.NoError(t, err)
	assert.Equal(t, "2160p · HEVC · HDR10", got.Summary())
	_, err = r.Probe(context.Background(), filepath.Join(dir, "missing.mkv"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no such file")
	assert.NotErrorIs(t, err, ErrUnavailable)
}

// 杜比视界 profile 的边角：认不出的不写；P8 兼容 SDR 的是 8.2；没写兼容的只写 8。
func TestDVProfile(t *testing.T) {
	assert.Empty(t, dvProfile("", ""))
	assert.Empty(t, dvProfile("hev1", ""))
	assert.Equal(t, "8.2", dvProfile("dvhe.08", "sdr"))
	assert.Equal(t, "8", dvProfile("dvhe.08", ""))
	assert.Equal(t, "10", dvProfile("dav1.10", ""))
}

// mediainfo 读太久、出错没写原因、输出太长时写明；读版本出错时为空。
func TestRunnerFailures(t *testing.T) {
	skipNoShell(t)
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
		return p
	}
	slow := write("slow", "exec sleep 5")
	r := &Runner{look: func(string) (string, error) { return slow, nil }, timeout: 50 * time.Millisecond}
	_, err := r.Probe(context.Background(), "/x.mkv")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "秒内没读完")

	quiet := write("quiet", "exit 2")
	r = &Runner{look: func(string) (string, error) { return quiet, nil }}
	_, err = r.Probe(context.Background(), "/x.mkv")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exit status 2")
	assert.Empty(t, r.Version(context.Background()), "读不出版本")

	huge := write("huge", "head -c 5000000 /dev/zero")
	r = &Runner{look: func(string) (string, error) { return huge, nil }}
	_, err = r.Probe(context.Background(), "/x.mkv")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "太长")

	noVer := write("nover", "echo hello")
	r = &Runner{look: func(string) (string, error) { return noVer, nil }}
	assert.Empty(t, r.Version(context.Background()), "输出里没有版本号")
	assert.Empty(t, (&Runner{look: func(string) (string, error) { return "", errors.New("x") }}).Version(context.Background()))

	// 零值的 Runner 按 PATH 找：PATH 里没有 mediainfo 时不可用
	t.Setenv("PATH", dir)
	var zero Runner
	assert.False(t, zero.Available())
}

func TestLimitedBuffer(t *testing.T) {
	b := limitedBuffer{max: 5}
	n, err := b.Write([]byte("abc"))
	require.NoError(t, err)
	assert.Equal(t, 3, n)
	n, err = b.Write([]byte("defg"))
	require.NoError(t, err)
	assert.Equal(t, 4, n)
	assert.Equal(t, "abcde", b.String())
	assert.True(t, b.over)
	_, _ = b.Write([]byte("h"))
	assert.Equal(t, "abcde", b.String())
}
