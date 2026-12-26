package meta

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExplicitComplete(t *testing.T) {
	for _, title := range []string{"Show.S01.Complete", "Show.S01-S03", "剧名 第1季 全12集", "剧名 12集全"} {
		assert.True(t, ExplicitComplete(title, ""), title)
	}
	assert.True(t, ExplicitComplete("Show.S01", "第一季 全 12 集"))
	for _, title := range []string{"", "Show.1080p", "Show.S01.2160p", "Show.S01E02", "Show.S01.Incomplete", "剧名 第一季"} {
		assert.False(t, ExplicitComplete(title, ""), title)
	}
}
