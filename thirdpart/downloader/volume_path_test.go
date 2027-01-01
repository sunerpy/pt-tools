package downloader

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidVolumePath(t *testing.T) {
	for _, path := range []string{"/", "/data", "/data/tv/", "/刷流 1/A+B&#", `D:\`, "d:/data", `d:\TV/prog\`, `\\nas\media`, `\\nas\media\pt\`} {
		assert.True(t, ValidVolumePath(path), "%q", path)
	}
	for _, path := range []string{
		"", "  ", " /a", "/a ", "/a\nxyz", "/a\x00b", "/a\x7fb", "foo", ".", "../foo",
		"/../disk", "/disk/./x", "/disk/..", "/disk//x", "/disk//", "//data", `/a\b`,
		"A:", `d:relative`, `3:\data`, `d:\\path`, `D:\a/../b`, `D:\.. \b`, `D:\a\.\b`, `\\srv`, `\\srv\`, `\\?\D:\test`, `\\.\UNC\nas\media`, `\\srv\\share`,
	} {
		assert.False(t, ValidVolumePath(path), "%q", path)
	}
}
