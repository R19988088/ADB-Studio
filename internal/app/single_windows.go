//go:build windows

package app

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	th32csSnapProcess  = 0x00000002
	processTerminate   = 0x0001
	processSynchronize = 0x00100000
	invalidHandle      = ^uintptr(0)
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = kernel32.NewProc("Process32FirstW")
	procProcess32NextW           = kernel32.NewProc("Process32NextW")
	procOpenProcess              = kernel32.NewProc("OpenProcess")
	procTerminateProcess         = kernel32.NewProc("TerminateProcess")
	procWaitForSingleObject      = kernel32.NewProc("WaitForSingleObject")
)

type processEntry32 struct {
	Size            uint32
	CntUsage        uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	CntThreads      uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

// stopPreviousInstance 在 Windows 上结束使用同一个 exe 的旧进程。
// 第二次双击启动时，新进程会先让旧进程退出，再自己显示窗口。
func stopPreviousInstance() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	exe = strings.ToLower(filepath.Clean(exe))
	targetName := strings.ToLower(filepath.Base(exe))
	self := uint32(os.Getpid())

	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == invalidHandle {
		return
	}
	defer syscall.CloseHandle(syscall.Handle(snap))

	var entry processEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	ok, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	for ok != 0 {
		pid := entry.ProcessID
		name := strings.ToLower(syscall.UTF16ToString(entry.ExeFile[:]))
		// 同一份程序可能被复制成带版本号的文件名；这些都算一个实例。
		sameApp := name == targetName || strings.HasPrefix(name, "adb-studio-")
		if pid != 0 && pid != self && sameApp {
			log.Printf("结束上一个 ADB Studio 实例：PID %d", pid)
			terminateProcess(pid)
		}
		entry.Size = uint32(unsafe.Sizeof(entry))
		ok, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	}
}

func terminateProcess(pid uint32) {
	h, _, _ := procOpenProcess.Call(processTerminate|processSynchronize, 0, uintptr(pid))
	if h == 0 {
		return
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	_, _, _ = procTerminateProcess.Call(h, 1)
	_, _, _ = procWaitForSingleObject.Call(h, 3000)
}
