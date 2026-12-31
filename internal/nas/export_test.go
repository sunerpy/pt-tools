package nas

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// 给 nas_test 包里接体检的测试用（体检在 internal/health，它引用 nas，nas 自己的测试引用它会循环）。
var (
	FnosZFSGeneralBody = fnosZFSGeneralBody
	FnosZFSStateBody   = fnosZFSStateBody
)

// CollectFakeFnOS 用假飞牛完整采集一次，stor.general 与 stor.state 的回应换成给的。
func CollectFakeFnOS(t *testing.T, general, state string) *Snapshot {
	t.Helper()
	fk := newFakeFnOS(t, false)
	s := fk.source(fnosSaved(t, fk))
	fk.set(fnosReqStorage, fnosFakeReply{body: general})
	fk.set(fnosReqStorState, fnosFakeReply{body: state})
	snap, err := s.Collect(fnosCtx(t), true)
	require.NoError(t, err)
	return snap
}
