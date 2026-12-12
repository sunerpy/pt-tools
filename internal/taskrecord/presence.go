package taskrecord

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/redact"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// acquireTimeout 是连上一台下载器最多等多久（已经连着的瞬时返回）。
const acquireTimeout = 10 * time.Second

// DownloaderError 是一台读不出种子列表的启用下载器。有它时已推送的记录这次都留着：种子可能就在这台下载器里。
type DownloaderError struct {
	ID    uint   `json:"id"`
	Name  string `json:"name"`
	Error string `json:"error"`
}

// Presence 是此刻各下载器里有哪些种子：启用的下载器里每个种子的 info hash 与任务编号（小写），以及停用的下载器。
type Presence struct {
	torrents      map[string]struct{}
	disabledIDs   map[uint]struct{}
	disabledNames map[string]struct{}
	errors        []DownloaderError
}

// NewPresence 建一份空的 Presence（没有下载器）。
func NewPresence() *Presence {
	return &Presence{
		torrents:      map[string]struct{}{},
		disabledIDs:   map[uint]struct{}{},
		disabledNames: map[string]struct{}{},
	}
}

// AddTorrent 记下启用的下载器里的一个种子。
func (p *Presence) AddTorrent(hash, id string) {
	for _, k := range []string{hash, id} {
		if k = strings.ToLower(strings.TrimSpace(k)); k != "" {
			p.torrents[k] = struct{}{}
		}
	}
}

// AddDisabled 记下一台停用的下载器：推到它的记录没法确认种子还在不在，留着。
func (p *Presence) AddDisabled(id uint, name string) {
	if id != 0 {
		p.disabledIDs[id] = struct{}{}
	}
	if name != "" {
		p.disabledNames[name] = struct{}{}
	}
}

// AddError 记下一台读不出种子列表的启用下载器（错误信息遮掉凭证）。
func (p *Presence) AddError(id uint, name string, err error) {
	msg := "未知错误"
	if err != nil {
		msg = redact.Secrets(err.Error())
	}
	p.errors = append(p.errors, DownloaderError{ID: id, Name: name, Error: msg})
}

// Errors 是读不出种子列表的下载器。
func (p *Presence) Errors() []DownloaderError { return p.errors }

// has 报告 keys 里有没有一个是下载器里种子的 info hash 或任务编号。
func (p *Presence) has(keys ...string) bool {
	for _, k := range keys {
		if k = strings.ToLower(strings.TrimSpace(k)); k == "" {
			continue
		}
		if _, ok := p.torrents[k]; ok {
			return true
		}
	}
	return false
}

// disabled 报告记录推到的下载器停用了（有编号按编号认，旧记录没有编号时按名字）。
func (p *Presence) disabled(id *uint, name string) bool {
	if id != nil && *id != 0 {
		_, ok := p.disabledIDs[*id]
		return ok
	}
	if name == "" {
		return false
	}
	_, ok := p.disabledNames[name]
	return ok
}

// PresenceFunc 读出此刻的 Presence。返回错误、或者 Presence 里有读不出的下载器时，已推送的记录都按「没法确认」留着。
type PresenceFunc func(ctx context.Context) (*Presence, error)

// Downloaders 按名字取下载器实例（*downloader.DownloaderManager）。
type Downloaders interface {
	GetDownloaderContext(ctx context.Context, name string) (downloader.Downloader, error)
}

// DownloaderPresence 按下载器设置读 Presence：停用的只记下来，启用的逐台读全部种子。dls 为 nil 时（下载器管理器还没初始化）报错。
func DownloaderPresence(db *gorm.DB, dls Downloaders) PresenceFunc {
	return func(ctx context.Context) (*Presence, error) {
		if dls == nil {
			return nil, errors.New("下载器管理器还没初始化")
		}
		var settings []models.DownloaderSetting
		if err := db.WithContext(ctx).Select("id", "name", "enabled").Order("id").Find(&settings).Error; err != nil {
			return nil, fmt.Errorf("读取下载器设置失败: %w", err)
		}
		p := NewPresence()
		for _, s := range settings {
			if !s.Enabled {
				p.AddDisabled(s.ID, s.Name)
				continue
			}
			acquireCtx, cancel := context.WithTimeout(ctx, acquireTimeout)
			dl, err := dls.GetDownloaderContext(acquireCtx, s.Name)
			cancel()
			if err != nil {
				p.AddError(s.ID, s.Name, err)
				continue
			}
			torrents, err := dl.GetAllTorrents()
			if err != nil {
				p.AddError(s.ID, s.Name, err)
				continue
			}
			for _, t := range torrents {
				p.AddTorrent(t.InfoHash, t.ID)
			}
		}
		return p, nil
	}
}
