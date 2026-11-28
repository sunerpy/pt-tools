package hardlink

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// 各平台共用的部分：文件编号里的 inode 键、读不到链接数时 Missing 为 nil
func TestKeyOfAndMissing(t *testing.T) {
	assert.Equal(t, "fd01:2a", keyOf("fd01:2a:400:17f"))
	assert.Equal(t, "bad", keyOf("bad"))
	assert.Equal(t, "1a2b:3c", keyOf(fileIDFrom(0x1a2b, 0x3c, 9, 10)[:len("1a2b:3c")]+":9:a"))

	unknown := &Target{NlinkKnown: false, Known: []string{"/a"}}
	unknown.fillMissing()
	assert.Nil(t, unknown.Missing)
	assert.Zero(t, unknown.need())

	known := &Target{NlinkKnown: true, Nlink: 3, Known: []string{"/a"}, Extra: []Link{{Path: "/b"}}}
	known.fillMissing()
	if assert.NotNil(t, known.Missing) {
		assert.Equal(t, 1, *known.Missing)
	}
	over := &Target{NlinkKnown: true, Nlink: 1, Known: []string{"/a", "/b"}}
	over.fillMissing()
	assert.Equal(t, 0, *over.Missing, "链接数比已知的少（查找期间删了一个）时不算负数")
}
