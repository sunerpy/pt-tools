//go:build linux

package hardlink

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/transfer"
)

// write 建一个 n 字节的文件（父目录不在时建好）。
func write(t *testing.T, p string, n int) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, make([]byte, n), 0o644))
}

func link(t *testing.T, src, dst string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0o755))
	require.NoError(t, os.Link(src, dst))
}

func fileID(t *testing.T, p string) string {
	t.Helper()
	id, err := transfer.FileID(p)
	require.NoError(t, err)
	return id
}

// 文件编号的格式与 transfer.FileID 一样（删的时候用它核对整理记录里的编号）
func TestFileIDMatchesTransfer(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.mkv")
	write(t, p, 10)
	id, err := identify(p)
	require.NoError(t, err)
	assert.Equal(t, fileID(t, p), id.fileID)
	assert.Equal(t, keyOf(id.fileID), id.key)
	assert.True(t, id.nlinkKnown)
}

// Inspect：同一个 inode 的路径合成一个目标；预期编号对不上的、软链接、不在的、不是文件的不收
func TestInspect(t *testing.T) {
	dir := t.TempDir()
	dl, lib := filepath.Join(dir, "dl", "e01.mkv"), filepath.Join(dir, "lib", "Show", "S01E01.mkv")
	write(t, dl, 100)
	link(t, dl, lib)
	other := filepath.Join(dir, "dl", "e02.mkv")
	write(t, other, 50)
	sym := filepath.Join(dir, "lib", "sym.mkv")
	require.NoError(t, os.Symlink(other, sym))

	targets, problems := Inspect([]Source{
		{Kind: SourceTorrent, Path: dl, DownloaderID: 1, Hash: "h"},
		{Kind: SourceRecord, RecordID: 7, Path: lib, ExpectFileID: fileID(t, lib)},
		{Kind: SourceRecord, RecordID: 8, Path: other, ExpectFileID: "1:2:3:4"},
		{Kind: SourceRecord, RecordID: 9, Path: sym},
		{Kind: SourceRecord, RecordID: 10, Path: filepath.Join(dir, "gone.mkv")},
		{Kind: SourceRecord, RecordID: 11, Path: filepath.Join(dir, "dl")},
		{Kind: SourceRecord, RecordID: 12, Path: "relative.mkv"},
	})
	require.Len(t, targets, 1)
	tg := targets.Sorted()[0]
	assert.Equal(t, int64(100), tg.Size)
	assert.Equal(t, uint64(2), tg.Nlink)
	assert.Len(t, tg.Sources, 2)
	assert.Equal(t, []string{dl, lib}, tg.Known)
	require.NotNil(t, tg.Missing)
	assert.Equal(t, 0, *tg.Missing)
	reasons := map[string]string{}
	for _, p := range problems {
		reasons[filepath.Base(p.Path)] = p.Reason
	}
	assert.Contains(t, reasons["e02.mkv"], "换成了别的")
	assert.Contains(t, reasons["sym.mkv"], "软链接")
	assert.Contains(t, reasons["gone.mkv"], "不在了")
	assert.Contains(t, reasons["dl"], "不是普通文件")
	assert.Contains(t, reasons["relative.mkv"], "绝对路径")
}

// NormalizeRoots：去重、去掉被包含的、解开软链接、看不到的记成问题
func TestNormalizeRoots(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "a", "b")
	c := filepath.Join(dir, "c")
	require.NoError(t, os.MkdirAll(b, 0o755))
	require.NoError(t, os.MkdirAll(c, 0o755))
	alias := filepath.Join(dir, "alias")
	require.NoError(t, os.Symlink(c, alias))
	roots, problems := NormalizeRoots([]string{b, a, "", a + "/", alias, c, filepath.Join(dir, "nope"), "rel"})
	assert.Equal(t, []string{a, c}, roots)
	require.Len(t, problems, 2)
	assert.Equal(t, "", RootOf(roots, filepath.Join(dir, "x", "f")))
	assert.Equal(t, a, RootOf(roots, filepath.Join(b, "f")))
	assert.Equal(t, "", RootOf(roots, a), "根本身不算在根里")
}

