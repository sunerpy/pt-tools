package utils

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveDownloadBase(t *testing.T) {
	home := t.TempDir()
	base, err := ResolveDownloadBase(home, ".pt-tools", "downloads")
	require.NoError(t, err)
	require.DirExists(t, base)
}

func TestCheckDirectory(t *testing.T) {
	dir := t.TempDir()
	exists, empty, err := CheckDirectory(dir)
	require.NoError(t, err)
	require.True(t, exists)
	require.True(t, empty)
	f := filepath.Join(dir, "a.torrent")
	require.NoError(t, os.WriteFile(f, []byte("x"), 0o644))
	exists2, empty2, err := CheckDirectory(dir)
	require.NoError(t, err)
	require.True(t, exists2)
	require.False(t, empty2)
}

func TestCheckDirectory_OnFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	require.NoError(t, os.WriteFile(p, []byte("x"), 0o644))
	exists, empty, err := CheckDirectory(p)
	require.Error(t, err)
	require.False(t, exists)
	require.False(t, empty)
}

func TestDirectoryExists_OnFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	require.NoError(t, os.WriteFile(p, []byte("x"), 0o644))
	ok, err := DirectoryExists(p)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestDirectoryHelpers(t *testing.T) {
	dir := t.TempDir()
	exists, empty, err := CheckDirectory(dir)
	require.NoError(t, err)
	require.True(t, exists)
	require.True(t, empty)
	f := filepath.Join(dir, "a.txt")
	require.NoError(t, os.WriteFile(f, []byte("x"), 0o644))
	exists, empty, err = CheckDirectory(dir)
	require.NoError(t, err)
	require.True(t, exists)
	require.False(t, empty)
	ok, err := DirectoryExists(dir)
	require.NoError(t, err)
	require.True(t, ok)
	isEmpty, err := IsDirectoryEmpty(dir)
	require.NoError(t, err)
	require.False(t, isEmpty)
	abs, err := ResolveDownloadBase(dir, "work", dir)
	require.NoError(t, err)
	require.Equal(t, dir, abs)
}

func TestSubPathFromTag(t *testing.T) {
	got := SubPathFromTag("  tag ")
	require.Equal(t, "tag", got)
}

func TestIsDirectoryEmpty_OnUnreadable(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub")
	require.NoError(t, os.MkdirAll(p, 0o700))
	require.NoError(t, os.Chmod(p, 0))
	_, err := IsDirectoryEmpty(p)
	if err == nil {
		t.Skip("filesystem allows reading 000 perms; skip")
	}
	if _, ok := err.(*fs.PathError); !ok {
		t.Fatalf("expected *fs.PathError, got %T", err)
	}
}

func TestSanitizeURL(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "passkey masked",
			input:    "https://rss.example.com/rss?passkey=abc123&other=value",
			expected: "https://rss.example.com/rss?other=value&passkey=%2A%2A%2A",
		},
		{
			name:     "sign masked",
			input:    "https://rss.m-team.cc/api/rss/fetch?sign=259dcb690912c699776d0a51a9145597",
			expected: "https://rss.m-team.cc/api/rss/fetch?sign=%2A%2A%2A",
		},
		{
			// HDCiTY 的下载地址：cuhash 是按用户签的下载凭证
			name:     "hdcity cuhash",
			input:    "https://hdcity.city/download?id=69357&cuhash=abcdef0123456789",
			expected: "https://hdcity.city/download?cuhash=%2A%2A%2A&id=69357",
		},
		{
			name:     "M-Team download node",
			input:    "https://fr1.halomt.com?app_id=1&playload=iKC6lo%2FKiJk%3D&sign=50643b91&t=1792588965&v=v2",
			expected: "https://fr1.halomt.com?app_id=1&playload=%2A%2A%2A&sign=%2A%2A%2A&t=1792588965&v=v2",
		},
		{
			name:     "multiple sensitive params",
			input:    "https://example.com?passkey=secret&apikey=token123&normal=ok",
			expected: "https://example.com?apikey=%2A%2A%2A&normal=ok&passkey=%2A%2A%2A",
		},
		{
			name:     "no sensitive params unchanged",
			input:    "https://example.com/rss?category=movie&limit=50",
			expected: "https://example.com/rss?category=movie&limit=50",
		},
		{
			name:     "no query params unchanged",
			input:    "https://example.com/rss",
			expected: "https://example.com/rss",
		},
		{
			name:     "invalid url returns placeholder",
			input:    "://invalid",
			expected: "<invalid-url>",
		},
		{
			name:     "passkey in path masked (TTG /dl/{id}/{passkey})",
			input:    "https://totheglory.im/dl/843981/0123456789abcdef0123456789abcdef",
			expected: "https://totheglory.im/dl/843981/***",
		},
		{
			name:     "path secret and query secret both masked",
			input:    "https://example.com/rss/ABCDEFGHIJKLMNOP1234?passkey=secret",
			expected: "https://example.com/rss/***?passkey=%2A%2A%2A",
		},
		{
			name:     "short path segments unchanged",
			input:    "https://totheglory.im/dl/843981/587",
			expected: "https://totheglory.im/dl/843981/587",
		},
		{
			name:     "file names with dots unchanged",
			input:    "https://ipt.example.com/download.php/7835663/Some.Release-GRP.torrent",
			expected: "https://ipt.example.com/download.php/7835663/Some.Release-GRP.torrent",
		},
		{
			name:     "case insensitive matching",
			input:    "https://example.com?PassKey=secret&APIKEY=token",
			expected: "https://example.com?APIKEY=%2A%2A%2A&PassKey=%2A%2A%2A",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SanitizeURL(tt.input)
			require.Equal(t, tt.expected, got)
		})
	}
}

