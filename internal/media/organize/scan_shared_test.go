package organize

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// 定期扫描按 info hash 排队：Transmission 的任务编号是会话里的数字，整理按 hash 找种子，按编号排的话永远找不到。
func TestScanQueuesByInfoHash(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	set := e.settings(SettingsInput{ScanEnabled: true, MinVideoMB: 1})
	e.oppenheimer()
	e.dl.mu.Lock()
	e.dl.hashOnly = true
	tr := e.dl.torrents[oppHash]
	tr.ID = "7"
	e.dl.torrents[oppHash] = tr
	e.dl.mu.Unlock()

	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain())
	assert.Equal(t, int64(1), e.historyCount(oppHash), "按 hash 找到了种子、整理了")
	e.svc.scan(e.ctx, set)
	assert.Zero(t, e.drain(), "有整理记录的不再扫")
}

// 扫描排上的种子整理出错（还没写记录）时按 info hash 退避：退避期内扫描不再排它（任务编号和 hash 不一样时也认得出）。
func TestScanBacksOffByInfoHash(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	set := e.settings(SettingsInput{ScanEnabled: true, MinVideoMB: 1})
	e.oppenheimer()
	setGetErr := func(err error) {
		e.dl.mu.Lock()
		e.dl.getErr = err
		e.dl.mu.Unlock()
	}
	e.dl.mu.Lock()
	e.dl.hashOnly = true
	tr := e.dl.torrents[oppHash]
	tr.ID = "7"
	e.dl.torrents[oppHash] = tr
	e.dl.mu.Unlock()

	e.svc.scan(e.ctx, set)
	setGetErr(errors.New("连不上"))
	assert.Equal(t, 1, e.drain())
	assert.Zero(t, e.historyCount(oppHash), "没整理")
	setGetErr(nil)

	e.svc.scan(e.ctx, set)
	assert.Zero(t, e.drain(), "退避期内不排")
	e.advance(25 * time.Minute)
	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain(), "退避过了再试")
	assert.Equal(t, int64(1), e.historyCount(oppHash))
}

// 和整理过的种子共用同一份数据的（辅种）不再排：它没有自己的整理记录，每一轮都会被排一次空跑。
// 同一份数据的几个种子都还没整理时，这一轮只排一个。
func TestScanSkipsTorrentSharingOrganizedData(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	set := e.settings(SettingsInput{ScanEnabled: true, MinVideoMB: 1})
	e.oppenheimer()
	cross := "cccccccccccccccccccccccccccccccccccccccc"
	e.dl.mu.Lock()
	tr := e.dl.torrents[oppHash]
	tr.ID, tr.InfoHash = cross, cross
	e.dl.torrents[cross] = tr
	e.dl.files[cross] = e.dl.files[oppHash]
	e.dl.mu.Unlock()

	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain(), "同一份数据这一轮只排一个")
	assert.Equal(t, int64(1), e.historyCount(oppHash)+e.historyCount(cross))
	e.svc.scan(e.ctx, set)
	assert.Zero(t, e.drain(), "那份数据整理过了：共用它的种子不再排")
	e.svc.scan(e.ctx, set)
	assert.Zero(t, e.drain())

	// 数据不一样（别的位置）的照常排
	e.lastOfUs()
	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain())
}
