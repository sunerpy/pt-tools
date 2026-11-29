package hardlink

import (
	"bufio"
	"fmt"
	"io"
	"path"
	"strings"
)

// mountEntry 是挂载表（mountinfo）里的一行：设备（major:minor）、被挂载的是文件系统里的哪个目录、挂在哪里。
type mountEntry struct {
	dev   string
	root  string
	point string
}

// parseMountInfo 读 /proc/self/mountinfo 的格式（见 proc(5)）：第 3 列设备、第 4 列文件系统里的目录、第 5 列挂载点。
func parseMountInfo(r io.Reader) []mountEntry {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var out []mountEntry
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 5 {
			continue
		}
		out = append(out, mountEntry{dev: f[2], root: unescapeMount(f[3]), point: unescapeMount(f[4])})
	}
	return out
}

// unescapeMount 解开挂载表里的八进制转义（空格是 \040、反斜杠是 \134 等）。
func unescapeMount(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) && isOctal(s[i+1:i+4]) {
			b.WriteByte((s[i+1]-'0')<<6 | (s[i+2]-'0')<<3 | (s[i+3] - '0'))
			i += 3
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isOctal(s string) bool {
	if len(s) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if s[i] < '0' || s[i] > '7' {
			return false
		}
	}
	return true
}

// lexWithin 按字面报告 p 是不是 base 本身或在 base 里面（两者都是 Clean 过的绝对路径）。
func lexWithin(base, p string) bool {
	return base == "/" || p == base || strings.HasPrefix(p, base+"/")
}

// ownerOf 是包含 p 的挂载：挂载点最长的那个（同一个挂载点挂了几次时以后挂的为准）。
func ownerOf(mounts []mountEntry, p string) (mountEntry, bool) {
	best := -1
	for i, m := range mounts {
		if lexWithin(m.point, p) && (best < 0 || len(m.point) >= len(mounts[best].point)) {
			best = i
		}
	}
	if best < 0 {
		return mountEntry{}, false
	}
	return mounts[best], true
}

// fsPath 是 p 在挂载 m 所在的文件系统里的位置。
func fsPath(m mountEntry, p string) string {
	rel := strings.TrimPrefix(p, m.point)
	if m.point == "/" {
		rel = p
	}
	return path.Join(m.root, rel)
}

// mountAliases 找出根目录（已经整理过，互不包含）里同一块盘的重复挂载：
//   - 两个根在同一块盘上是包含关系（例如 /data 与 /media 分别挂的是盘上的 /mnt/data 与 /mnt/data/media），路径上却不是；
//   - 根里面有同一块盘上的挂载，挂进来的不是它在这个位置本来的目录、而是某个根在盘上的区域里的别处（把别处的目录 bind mount 进来）；
//     挂进来的目录不在任何根的区域里（例如 unRAID 把另一个共享挂在 /data/downloads）时，没有文件有两个路径，不算。
func mountAliases(mounts []mountEntry, roots []string) []Problem {
	type loc struct {
		owner mountEntry
		fs    string
		ok    bool
	}
	roots = append([]string(nil), roots...)
	locs := make([]loc, len(roots))
	for i, r := range roots {
		r = path.Clean(r)
		roots[i] = r
		if m, ok := ownerOf(mounts, r); ok {
			locs[i] = loc{owner: m, fs: fsPath(m, r), ok: true}
		}
	}
	var out []Problem
	for i := range roots {
		for j := i + 1; j < len(roots); j++ {
			a, b := locs[i], locs[j]
			if !a.ok || !b.ok || a.owner.dev != b.owner.dev {
				continue
			}
			if (lexWithin(a.fs, b.fs) || lexWithin(b.fs, a.fs)) && !lexWithin(roots[i], roots[j]) && !lexWithin(roots[j], roots[i]) {
				out = append(out, Problem{Path: roots[j], Reason: fmt.Sprintf("和 %s 是同一块盘上的同一处目录（重复挂载）", roots[i])})
			}
		}
	}
	// 根在盘上的区域：嵌套挂载挂进来的目录也在某个根的区域里时，同一个文件才有两个路径
	reachable := func(dev, fs string) bool {
		for _, l := range locs {
			if l.ok && l.owner.dev == dev && (lexWithin(l.fs, fs) || lexWithin(fs, l.fs)) {
				return true
			}
		}
		return false
	}
	for i, r := range roots {
		if !locs[i].ok {
			continue
		}
		for _, m := range mounts {
			if m.dev != locs[i].owner.dev || m.point == r || !lexWithin(r, m.point) {
				continue
			}
			if want := fsPath(locs[i].owner, m.point); m.root != want && reachable(m.dev, m.root) {
				out = append(out, Problem{Path: m.point, Reason: fmt.Sprintf("在 %s 里，挂的是同一块盘上的 %s（重复挂载）", r, m.root)})
			}
		}
	}
	return out
}