// TestCheckDirectory_NotExist covers the os.IsNotExist branch.
func TestCheckDirectory_NotExist(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	exists, empty, err := CheckDirectory(missing)
	require.NoError(t, err)
	require.False(t, exists)
	require.False(t, empty)
}

// TestCheckDirectory_ReadError covers the read-fail branch (exists but not readable).
func TestCheckDirectory_ReadError(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "restricted")
	require.NoError(t, os.MkdirAll(sub, 0o700))
	require.NoError(t, os.Chmod(sub, 0))
	t.Cleanup(func() { _ = os.Chmod(sub, 0o700) })

	exists, _, err := CheckDirectory(sub)
	if err == nil {
		t.Skip("filesystem allows reading 000 perms; skip read-error branch")
	}
	require.True(t, exists)
}

// TestDirectoryExists_NotExist covers os.IsNotExist branch returning false, nil.
func TestDirectoryExists_NotExist(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")
	ok, err := DirectoryExists(missing)
	require.NoError(t, err)
	require.False(t, ok)
}

// TestResolveDownloadBase_Empty covers the empty-dir error branch.
func TestResolveDownloadBase_Empty(t *testing.T) {
	_, err := ResolveDownloadBase(t.TempDir(), "work", "   ")
	require.Error(t, err)
}

// TestResolveDownloadBase_Relative covers the relative-path join + MkdirAll branch.
func TestResolveDownloadBase_Relative(t *testing.T) {
	home := t.TempDir()
	base, err := ResolveDownloadBase(home, "work", "sub/downloads")
	require.NoError(t, err)
	require.DirExists(t, base)
	require.Equal(t, filepath.Join(home, "work", "sub/downloads"), base)
}

// TestResolveDownloadBase_StatError covers the non-IsNotExist stat error branch:
// a parent path component that is a file makes os.Stat return ENOTDIR.
func TestResolveDownloadBase_StatError(t *testing.T) {
	dir := t.TempDir()
	fileAsParent := filepath.Join(dir, "afile")
	require.NoError(t, os.WriteFile(fileAsParent, []byte("x"), 0o644))

	// base = <file>/child -> stat returns a non-IsNotExist error (ENOTDIR)
	_, err := ResolveDownloadBase(dir, "afile", "child")
	require.Error(t, err)
}

// TestResolveDownloadBase_ExistingAbs covers the already-exists branch.
func TestResolveDownloadBase_ExistingAbs(t *testing.T) {
	dir := t.TempDir()
	base, err := ResolveDownloadBase("/ignored-home", "ignored-work", dir)
	require.NoError(t, err)
	require.Equal(t, dir, base)
}

// 传输层错误会把完整请求地址带进错误文本，写日志前要把其中的 passkey 等参数脱敏。
func TestRedactURLError(t *testing.T) {
	raw := &url.Error{Op: "Get", URL: "https://pt.example/torrentrss.php?passkey=TOPSECRET&rows=10", Err: errors.New("EOF")}

	got := RedactURLError(raw)
	assert.Same(t, raw, got, "返回原错误，错误链不变")
	assert.NotContains(t, got.Error(), "TOPSECRET")
	assert.Contains(t, got.Error(), "rows=10")

	// 先脱敏再包装：fmt.Errorf 包装时就把文本定下了
	wrapped := fmt.Errorf("fetch rss: %w", got)
	assert.NotContains(t, wrapped.Error(), "TOPSECRET")
	var uerr *url.Error
	assert.True(t, errors.As(wrapped, &uerr), "仍可按 *url.Error 判断")

	// 错误链里更深处的 url.Error 也能找到并脱敏
	inner := &url.Error{Op: "Get", URL: "https://pt.example/rss?authkey=K2", Err: errors.New("EOF")}
	RedactURLError(fmt.Errorf("outer: %w", inner))
	assert.NotContains(t, inner.Error(), "K2")

	plain := errors.New("passkey=TOPSECRET")
	assert.Same(t, plain, RedactURLError(plain), "不是 url.Error 时原样返回")
	assert.NoError(t, RedactURLError(nil))
}
