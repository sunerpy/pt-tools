//go:build linux

package hardlink

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// identify 读一个路径上的文件（不跟随软链接）：只认普通文件。
func identify(p string) (identity, error) {
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return identity{}, errors.New("文件已经不在了")
	}
	if err != nil {
		return identity{}, fmt.Errorf("读不到文件：%w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return identity{}, errors.New("是软链接，不查找")
	}
	if !info.Mode().IsRegular() {
		return identity{}, errors.New("不是普通文件，不查找")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return identity{}, errors.New("读不到文件的 inode")
	}
	dev, ino := uint64(st.Dev), uint64(st.Ino) //nolint:unconvert // 各架构的类型不同
	return identity{
		key: fmt.Sprintf("%x:%x", dev, ino), fileID: fileIDFrom(dev, ino, info.Size(), info.ModTime().UnixNano()),
		size: info.Size(), nlink: uint64(st.Nlink), nlinkKnown: true, dev: dev, //nolint:unconvert // 各架构的类型不同
	}, nil
}

// Find 在 roots（先用 NormalizeRoots 整理）里找 targets 里还差链接的文件的其他路径：不跟随软链接、不进别的设备上的目录，
// 先比大小再比 inode；每个目标凑齐链接数就不再找它，全部凑齐时提前结束。到了时限、上限或 ctx 取消时 Incomplete 为真。
// 找到的写进目标的 Extra（带所在的根），最后按链接数更新 Missing。
func Find(ctx context.Context, roots []string, targets Targets, opt Options) Result {
	res := Result{Problems: []Problem{}}
	defer func() {
		for _, t := range targets {
			t.fillMissing()
		}
	}()
	pending := 0
	devs := map[uint64]bool{}
	sizes := map[int64]bool{}
	for _, t := range targets {
		if t.need() > 0 {
			pending++
			devs[t.dev] = true
			sizes[t.Size] = true
		}
	}
	if pending == 0 {
		return res
	}
	budget := opt.Budget
	if budget <= 0 {
		budget = defaultBudget
	}
	maxFiles := opt.MaxFiles
	if maxFiles <= 0 {
		maxFiles = defaultMaxFiles
	}
	deadline := time.Now().Add(budget)
	progress := func(root string) {
		if opt.Progress != nil {
			opt.Progress(res.Scanned, root)
		}
	}
	for _, root := range roots {
		if pending == 0 || res.Incomplete {
			break
		}
		progress(root)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				res.Problems = append(res.Problems, Problem{Path: path, Reason: "读不到：" + err.Error()})
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if ctx.Err() != nil || time.Now().After(deadline) {
				res.Incomplete = true
				return filepath.SkipAll
			}
			if d.IsDir() {
				info, ierr := d.Info()
				if ierr != nil {
					return filepath.SkipDir
				}
				if st, ok := info.Sys().(*syscall.Stat_t); !ok || !devs[uint64(st.Dev)] { //nolint:unconvert // 各架构的类型不同
					// 别的设备（挂载点）上的目录不会有这些文件的硬链接
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			res.Scanned++
			if res.Scanned%progressEvery == 0 {
				progress(root)
			}
			if res.Scanned > maxFiles {
				res.Incomplete = true
				return filepath.SkipAll
			}
			info, ierr := d.Info()
			if ierr != nil || !sizes[info.Size()] {
				return nil
			}
			st, ok := info.Sys().(*syscall.Stat_t)
			if !ok {
				return nil
			}
			dev, ino := uint64(st.Dev), uint64(st.Ino) //nolint:unconvert // 各架构的类型不同
			t := targets[fmt.Sprintf("%x:%x", dev, ino)]
			if t == nil || t.need() == 0 || containsPath(t.Known, path) || hasLink(t.Extra, path) {
				return nil
			}
			if fileIDFrom(dev, ino, info.Size(), info.ModTime().UnixNano()) != t.FileID {
				return nil
			}
			t.Extra = append(t.Extra, Link{Path: path, Root: root})
			if t.need() == 0 {
				pending--
				if pending == 0 {
					return filepath.SkipAll
				}
			}
			return nil
		})
		if err != nil {
			res.Problems = append(res.Problems, Problem{Path: root, Reason: "查找失败：" + err.Error()})
		}
	}
	progress("")
	return res
}

func hasLink(list []Link, p string) bool {
	for _, l := range list {
		if l.Path == p {
			return true
		}
	}
	return false
}

