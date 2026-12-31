// Package probe 用 mediainfo 读视频文件实际的画面：分辨率、编码、位深、HDR 与杜比视界 profile。
//
// 种子标题写的「2160p」「HDR」不一定对：标 2160p 的可能是 1080p 拉伸的，流媒体的「DV」多半是 P5（只有杜比视界、没有 HDR10
// 回退，不支持杜比视界的设备上偏紫偏绿），MWeb、CHDWEB 这类标题里的「HDR」实际是 HDR Vivid。整理入库以后按文件实测一次，
// 写进整理记录。mediainfo 不在 PATH 里时不测（Docker 镜像里装了；飞牛应用与直接运行的二进制要自己装）。
//
// 读的是 mediainfo --ParseSpeed=0 --Output=JSON：只读文件头与开头的几帧（2026-12-11 用库里 9 个文件的前 16 MB 核对过，
// 和完整解析的结果一样）。
package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// HDR 的种类（Result.HDR 里的值）。
const (
	HDRDolbyVision = "DV"
	HDR10          = "HDR10"
	HDR10Plus      = "HDR10+"
	HDRHLG         = "HLG"
	HDRVivid       = "HDR Vivid"
)

var (
	// ErrUnavailable 是没装 mediainfo（PATH 里找不到）。
	ErrUnavailable = errors.New("没装 mediainfo，不能实测画面")
	// ErrNoVideo 是文件里没有视频轨（或者 mediainfo 没认出来）。
	ErrNoVideo = errors.New("没有认出视频轨")
)

// Result 是一个视频文件实测的画面。HDR 按杜比视界、HDR10+、HDR10、HLG、HDR Vivid 的顺序，SDR 时为空；
// DVProfile 是杜比视界的 profile（"5"、"7"、"8.1"、"8.4" 等），没有杜比视界时为空。
type Result struct {
	Width, Height int
	Codec         string
	BitDepth      int
	HDR           []string
	DVProfile     string
}

// OnlyDolbyVision 报告是不是只有杜比视界、没有 HDR10 或 HLG 回退（P5）。
func (r Result) OnlyDolbyVision() bool {
	return slices.Equal(r.HDR, []string{HDRDolbyVision})
}

// Resolution 是分辨率档位（2160p、1080p……）：按宽和高里档位更高的那个算，宽银幕的 3840×1598 也是 2160p。
func (r Result) Resolution() string {
	tiers := []struct {
		w, h int
		name string
	}{{7000, 4000, "4320p"}, {3200, 2000, "2160p"}, {1800, 1000, "1080p"}, {1200, 700, "720p"}, {1000, 560, "576p"}}
	for _, t := range tiers {
		if r.Width >= t.w || r.Height >= t.h {
			return t.name
		}
	}
	if r.Height > 0 {
		return strconv.Itoa(r.Height) + "p"
	}
	return ""
}

// Summary 是给人看的一句话：「2160p · HEVC · 杜比视界 P8.1 · HDR10」「1080p · AVC · SDR」。
func (r Result) Summary() string {
	parts := []string{}
	if res := r.Resolution(); res != "" {
		parts = append(parts, res)
	}
	if r.Codec != "" {
		parts = append(parts, r.Codec)
	}
	if len(r.HDR) == 0 {
		return strings.Join(append(parts, "SDR"), " · ")
	}
	for _, h := range r.HDR {
		if h != HDRDolbyVision {
			parts = append(parts, h)
			continue
		}
		dv := "杜比视界"
		if r.DVProfile != "" {
			dv += " P" + r.DVProfile
		}
		if r.OnlyDolbyVision() {
			dv += "（没有 HDR10）"
		}
		parts = append(parts, dv)
	}
	return strings.Join(parts, " · ")
}

// HDRText 是存进整理记录的 HDR（逗号分开，SDR 时为空）。
func (r Result) HDRText() string { return strings.Join(r.HDR, ",") }

type miTrack struct {
	Type       string `json:"@type"`
	Format     string `json:"Format"`
	Width      string `json:"Width"`
	Height     string `json:"Height"`
	BitDepth   string `json:"BitDepth"`
	HDRFormat  string `json:"HDR_Format"`
	HDRProfile string `json:"HDR_Format_Profile"`
	HDRCompat  string `json:"HDR_Format_Compatibility"`
	Transfer   string `json:"transfer_characteristics"`
}

// dvProfileRe 认杜比视界的编码标识：dvhe、dvh1（HEVC），dvav、dva1（AVC），dav1（AV1），后面是 profile
var dvProfileRe = regexp.MustCompile(`(?i)\b(?:dvhe|dvh1|dvav|dva1|dav1)\.(\d{1,2})\b`)

