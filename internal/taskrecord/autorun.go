package taskrecord

import (
	"slices"
	"sync/atomic"
	"time"
)

// AutoRun 是最近一次自动清理（随归档定时跑的那一轮）的结果。只放在内存里：程序启动时那一轮就会写上，
// 网页「清理记录」里据此写明上次什么时候清了多少。
type AutoRun struct {
	At            time.Time `json:"at"`
	OlderThanDays int       `json:"older_than_days"`
	Active        Counts    `json:"active"`
	Archive       Counts    `json:"archive"`
	Deleted       int       `json:"deleted"`
	KeptTotal     int       `json:"kept_total"`
	// Kept 是留着的条数按原因（顺序同 Reasons）
	Kept []KeptCount `json:"kept"`
	// DownloaderErrors 是读不出种子列表的下载器台数：有它们时已推送的记录那一轮都留着
	DownloaderErrors int `json:"downloader_errors"`
	// Error 是这一轮没跑完的原因（读库出错等）；空串是跑完了
	Error string `json:"error,omitempty"`
}

var lastAuto atomic.Pointer[AutoRun]

// SetLastAutoRun 记下最近一次自动清理的结果（存一份拷贝）；nil 是清掉，测试还原时用。
func SetLastAutoRun(r *AutoRun) {
	if r == nil {
		lastAuto.Store(nil)
		return
	}
	c := *r
	c.Kept = slices.Clone(r.Kept)
	lastAuto.Store(&c)
}

// LastAutoRun 是最近一次自动清理的结果（一份拷贝）；这次启动以来还没跑过时为 nil。
func LastAutoRun() *AutoRun {
	p := lastAuto.Load()
	if p == nil {
		return nil
	}
	c := *p
	c.Kept = slices.Clone(p.Kept)
	return &c
}

// AutoRunOf 把一次按天数清理的结果整理成 AutoRun；rep 为 nil（还没开始就出错）时只记时间与原因。
func AutoRunOf(at time.Time, days int, rep *Report, err error) *AutoRun {
	r := &AutoRun{At: at, OlderThanDays: days, Kept: []KeptCount{}}
	if rep != nil {
		r.Active, r.Archive = rep.Active, rep.Archive
		r.Deleted, r.KeptTotal, r.Kept = rep.Deleted(), rep.KeptTotal(), rep.KeptList()
		r.DownloaderErrors = len(rep.DownloaderErrors)
	}
	if err != nil {
		r.Error = err.Error()
	}
	return r
}
