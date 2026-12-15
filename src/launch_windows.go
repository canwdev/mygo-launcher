//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"go-launcher/locales"
	"golang.org/x/sys/windows"
)

const (
	seeMaskNoCloseProcess = 0x00000040
	swShowNormal          = 1
)

type shellExecuteInfo struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       uintptr
}

var shellExecuteExProc = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteExW")

func shellExecuteEx(verb, path, params, dir string) (windows.Handle, error) {
	verbPtr, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return 0, err
	}
	filePtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var paramsPtr, dirPtr *uint16
	if params != "" {
		paramsPtr, err = windows.UTF16PtrFromString(params)
		if err != nil {
			return 0, err
		}
	}
	if dir != "" {
		dirPtr, err = windows.UTF16PtrFromString(dir)
		if err != nil {
			return 0, err
		}
	}
	info := &shellExecuteInfo{
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verbPtr,
		lpFile:       filePtr,
		lpParameters: paramsPtr,
		lpDirectory:  dirPtr,
		nShow:        swShowNormal,
	}
	info.cbSize = uint32(unsafe.Sizeof(*info))
	r1, _, callErr := shellExecuteExProc.Call(uintptr(unsafe.Pointer(info)))
	if r1 == 0 {
		return 0, callErr
	}
	return windows.Handle(info.hProcess), nil
}

func joinArgsForShell(args []string) string {
	parts := make([]string, 0, len(args))
	for _, a := range args {
		if strings.ContainsAny(a, " \t") {
			parts = append(parts, `"`+a+`"`)
		} else {
			parts = append(parts, a)
		}
	}
	return strings.Join(parts, " ")
}

// launchVerb 返回 ShellExecuteEx 使用的动词：item 勾选“Run as administrator”时
// 固定 "runas"（系统弹 UAC 提权），否则用默认的 "open"（仅在程序自身要求提权时
// 才回退到 runas，见 startProcess）。
func launchVerb(elevated bool) string {
	if elevated {
		return "runas"
	}
	return "open"
}

// startProcess launches path with args in workDir and returns the process
// handle; the caller decides how to wait/cleanup.
//
// An .exe, .com, .bat or .cmd starts through CreateProcess with an environment
// block built fresh from the registry, so item processes see the system's
// current variables rather than the copy the launcher inherited when it
// started. Other files and one CreateProcess cannot start still go through
// ShellExecuteEx, which takes no environment block.
//
// elevated=true（item 勾选了“Run as administrator”）时固定用 "runas" 动词，由系统
// 弹 UAC 提权；否则先用 "open"，只有在程序自身要求提权等情况下才回退到 "runas"。
func startProcess(path string, args []string, workDir string, elevated bool) (windows.Handle, error) {
	if elevated {
		h, err := shellExecuteEx(launchVerb(true), path, joinArgsForShell(args), workDir)
		if err != nil {
			// 1223 = ERROR_CANCELLED：用户在 UAC 弹窗点了“否”
			if errors.Is(err, syscall.Errno(1223)) {
				return 0, errors.New(locales.ElevationCancelled())
			}
			return 0, err
		}
		return h, nil
	}
	if directLaunchExt(path) {
		if h, err := createProcessFreshEnv(path, args, workDir); err == nil {
			return h, nil
		}
	}
	h, err := shellExecuteEx(launchVerb(false), path, joinArgsForShell(args), workDir)
	if err != nil {
		if errors.Is(err, syscall.Errno(1223)) || errors.Is(err, syscall.Errno(5)) {
			return 0, err
		}
		h, err = shellExecuteEx("runas", path, joinArgsForShell(args), workDir)
		if err != nil {
			return 0, err
		}
	}
	return h, nil
}

// sessionEnvNames are the logon-session variables CreateEnvironmentBlock leaves
// out: it builds the block from the registry, while USERNAME / USERDOMAIN are
// put there by Windows at logon. Without USERNAME a bundled Python app dies in
// getpass.getuser(), which falls back to the Unix-only pwd module (Anki:
// ModuleNotFoundError: No module named 'pwd').
var sessionEnvNames = []string{"USERNAME", "USERDOMAIN"}

// directLaunchExt reports whether path starts with CreateProcess rather than
// through the shell: programs and batch files, which need the fresh
// environment block.
func directLaunchExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".com", ".bat", ".cmd":
		return true
	}
	return false
}

