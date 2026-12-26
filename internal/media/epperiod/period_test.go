package epperiod

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/tmdb"
)

func TestPartRequiresUnambiguousMainSegment(t *testing.T) {
	for _, tc := range []struct {
		name   string
		labels []string
		part   string
		want   int
	}{
		{"两段前有先导片，按真实集号取下集", []string{"先导片", "第1期上", "第1期下"}, "#2", 3},
		{"中集不能推算成下集", []string{"第1期上", "第1期中", "第1期下"}, "#2", 2},
		{"下集还没上线，不能认成加更", []string{"第1期上", "第1期加更"}, "#2", 0},
		{"仅有下集时不能当成上集", []string{"第1期下"}, "#1", 0},
		{"上集缺失时不能假定下集序号", []string{"第1期中", "第1期下"}, "#2", 0},
		{"没有拆分的单期", []string{"第1期"}, "#1", 0},
		{"上集重名，无法选定", []string{"第1期上", "第1期上", "第1期下"}, "#1", 0},
		{"另有加更、会员版，保留正常的下集", []string{"第1期上", "第1期加更", "第1期会员版", "第1期下"}, "#2", 4},
		{"不能把会员版排成第三段", []string{"第1期上", "第1期下", "第1期会员版"}, "#3", 0},
		{"明确写加更时可以匹配", []string{"第1期上", "第1期加更"}, "加更", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var season tmdb.Season
			for i, label := range tc.labels {
				season.Episodes = append(season.Episodes, tmdb.Episode{Number: i + 1, Name: label})
			}
			ix := New(&season, []int{Reality})
			got, ok := ix.ByPart(1, tc.part)
			require.Equal(t, tc.want > 0, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}