// Find：找到别的根里的链接；不进软链接目录；凑齐就提前结束；找不到的算进 Missing
func TestFind(t *testing.T) {
	dir := t.TempDir()
	dlRoot, libRoot, otherRoot := filepath.Join(dir, "dl"), filepath.Join(dir, "lib"), filepath.Join(dir, "other")
	outside := filepath.Join(dir, "outside")
	src := filepath.Join(dlRoot, "show", "e01.mkv")
	write(t, src, 4096)
	lib := filepath.Join(libRoot, "Show", "S01E01.mkv")
	link(t, src, lib)
	extra := filepath.Join(otherRoot, "a", "copy.mkv")
	link(t, src, extra)
	hidden := filepath.Join(outside, "hidden.mkv")
	link(t, src, hidden)
	// 软链接目录里也有一个链接：不跟随，找不到
	require.NoError(t, os.Symlink(outside, filepath.Join(otherRoot, "b-link")))
	// 同样大小、不同 inode 的文件不算
	write(t, filepath.Join(otherRoot, "same-size.mkv"), 4096)
	// 很多不相干的文件放在最后一个根里（根按路径排序）：凑齐以后不再看它们
	lastRoot := filepath.Join(dir, "zzz")
	for i := range 300 {
		write(t, filepath.Join(lastRoot, fmt.Sprintf("f%03d.bin", i)), 10)
	}

	targets, problems := Inspect([]Source{
		{Kind: SourceTorrent, Path: src},
		{Kind: SourceRecord, Path: lib, ExpectFileID: fileID(t, lib)},
	})
	require.Empty(t, problems)
	roots, rp := NormalizeRoots([]string{dlRoot, libRoot, otherRoot})
	require.Empty(t, rp)
	res := Find(context.Background(), roots, targets, Options{})
	tg := targets.Sorted()[0]
	assert.Equal(t, uint64(4), tg.Nlink)
	assert.Equal(t, []Link{{Path: extra, Root: otherRoot}}, tg.Extra)
	require.NotNil(t, tg.Missing)
	assert.Equal(t, 1, *tg.Missing, "outside 里那个看不到")
	assert.False(t, res.Incomplete)
	assert.False(t, res.Unsupported)

	// 看不到的那个也在根里时：找到它就凑齐了，后面的 300 个文件不用看
	targets, _ = Inspect([]Source{{Kind: SourceTorrent, Path: src}})
	roots, _ = NormalizeRoots([]string{lastRoot, otherRoot, outside, libRoot})
	res = Find(context.Background(), roots, targets, Options{})
	tg = targets.Sorted()[0]
	assert.Len(t, tg.Extra, 3)
	assert.Equal(t, 0, *tg.Missing)
	assert.Less(t, res.Scanned, 300, "凑齐以后提前结束")

	// 上限：看不完时 Incomplete
	targets, _ = Inspect([]Source{{Kind: SourceTorrent, Path: src}})
	res = Find(context.Background(), []string{lastRoot}, targets, Options{MaxFiles: 1})
	assert.True(t, res.Incomplete)
	// 取消
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	targets, _ = Inspect([]Source{{Kind: SourceTorrent, Path: src}})
	res = Find(ctx, []string{otherRoot}, targets, Options{})
	assert.True(t, res.Incomplete)

	// 都凑齐的不用找
	single := filepath.Join(dlRoot, "single.mkv")
	write(t, single, 7)
	targets, _ = Inspect([]Source{{Kind: SourceTorrent, Path: single}})
	calls := 0
	res = Find(context.Background(), []string{otherRoot}, targets, Options{Progress: func(int, string) { calls++ }})
	assert.Zero(t, res.Scanned)
	assert.Zero(t, calls)
	assert.Equal(t, 0, *targets.Sorted()[0].Missing)
}