// isBatchFile reports whether path is a shell script run by cmd.exe.
func isBatchFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bat", ".cmd":
		return true
	}
	return false
}

// createProcessFreshEnv starts path with an environment block read from the
// registry now instead of the launcher's own environment: variables the user
// changed after the launcher started apply to the new process.
//
// Console programs start with CREATE_NEW_CONSOLE, and batch files through
// cmd.exe /d /s /c with it: a launcher that inherited a hidden console and
// redirected pipes (go tool mygo dev) otherwise hands those to cmd.exe or
// powershell.exe, which then opens no window and writes into the launcher's
// log instead of a console of its own.
func createProcessFreshEnv(path string, args []string, workDir string) (windows.Handle, error) {
	entries, err := freshEnvironment()
	if err != nil {
		return 0, err
	}
	env, err := envBlock(entries)
	if err != nil {
		return 0, err
	}

	appPath := path
	cmdText := commandLine(path, args)
	if isBatchFile(path) {
		comspec := envValue(entries, "ComSpec")
		if comspec == "" {
			comspec = os.Getenv("ComSpec")
		}
		if comspec == "" {
			root := envValue(entries, "SystemRoot")
			if root == "" {
				root = os.Getenv("SystemRoot")
			}
			if root != "" {
				comspec = filepath.Join(root, "System32", "cmd.exe")
			}
		}
		if comspec == "" {
			comspec = "cmd.exe"
		}
		appPath = comspec
		cmdText = batchCommandLine(comspec, path, args)
	}

	app, err := windows.UTF16PtrFromString(appPath)
	if err != nil {
		return 0, err
	}
	cmdLine, err := windows.UTF16PtrFromString(cmdText)
	if err != nil {
		return 0, err
	}
	var dir *uint16
	if workDir != "" {
		dir, err = windows.UTF16PtrFromString(workDir)
		if err != nil {
			return 0, err
		}
	}
	si := &windows.StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(*si))
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(app, cmdLine, nil, nil, false,
		directCreateFlags(path), env, dir, si, &pi); err != nil {
		return 0, err
	}
	_ = windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}

// commandLine joins a program path and its arguments as CreateProcess wants.
func commandLine(path string, args []string) string {
	line := make([]string, 0, len(args)+1)
	line = append(line, syscall.EscapeArg(path))
	for _, a := range args {
		line = append(line, syscall.EscapeArg(a))
	}
	return strings.Join(line, " ")
}

// batchCommandLine builds the cmd.exe command running a batch file with args.
// The outer quotes and /s make cmd strip them again, so the script path keeps
// its own quoting when it has spaces.
func batchCommandLine(comspec, path string, args []string) string {
	inner := make([]string, 0, len(args)+1)
	inner = append(inner, syscall.EscapeArg(path))
	for _, a := range args {
		inner = append(inner, syscall.EscapeArg(a))
	}
	return syscall.EscapeArg(comspec) + ` /d /s /c "` + strings.Join(inner, " ") + `"`
}

// directCreateFlags returns the CreateProcess flags for a direct launch: a new
// console for console programs and batch files.
func directCreateFlags(path string) uint32 {
	flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT)
	if isBatchFile(path) || consoleSubsystem(path) {
		flags |= windows.CREATE_NEW_CONSOLE
	}
	return flags
}

// consoleSubsystem reports whether path is a console program (PE subsystem
// IMAGE_SUBSYSTEM_WINDOWS_CUI).
func consoleSubsystem(path string) bool {
	const peSubsystemWindowsCUI = 3
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var dos [64]byte
	if _, err := f.ReadAt(dos[:], 0); err != nil || dos[0] != 'M' || dos[1] != 'Z' {
		return false
	}
	pe := int64(binary.LittleEndian.Uint32(dos[0x3c:]))
	// PE signature (4) + COFF header (20) + the optional header fields before
	// Subsystem (68), which is at the same offset in PE32 and PE32+.
	var hdr [4 + 20 + 70]byte
	if _, err := f.ReadAt(hdr[:], pe); err != nil {
		return false
	}
	if hdr[0] != 'P' || hdr[1] != 'E' || hdr[2] != 0 || hdr[3] != 0 {
		return false
	}
	return binary.LittleEndian.Uint16(hdr[4+20+68:]) == peSubsystemWindowsCUI
}

