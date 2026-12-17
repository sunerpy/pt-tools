package taskrecord

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAutoRun_RecordAndCopy(t *testing.T) {
	prev := LastAutoRun()
	t.Cleanup(func() { SetLastAutoRun(prev) })
	SetLastAutoRun(nil)
	assert.Nil(t, LastAutoRun(), "这次启动以来还没跑过")

	at := time.Date(2026, 12, 4, 15, 37, 0, 0, time.Local)
	rep := &Report{
		Active: Counts{Unpushed: 452}, Archive: Counts{Unpushed: 584, Gone: 724},
		Kept: map[Reason]int{ReasonInDownloader: 159}, DownloaderErrors: []DownloaderError{{Name: "qb"}},
	}
	SetLastAutoRun(AutoRunOf(at, 30, rep, nil))
	got := LastAutoRun()
	require.NotNil(t, got)
	assert.Equal(t, AutoRun{
		At: at, OlderThanDays: 30, Active: Counts{Unpushed: 452}, Archive: Counts{Unpushed: 584, Gone: 724},
		Deleted: 1760, KeptTotal: 159, DownloaderErrors: 1,
		Kept: []KeptCount{{Reason: ReasonInDownloader, Text: ReasonInDownloader.Text(), Count: 159}},
	}, *got)

	got.Deleted = 0
	got.Kept[0].Count = 0
	assert.Equal(t, 1760, LastAutoRun().Deleted, "拿到的是拷贝，改它不影响记下的")
	assert.Equal(t, 159, LastAutoRun().Kept[0].Count)

	SetLastAutoRun(AutoRunOf(at, 30, nil, errors.New("读取任务记录失败")))
	assert.Equal(t, "读取任务记录失败", LastAutoRun().Error)
	assert.Zero(t, LastAutoRun().Deleted)
	assert.NotNil(t, LastAutoRun().Kept, "JSON 里是 []，不是 null")
}
