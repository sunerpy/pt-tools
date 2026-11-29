//go:build !linux

package hardlink

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/sunerpy/pt-tools/internal/media/transfer"
)

// identify 读一个路径上的文件（不跟随软链接）：只认普通文件。这个系统上读不到链接数（NlinkKnown 为假），
// 身份用 transfer.FileID（Windows 是卷序列号、文件索引、大小与修改时间）。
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
	id, err := transfer.FileID(p)
	if err != nil {
		return identity{}, fmt.Errorf("读不到文件编号：%w", err)
	}
	return identity{key: keyOf(id), fileID: id, size: info.Size()}, nil
}

// Find 在这个系统上不查找（读不到链接数）：Unsupported 为真，各目标的 Missing 为 nil（不知道）。
func Find(_ context.Context, _ []string, targets Targets, _ Options) Result {
	for _, t := range targets {
		t.fillMissing()
	}
	return Result{Unsupported: true, Problems: []Problem{}}
}

// RemoveBeneath 在这个系统上不提供（没有不跟随软链接的按目录删除）；Find 不会找到其他链接，调用方不会走到这里。
func RemoveBeneath(_, _, _ string, _ ...string) (int, error) {
	return 0, ErrUnsupported
}

// MountProblems 在这个系统上不读挂载表（也不查找其他链接）。
func MountProblems(_ []string) []Problem { return nil }
