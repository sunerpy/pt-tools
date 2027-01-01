package models

import "strings"

// VolumeGroupAt 按下载器路径整段匹配，以最长的已标注目录为准。
// 旧数据可能有两个等价路径（末尾斜杠、Windows 大小写），组名冲突时按未知卷处理。
func VolumeGroupAt(dirs []DownloaderDirectory, path string) string {
	longest := -1
	var group string
	for _, dir := range dirs {
		name := strings.TrimSpace(dir.VolumeGroup)
		if name == "" || strings.TrimSpace(dir.Path) == "" {
			continue
		}
		n, ok := matchPathPrefix(path, dir.Path)
		if !ok || n < longest {
			continue
		}
		if n == longest && group != name {
			group = ""
			continue
		}
		longest, group = n, name
	}
	return group
}