// RemoveBeneath：核对编号后删，删到非空的上级目录为止，不删根；中间是软链接、最后是软链接、编号变了、根外的都不删
func TestRemoveBeneath(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	outside := filepath.Join(dir, "outside")
	f := filepath.Join(root, "a", "b", "c.mkv")
	write(t, f, 64)
	write(t, filepath.Join(root, "a", "keep.txt"), 1)
	id := fileID(t, f)

	n, err := RemoveBeneath(root, f, id)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "b 空了删掉，a 里还有 keep.txt")
	assert.NoFileExists(t, f)
	assert.NoDirExists(t, filepath.Join(root, "a", "b"))
	assert.DirExists(t, filepath.Join(root, "a"))

	// 删到根为止，根本身不删
	g := filepath.Join(root, "x", "y.mkv")
	write(t, g, 8)
	require.NoError(t, os.Remove(filepath.Join(root, "a", "keep.txt")))
	require.NoError(t, os.Remove(filepath.Join(root, "a")))
	n, err = RemoveBeneath(root, g, fileID(t, g))
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.DirExists(t, root)

	// 嵌在根里的媒体库目录（stops）变空了也不删，它的上级也不删
	lib := filepath.Join(root, "media", "tv")
	ep := filepath.Join(lib, "Show", "S01E01.mkv")
	write(t, ep, 8)
	n, err = RemoveBeneath(root, ep, fileID(t, ep), lib+"/")
	require.NoError(t, err)
	assert.Equal(t, 1, n, "只删 Show")
	assert.DirExists(t, lib)

	// 中间目录是软链接（指向根外、里面是同一个 inode 的文件）：不删
	target := filepath.Join(outside, "v.mkv")
	write(t, target, 32)
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "evil")))
	_, err = RemoveBeneath(root, filepath.Join(root, "evil", "v.mkv"), fileID(t, target))
	require.ErrorIs(t, err, ErrOutside)
	assert.FileExists(t, target)

	// 最后一段是软链接：不删
	sym := filepath.Join(root, "s.mkv")
	require.NoError(t, os.Symlink(target, sym))
	_, err = RemoveBeneath(root, sym, fileID(t, target))
	require.ErrorIs(t, err, ErrChanged)
	assert.FileExists(t, target)

	// 编号变了（换成了别的文件）：不删
	h := filepath.Join(root, "h.mkv")
	write(t, h, 16)
	old := fileID(t, h)
	require.NoError(t, os.Remove(h))
	write(t, h, 17)
	_, err = RemoveBeneath(root, h, old)
	require.ErrorIs(t, err, ErrChanged)
	assert.FileExists(t, h)

	// 根外、根本身、没有编号、不在了
	_, err = RemoveBeneath(root, target, fileID(t, target))
	require.ErrorIs(t, err, ErrOutside)
	_, err = RemoveBeneath(root, root, "x")
	require.ErrorIs(t, err, ErrOutside)
	_, err = RemoveBeneath(root, h, "")
	require.ErrorIs(t, err, ErrChanged)
	_, err = RemoveBeneath(root, filepath.Join(root, "none.mkv"), "1:2:3:4")
	require.True(t, errors.Is(err, os.ErrNotExist), err)
	_, err = RemoveBeneath(root, filepath.Join(root, "no-dir", "none.mkv"), "1:2:3:4")
	require.True(t, errors.Is(err, os.ErrNotExist), "上级目录不在了也是不在了：%v", err)

	// 根本身经软链接给出：按真实位置删
	alias := filepath.Join(dir, "alias")
	require.NoError(t, os.Symlink(root, alias))
	k := filepath.Join(root, "k.mkv")
	write(t, k, 5)
	_, err = RemoveBeneath(alias, k, fileID(t, k))
	require.NoError(t, err)
	assert.NoFileExists(t, k)
}