// envValue returns a variable from an environment block, matching its name
// without case.
func envValue(entries []string, name string) string {
	for _, entry := range entries {
		if k, v, ok := strings.Cut(entry, "="); ok && strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// freshEnvironment reads the environment from the registry now and adds the
// session variables CreateEnvironmentBlock leaves out.
func freshEnvironment() ([]string, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		return nil, err
	}
	defer token.Close()
	var block *uint16
	if err := windows.CreateEnvironmentBlock(&block, token, false); err != nil {
		return nil, err
	}
	defer func() { _ = windows.DestroyEnvironmentBlock(block) }()
	return withSessionEnv(envStrings(block)), nil
}

// envStrings splits an environment block into NAME=VALUE entries.
func envStrings(block *uint16) []string {
	var entries []string
	for start := block; start != nil && *start != 0; {
		n := 0
		for p := start; *p != 0; p = (*uint16)(unsafe.Add(unsafe.Pointer(p), unsafe.Sizeof(*p))) {
			n++
		}
		entries = append(entries, windows.UTF16ToString(unsafe.Slice(start, n)))
		start = (*uint16)(unsafe.Add(unsafe.Pointer(start), uintptr(n+1)*unsafe.Sizeof(*start)))
	}
	return entries
}

// envBlock joins entries into a CREATE_UNICODE_ENVIRONMENT block: every entry
// already ends with a NUL, plus one more for the double NUL that ends the block.
// The returned pointer points into the slice's array, which stays reachable
// through it for the CreateProcess call.
func envBlock(entries []string) (*uint16, error) {
	buf := make([]uint16, 0, 1024)
	for _, entry := range entries {
		units, err := windows.UTF16FromString(entry)
		if err != nil {
			return nil, err
		}
		buf = append(buf, units...)
	}
	buf = append(buf, 0)
	if len(buf) == 1 {
		buf = append(buf, 0)
	}
	return &buf[0], nil
}

// withSessionEnv adds the session variables above: the launcher's own copy first
// (they are fixed at logon and the user cannot change them), and USERNAME from
// the last segment of USERPROFILE when even that is missing — a launcher started
// with a bare environment (Task Scheduler, a host that passes a short list) has
// no USERNAME of its own.
func withSessionEnv(entries []string) []string {
	values := make(map[string]string, len(entries))
	for _, entry := range entries {
		if name, value, ok := strings.Cut(entry, "="); ok {
			values[strings.ToUpper(name)] = value
		}
	}
	for _, name := range sessionEnvNames {
		if values[strings.ToUpper(name)] != "" {
			continue
		}
		value := os.Getenv(name)
		if value == "" && name == "USERNAME" {
			if profile := values["USERPROFILE"]; profile != "" {
				if base := filepath.Base(profile); base != "." && base != `\` {
					value = base
				}
			}
		}
		if value != "" {
			entries = append(entries, name+"="+value)
			values[strings.ToUpper(name)] = value
		}
	}
	// 补进来的变量排在末尾，按 Windows 的习惯再排一次序（大小写不敏感，
	// "=C:=..." 这类隐藏条目自然排在最前）。
	sort.SliceStable(entries, func(i, j int) bool {
		return strings.ToUpper(entries[i]) < strings.ToUpper(entries[j])
	})
	return entries
}

// startUntracked launches path without returning a process handle, so nothing
// can Stop or time it. The shell-executed process keeps running after the
// handle is released.
func startUntracked(path string, args []string, workDir string, elevated bool) error {
	h, err := startProcess(path, args, workDir, elevated)
	if err != nil {
		return err
	}
	_ = windows.CloseHandle(h)
	return nil
}

func startTracked(path string, args []string, workDir string, elevated bool, proc *runningProc) error {
	h, err := startProcess(path, args, workDir, elevated)
	if err != nil {
		return err
	}
	proc.start = time.Now()
	proc.wait = func() error {
		_, _ = windows.WaitForSingleObject(h, windows.INFINITE)
		return nil
	}
	proc.stop = func() error { return windows.TerminateProcess(h, 1) }
	proc.cleanup = func() { _ = windows.CloseHandle(h) }
	return nil
}
