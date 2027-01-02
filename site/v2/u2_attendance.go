package v2

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image/gif"
	"image/png"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func u2Signed(doc *goquery.Document) bool {
	if doc == nil || doc.Find("a[href*='logout.php']").Length() == 0 {
		return false
	}
	return doc.Find("a[href*='showup.php'],h1,h2").FilterFunction(func(_ int, s *goquery.Selection) bool {
		switch strings.TrimSpace(s.Text()) {
		case "已签到", "已簽到", "感谢，今天已签到。", "感謝，今天已簽到。":
			return true
		}
		return false
	}).Length() > 0
}

func (d *NexusPHPDriver) u2Image(ctx context.Context, src string) (CaptchaImage, error) {
	var raw []byte
	var err error
	if strings.HasPrefix(src, "data:image/") {
		head, payload, ok := strings.Cut(src, ",")
		if !ok || !strings.HasSuffix(head, ";base64") || len(payload) > 8<<20 {
			return CaptchaImage{}, fmt.Errorf("U2 题图格式异常")
		}
		raw, err = base64.StdEncoding.DecodeString(payload)
	} else {
		base, e := url.Parse(d.BaseURL + "/showup.php")
		if e != nil {
			return CaptchaImage{}, e
		}
		img, e := base.Parse(src)
		if e != nil || src == "" || img.User != nil || img.Host != base.Host || img.Scheme != base.Scheme {
			return CaptchaImage{}, fmt.Errorf("U2 题图来源无法确认")
		}
		response, e := d.Execute(ctx, NexusPHPRequest{Path: img.RequestURI(), Referer: "/showup.php"})
		if e != nil {
			return CaptchaImage{}, e
		}
		raw = response.RawBody
	}
	if err != nil || len(raw) == 0 || len(raw) > 6<<20 {
		return CaptchaImage{}, fmt.Errorf("U2 题图无法读取")
	}
	mime := http.DetectContentType(raw)
	if mime == "image/gif" {
		cfg, e := gif.DecodeConfig(bytes.NewReader(raw))
		if e != nil || int64(cfg.Width)*int64(cfg.Height) > 4000000 {
			return CaptchaImage{}, fmt.Errorf("U2 题图尺寸异常")
		}
		frame, e := gif.Decode(bytes.NewReader(raw))
		if e != nil {
			return CaptchaImage{}, e
		}
		var buf bytes.Buffer
		if e = png.Encode(&buf, frame); e != nil {
			return CaptchaImage{}, e
		}
		raw = buf.Bytes()
		mime = "image/png"
	}
	if len(raw) > 6<<20 {
		return CaptchaImage{}, fmt.Errorf("U2 题图转换后过大")
	}
	if mime != "image/jpeg" && mime != "image/png" && mime != "image/webp" {
		return CaptchaImage{}, fmt.Errorf("U2 题图格式无法识别")
	}
	return CaptchaImage{Data: raw, MIME: mime}, nil
}

func (d *NexusPHPDriver) attendU2(ctx context.Context, solver AttendanceSolver) (AttendResult, error) {
	const path = "/showup.php"
	started := time.Now()
	page, err := d.Execute(ctx, NexusPHPRequest{Path: path})
	if err != nil {
		return AttendResult{}, err
	}
	if u2Signed(page.Document) {
		return AttendResult{Status: AttendAlready, Message: "U2 已确认今日签到"}, nil
	}
	if solver == nil {
		return AttendResult{}, ErrAttendanceNeedsAI
	}
	form := page.Document.Find("form").FilterFunction(func(_ int, f *goquery.Selection) bool { return f.Find("input[name='req']").Length() == 1 })
	if form.Length() != 1 {
		return AttendResult{}, fmt.Errorf("%w: U2 未返回签到表单", ErrAttendanceChallengeFailed)
	}
	fields := url.Values{}
	for _, key := range []string{"req", "hash", "form", "_csrf"} {
		value := form.Find("input[name='"+key+"']").AttrOr("value", "")
		if value == "" {
			return AttendResult{}, fmt.Errorf("%w: U2 验证参数不完整", ErrAttendanceChallengeFailed)
		}
		fields.Set(key, value)
	}
	var names, values, options []string
	invalidChoice := false
	form.Find("input[type=submit][name]").Each(func(_ int, button *goquery.Selection) {
		name := button.AttrOr("name", "")
		value := button.AttrOr("value", "")
		if strings.TrimSpace(name) == "" || strings.TrimSpace(value) == "" {
			invalidChoice = true
			return
		}
		names = append(names, name)
		values = append(values, value)
		label := value
		if _, err := strconv.Atoi(value); err == nil {
			label = strings.TrimSpace(button.Parent().Text())
		}
		options = append(options, label)
	})
	pictures := form.Find("img[src]")
	if invalidChoice || len(options) < 2 || len(options) > 12 || pictures.Length() != 1 {
		return AttendResult{}, fmt.Errorf("%w: U2 题图或作品选项无法确认", ErrAttendanceChallengeFailed)
	}
	img, err := d.u2Image(ctx, pictures.AttrOr("src", ""))
	if err != nil {
		return AttendResult{}, err
	}
	seen := map[string]bool{}
	for _, label := range options {
		if label == "" || seen[label] || len([]rune(label)) > 250 {
			return AttendResult{}, fmt.Errorf("%w: U2 作品选项不明确", ErrAttendanceChallengeFailed)
		}
		seen[label] = true
	}
	img.Options = options
	answer, err := solver.ReadCaptcha(ctx, img)
	if err != nil {
		return AttendResult{}, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(answer))
	if err != nil || strconv.Itoa(n) != strings.TrimSpace(answer) || n < 1 || n > len(options) {
		return AttendResult{}, fmt.Errorf("%w: 图中作品未认出", ErrAttendanceChallengeFailed)
	}
	if time.Since(started) > 115*time.Second {
		return AttendResult{}, fmt.Errorf("%w: U2 题目已过期", ErrAttendanceChallengeFailed)
	}
	if fields.Has(names[n-1]) || names[n-1] == "message" {
		return AttendResult{}, ErrAttendanceChallengeFailed
	}
	fields.Set(names[n-1], values[n-1])
	fields.Set("message", "每日签到，祝大家开心")
	_, err = d.Execute(ctx, NexusPHPRequest{Path: path + "?action=show", Method: http.MethodPost, Referer: path, SendOrigin: true, Params: fields})
	if err != nil {
		return AttendResult{}, err
	}
	check, err := d.Execute(ctx, NexusPHPRequest{Path: path})
	if err != nil {
		return AttendResult{}, err
	}
	if !u2Signed(check.Document) {
		return AttendResult{}, fmt.Errorf("%w: U2 尚未确认今日签到", ErrAttendanceChallengeFailed)
	}
	return AttendResult{Status: AttendSigned, Message: "U2 已确认今日签到"}, nil
}