// RemoveBeneath 在根目录 root 里删掉 path（root 里的绝对路径），前提是它还是文件编号为 expectFileID 的普通文件；删掉以后
// 由深到浅删掉变空的上级目录（不删 root 本身，也不删 stops 里的目录与它们的上级，例如嵌在 root 里的媒体库目录），返回删了几个目录。
//
// 从 root 的真实位置起逐级打开中间目录（不跟随软链接，任何一级是软链接或不是目录就拒绝），在最后一级的目录里核对文件编号再删：
// 中间目录被换成软链接时删不到 root 外面的文件或目录。空目录用父目录的句柄按名字删（AT_REMOVEDIR 只删空目录，被换成软链接时报错、停下）。
// 残余：同一个目录里在核对与删除之间被换了名字，POSIX 没有「按 inode 删」——换进来的也只能是这个目录里的文件。
func RemoveBeneath(root, path, expectFileID string, stops ...string) (int, error) {
	if expectFileID == "" {
		return 0, fmt.Errorf("%w：没有预期的文件编号", ErrChanged)
	}
	realRoot, err := filepath.EvalSymlinks(filepath.Clean(root))
	if err != nil {
		return 0, fmt.Errorf("%w：读不到根目录 %s", ErrOutside, root)
	}
	rel, err := filepath.Rel(realRoot, filepath.Clean(path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return 0, fmt.Errorf("%w：%s 不在 %s 里", ErrOutside, path, realRoot)
	}
	comps := strings.Split(rel, string(filepath.Separator))
	rootFD, err := unix.Open(realRoot, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0, fmt.Errorf("%w：打不开根目录 %s：%v", ErrOutside, realRoot, err)
	}
	fds := []int{rootFD}
	defer func() {
		for _, fd := range fds {
			_ = unix.Close(fd)
		}
	}()
	for _, c := range comps[:len(comps)-1] {
		fd, oerr := unix.Openat(fds[len(fds)-1], c, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if errors.Is(oerr, unix.ENOENT) {
			return 0, os.ErrNotExist
		}
		if oerr != nil {
			return 0, fmt.Errorf("%w：%s 里的「%s」不是目录或是软链接", ErrOutside, path, c)
		}
		fds = append(fds, fd)
	}
	dir, base := fds[len(fds)-1], comps[len(comps)-1]
	var st unix.Stat_t
	if err := unix.Fstatat(dir, base, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return 0, os.ErrNotExist
		}
		return 0, fmt.Errorf("读不到 %s：%w", path, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return 0, fmt.Errorf("%w：%s 不是普通文件", ErrChanged, path)
	}
	if fileIDFrom(uint64(st.Dev), uint64(st.Ino), st.Size, st.Mtim.Nano()) != expectFileID { //nolint:unconvert // 各架构的类型不同
		return 0, fmt.Errorf("%w：%s", ErrChanged, path)
	}
	if err := unix.Unlinkat(dir, base, 0); err != nil {
		return 0, fmt.Errorf("删除 %s 失败：%w", path, err)
	}
	stop := map[string]bool{}
	for _, d := range stops {
		stop[canonDir(d)] = true
	}
	removed := 0
	for i := len(comps) - 2; i >= 0; i-- {
		if stop[filepath.Join(append([]string{realRoot}, comps[:i+1]...)...)] {
			break
		}
		if unix.Unlinkat(fds[i], comps[i], unix.AT_REMOVEDIR) != nil {
			break
		}
		removed++
	}
	return removed, nil
}

// canonDir 是目录的真实位置（解开软链接），解不开时用 Clean 的结果。
func canonDir(d string) string {
	d = filepath.Clean(d)
	if real, err := filepath.EvalSymlinks(d); err == nil {
		return real
	}
	return d
}

// MountProblems 读这个进程看到的挂载（/proc/self/mountinfo），找出根目录里同一块盘的重复挂载：两个根其实是同一处目录的两个名字，
// 或者根里挂着同一块盘上别处的目录（bind mount）。这时同一个文件会有两个路径、按路径比较认不出来，调用方不该删其他位置的链接。
// 读不到挂载表时不报问题（查不了就按没有重复挂载算，和以前一样）。
func MountProblems(roots []string) []Problem {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	defer f.Close()
	return mountAliases(parseMountInfo(f), roots)
}
