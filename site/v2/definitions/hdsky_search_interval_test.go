package definitions

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// HDSky 限制两次打开种子列表或搜索要隔 60 秒：站点定义写 61 秒的搜索间隔，刷流两次读列表之间也按它等。
func TestHDSkySearchInterval(t *testing.T) {
	def, ok := v2.GetDefinitionRegistry().Get("hdsky")
	require.True(t, ok)
	assert.Equal(t, 61*time.Second, def.SearchInterval)
	require.NotNil(t, def.BrushList)
	assert.Equal(t, def.SearchInterval, def.BrushList.MinInterval)
}
