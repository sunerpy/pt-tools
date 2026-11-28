package hardlink

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// 挂载表的一行：设备、文件系统里的目录、挂载点；八进制转义（空格）解开。
func TestParseMountInfo(t *testing.T) {
	got := parseMountInfo(strings.NewReader(`22 1 0:21 / / rw,relatime - overlay overlay rw
36 22 8:1 /mnt/user/data /data rw,relatime - ext4 /dev/sda1 rw
37 22 8:1 /mnt/user/data/My\040Media /media rw,relatime - ext4 /dev/sda1 rw
bad line
`))
	assert.Equal(t, []mountEntry{
		{dev: "0:21", root: "/", point: "/"},
		{dev: "8:1", root: "/mnt/user/data", point: "/data"},
		{dev: "8:1", root: "/mnt/user/data/My Media", point: "/media"},
	}, got)
	assert.Equal(t, `a\b`, unescapeMount(`a\134b`))
	assert.Equal(t, `a\9`, unescapeMount(`a\9`), "不是八进制的原样留着")
}

// 同一块盘的重复挂载：两个根其实是同一处目录、根里挂着同一块盘上别处的目录；不同的盘、各挂各的目录都不算。
func TestMountAliases(t *testing.T) {
	mounts := []mountEntry{
		{dev: "0:21", root: "/", point: "/"},
		{dev: "8:1", root: "/mnt/user/data", point: "/data"},
		{dev: "8:1", root: "/mnt/user/data/media", point: "/media"},
		{dev: "8:1", root: "/mnt/user/data/downloads/complete", point: "/data/watch/complete"},
		{dev: "8:1", root: "/mnt/user/data/tv", point: "/data/tv"},
		{dev: "8:2", root: "/", point: "/data/other"},
		{dev: "8:3", root: "/movies", point: "/movies"},
	}
	assert.Equal(t, []Problem{
		{Path: "/media", Reason: "和 /data 是同一块盘上的同一处目录（重复挂载）"},
		{Path: "/data/watch/complete", Reason: "在 /data 里，挂的是同一块盘上的 /mnt/user/data/downloads/complete（重复挂载）"},
	}, mountAliases(mounts, []string{"/data", "/media", "/movies"}))
	assert.Empty(t, mountAliases(mounts, []string{"/data/tv", "/movies", "/config"}), "/data/tv 就是它本来的位置；别的盘不算")
	// unRAID：同一个 shfs 上两个共享，一个挂在另一个里面：挂进来的不在任何根的区域里，不算
	unraid := []mountEntry{
		{dev: "0:21", root: "/", point: "/"},
		{dev: "0:45", root: "/data", point: "/data"},
		{dev: "0:45", root: "/downloads", point: "/data/downloads"},
	}
	assert.Empty(t, mountAliases(unraid, []string{"/data"}))
	assert.Empty(t, mountAliases(nil, []string{"/data"}), "读不到挂载表")
}
