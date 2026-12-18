package assistant

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestModelSchemaStrictCompat 覆盖严格 OpenAI 兼容服务（LM Studio 等）对工具 schema 的要求：
// 每个工具的 parameters 都必须带 type:"object" 与 properties（无参工具也要有空的 properties:{}）。
func TestModelSchemaStrictCompat(t *testing.T) {
	tests := []struct {
		name        string
		in          any
		wantType    string
		wantProps   map[string]any
		wantReqGone bool
	}{
		{
			name:      "无参工具空 schema",
			in:        struct{}{},
			wantType:  "object",
			wantProps: map[string]any{},
		},
		{
			name:      "无参工具有 type 缺 properties",
			in:        map[string]any{"type": "object"},
			wantType:  "object",
			wantProps: map[string]any{},
		},
		{
			name: "带参工具保持原样",
			in: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"limit": map[string]any{"type": "integer"},
				},
				"required": []any{"limit"},
			},
			wantType:  "object",
			wantProps: map[string]any{"limit": map[string]any{"type": "integer"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := modelSchema(tt.in, false)
			require.NoError(t, err)
			assert.Equal(t, tt.wantType, got["type"])
			props, ok := got["properties"].(map[string]any)
			require.True(t, ok, "properties 必须是对象")
			assert.Equal(t, tt.wantProps, props)
		})
	}
}

// TestModelSchemaWriteStillDropsConfirm 确认补字段后，写工具去掉 confirm 的原有逻辑不受影响。
func TestModelSchemaWriteStillDropsConfirm(t *testing.T) {
	in := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"confirm": map[string]any{"type": "boolean"},
			"id":      map[string]any{"type": "string"},
		},
		"required": []any{"confirm", "id"},
	}
	got, err := modelSchema(in, true)
	require.NoError(t, err)
	props, ok := got["properties"].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, props, "confirm")
	assert.Contains(t, props, "id")
	req, ok := got["required"].([]any)
	require.True(t, ok)
	assert.Equal(t, []any{"id"}, req)
}
