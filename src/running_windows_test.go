//go:build windows

package main

import (
	"os"
	"testing"
)

// TestListRunningWindowsKeepsOneCallback 验证回调表不会被枚举用光：旧代码每次
// 枚举都新建一个回调，占一个永不归还的槽位，2000 次就把进程打死；现在回调是
// 进程级的一份，跑满 2100 轮也只是一次次复用同一个槽。
//
// 一轮要遍历所有顶层窗口并查它们的进程，几秒钟，且随开着多少窗口变化，所以默认
// 不跑：MYGO_WINDOW_STRESS=1 才走这一遍。
func TestListRunningWindowsKeepsOneCallback(t *testing.T) {
	if os.Getenv("MYGO_WINDOW_STRESS") == "" {
		t.Skip("set MYGO_WINDOW_STRESS=1 to walk the windows 2100 times")
	}
	want := enumWindowsCallback
	child := enumChildCallback
	// 每次打开窗口选择器就是一次枚举；2000 是 Go 运行时回调表的上限，多跑一百
	// 轮留出余量。
	for i := 0; i < 2100; i++ {
		_ = listRunningWindows()
	}
	if enumWindowsCallback != want || enumChildCallback != child {
		t.Fatal("the callbacks must be made once for the process")
	}
}

// TestListRunningWindowsRepeats 验证每次枚举都从干净的状态开始：回调是共用的，
// 状态若留在上一次的扫描里，结果会串味（自己、重复项都混进来）。
func TestListRunningWindowsRepeats(t *testing.T) {
	self := uint32(os.Getpid())
	for i := 0; i < 20; i++ {
		wins := listRunningWindows()
		seen := map[string]bool{}
		for _, w := range wins {
			if w.PID == self {
				t.Fatalf("round %d lists the app itself: %+v", i, w)
			}
			key := w.Path
			if seen[key] {
				t.Fatalf("round %d lists %q twice", i, key)
			}
			seen[key] = true
			if w.Path == "" || w.PID == 0 {
				t.Fatalf("round %d lists an incomplete window: %+v", i, w)
			}
		}
	}
}
