package nas_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/health"
	"github.com/sunerpy/pt-tools/internal/nas"
)

// #992：飞牛的 ZFS raidz1 存储空间成员都在线时，体检的 NAS 一项是通过（以前判成降级、体检报失败）；真有一块盘打不开时
// 照旧报存储池不健康。
func TestFnOSZFSPoolInHealthCheck(t *testing.T) {
	for _, c := range []struct {
		name           string
		missing        bool
		status, detail string
	}{
		{"成员都在线", false, health.StatusOK, "1 个存储池都健康"},
		{"一块盘开机时就不在", true, health.StatusFail, "存储池不健康：/vol2（降级）"},
	} {
		t.Run(c.name, func(t *testing.T) {
			snap := nas.CollectFakeFnOS(t, nas.FnosZFSGeneralBody, nas.FnosZFSStateBody(c.missing))
			now := snap.At
			st := nas.Status{ID: "7", Name: "飞牛", Kind: nas.KindFnOS, Enabled: true, State: nas.StateOK, LastOKAt: &now, Snapshot: snap}
			items := health.NAS(func() []nas.Status { return []nas.Status{st} }, func() time.Time { return now }).Run(context.Background())
			require.Len(t, items, 1)
			assert.Equal(t, c.status, items[0].Status)
			assert.Contains(t, items[0].Detail, c.detail)
		})
	}
}