// Parse 读 mediainfo --Output=JSON 的输出（第一条视频轨）。
func Parse(out []byte) (Result, error) {
	var doc struct {
		Media struct {
			Track []miTrack `json:"track"`
		} `json:"media"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return Result{}, fmt.Errorf("读不懂 mediainfo 的输出: %w", err)
	}
	var v *miTrack
	for i := range doc.Media.Track {
		if doc.Media.Track[i].Type == "Video" {
			v = &doc.Media.Track[i]
			break
		}
	}
	if v == nil {
		return Result{}, ErrNoVideo
	}
	r := Result{Codec: strings.TrimSpace(v.Format)}
	r.Width, _ = strconv.Atoi(strings.TrimSpace(v.Width))
	r.Height, _ = strconv.Atoi(strings.TrimSpace(v.Height))
	r.BitDepth, _ = strconv.Atoi(strings.TrimSpace(v.BitDepth))

	formats := strings.ToLower(v.HDRFormat)
	compat := strings.ToLower(v.HDRCompat)
	transfer := strings.ToLower(v.Transfer)
	has := map[string]bool{}
	if strings.Contains(formats, "dolby vision") {
		has[HDRDolbyVision] = true
		r.DVProfile = dvProfile(v.HDRProfile, compat)
	}
	if strings.Contains(formats, "2094 app 4") || strings.Contains(compat, "hdr10+") {
		has[HDR10Plus] = true
	}
	if strings.Contains(formats, "hdr vivid") {
		has[HDRVivid] = true
	}
	// HDR10：静态元数据（SMPTE ST 2086）或兼容 HDR10；PQ 而没写 HDR 格式的也按 HDR10（没有静态元数据的 PQ10）
	hdr10Compat := strings.Contains(strings.ReplaceAll(compat, "hdr10+", ""), "hdr10")
	switch {
	case strings.Contains(formats, "2086") || hdr10Compat:
		has[HDR10] = true
	case strings.Contains(transfer, "pq") && len(has) == 0:
		has[HDR10] = true
	}
	if strings.Contains(transfer, "hlg") || strings.Contains(transfer, "b67") || strings.Contains(compat, "hlg") {
		has[HDRHLG] = true
	}
	for _, h := range []string{HDRDolbyVision, HDR10Plus, HDR10, HDRHLG, HDRVivid} {
		if has[h] {
			r.HDR = append(r.HDR, h)
		}
	}
	return r, nil
}

// dvProfile 是杜比视界的 profile：dvhe.05 → "5"；P8 按兼容的基础层分 8.1（HDR10）、8.2（SDR）、8.4（HLG）。
func dvProfile(profile, compat string) string {
	m := dvProfileRe.FindStringSubmatch(profile)
	if m == nil {
		return ""
	}
	n, _ := strconv.Atoi(m[1])
	p := strconv.Itoa(n)
	if n == 8 {
		switch {
		case strings.Contains(compat, "hlg"):
			p += ".4"
		case strings.Contains(compat, "hdr10"):
			p += ".1"
		case strings.Contains(compat, "sdr"):
			p += ".2"
		}
	}
	return p
}

// Runner 调本机的 mediainfo。零值可以直接用（按 PATH 找 mediainfo，每个文件最多等 DefaultTimeout）。
type Runner struct {
	// look 找 mediainfo（测试里换成假的），为空时用 exec.LookPath
	look    func(string) (string, error)
	timeout time.Duration
}

// DefaultTimeout 是读一个文件最多等多久（网络共享上的文件读得慢）。
const DefaultTimeout = time.Minute

// maxOutput 是 mediainfo 输出的上限：一个文件的 JSON 一般几 KB 到几十 KB。
const maxOutput = 4 << 20

func (r *Runner) path() (string, error) {
	look := exec.LookPath
	if r != nil && r.look != nil {
		look = r.look
	}
	p, err := look("mediainfo")
	if err != nil || p == "" {
		return "", ErrUnavailable
	}
	return p, nil
}

// Available 报告装没装 mediainfo。
func (r *Runner) Available() bool {
	_, err := r.path()
	return err == nil
}

var versionRe = regexp.MustCompile(`v(\d+(?:\.\d+)+)`)

// Version 是 mediainfo 的版本号（「24.04」）；没装、读不出来时为空。
func (r *Runner) Version(ctx context.Context) string {
	p, err := r.path()
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, p, "--Version").Output()
	if err != nil {
		return ""
	}
	if m := versionRe.FindSubmatch(out); m != nil {
		return string(m[1])
	}
	return ""
}

// Probe 实测一个文件。
func (r *Runner) Probe(ctx context.Context, file string) (Result, error) {
	p, err := r.path()
	if err != nil {
		return Result{}, err
	}
	timeout := DefaultTimeout
	if r != nil && r.timeout > 0 {
		timeout = r.timeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, "--ParseSpeed=0", "--Output=JSON", file)
	// 超时杀掉以后最多再等几秒输出关上（mediainfo 起的子进程拿着输出不放时不一直等）
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr limitedBuffer
	stdout.max, stderr.max = maxOutput, 4096
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Result{}, fmt.Errorf("mediainfo %d 秒内没读完", int(timeout/time.Second))
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return Result{}, fmt.Errorf("mediainfo 读不了这个文件: %s", msg)
	}
	if stdout.over {
		return Result{}, errors.New("mediainfo 的输出太长")
	}
	return Parse(stdout.Bytes())
}

// limitedBuffer 只留前 max 个字节，多出来的丢掉并记下 over。不内嵌 bytes.Buffer：那样会带出 ReadFrom，
// exec 用 io.Copy 时走 ReadFrom，绕过这里的上限。
type limitedBuffer struct {
	buf  bytes.Buffer
	max  int
	over bool
}

func (b *limitedBuffer) Bytes() []byte  { return b.buf.Bytes() }
func (b *limitedBuffer) String() string { return b.buf.String() }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room < len(p) {
		b.over = true
		if room > 0 {
			b.buf.Write(p[:room])
		}
		return len(p), nil
	}
	return b.buf.Write(p)
}
