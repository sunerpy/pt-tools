package scheduler

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

func TestBrushMonitorPathSpace(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		r := newBrushRig(t)
		task := r.task(t, func(bt *models.BrushTask) { bt.PathSpace = enabled; bt.SavePath = "/medias/brush" })
		r.addItem(t, "7", nil)
		_, err := r.mon.RunTask(t.Context(), task.ID)
		require.NoError(t, err)
		require.Len(t, r.pushes, 1)
		req := r.pushes[0]
		assert.Equal(t, enabled, req.PathSpace)
		assert.Equal(t, task.SavePath, req.SavePath)
		assert.True(t, req.KeepDiskHeadroom)
	}
}
