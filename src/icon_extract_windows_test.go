//go:build windows

package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExtractIconResource 验证能从 exe 的图标资源取出 PNG，并保持尺寸。
func TestExtractIconResource(t *testing.T) {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("no %s: %v", path, err)
	}
	data := extractIconResource(path, 64, 0)
	if len(data) == 0 {
		t.Fatal("the program's icon must be drawn")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the icon must be a PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() == 0 || b.Dy() == 0 {
		t.Fatalf("the icon must have a picture, got %v", b)
	}
	if img.Bounds().Dx() != 64 {
		t.Fatalf("the icon must be drawn at the size asked, got %v", img.Bounds())
	}
}

// TestExtractIconResourcePicksIndex 验证序号选中 DLL 里的另一个图标，越界时没有图标。
func TestExtractIconResourcePicksIndex(t *testing.T) {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "shell32.dll")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("no %s: %v", path, err)
	}
	if data := extractIconResource(path, 64, 1); len(data) == 0 {
		t.Fatal("the second icon of shell32.dll must be drawn")
	}
	if data := extractIconResource(path, 64, 9999); data != nil {
		t.Fatalf("an index past the icons must give none, got %d bytes", len(data))
	}
}

// TestExtractIconResourceWithoutIcons 验证没有图标的文件返回空，而不是崩溃。
func TestExtractIconResourceWithoutIcons(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain.txt")
	if err := os.WriteFile(path, []byte("no icons"), 0o644); err != nil {
		t.Fatal(err)
	}
	if data := extractIconResource(path, 64, 0); data != nil {
		t.Fatalf("a file without icons must give none, got %d bytes", len(data))
	}
}

// TestIconImageReportsImages 验证图标字段把图片当图片，其余文件去提取图标。
func TestIconImageReportsImages(t *testing.T) {
	for _, path := range []string{"a.png", "a.JPG", `C:\icons\a.svg`, "a.webp"} {
		if !isIconImage(path) {
			t.Errorf("%q must be an image", path)
		}
	}
	for _, path := range []string{"a.ico", "a.exe", "a.dll", ""} {
		if isIconImage(path) {
			t.Errorf("%q must be extracted from", path)
		}
	}
}

// TestWriteIconUsesResourceDirectly 验证自动图标直接从程序资源取图，而不是走
// Shell 的图片工厂：后者给某些旧图标缩放时会画一圈浅色边框，Rust Launcher 没有。
func TestWriteIconUsesResourceDirectly(t *testing.T) {
	newTestApp(t)
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("no %s: %v", path, err)
	}
	want := extractIconResource(path, iconPixels(), 0)
	if len(want) == 0 {
		t.Skip("notepad has no icon resource")
	}
	stored := writeIcon(path)
	if stored == "" {
		t.Fatal("writeIcon must write the icon")
	}
	got, err := os.ReadFile(absPath(stored))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("writeIcon must use the icon resource directly, got %d bytes, want %d", len(got), len(want))
	}
}

// TestResolveIconPathFollowsAppExecAlias 验证 WindowsApps 下 pwsh 这样的
// 应用执行别名会被解析到包内的真实 exe，图标才能取到 PowerShell 自己的图标。
func TestResolveIconPathFollowsAppExecAlias(t *testing.T) {
	alias := filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WindowsApps", "pwsh.exe")
	if _, err := os.Stat(alias); err != nil {
		t.Skipf("no pwsh alias: %v", err)
	}
	target := resolveIconPath(alias)
	if target == alias {
		t.Fatalf("the App Execution Alias must resolve to its package exe, got %q", target)
	}
	if !strings.HasSuffix(strings.ToLower(target), "pwsh.exe") {
		t.Fatalf("the resolved target must be pwsh.exe, got %q", target)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("the resolved target must exist: %v", err)
	}
}
