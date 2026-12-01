//go:build windows

package adb

import (
	"os/exec"
	"syscall"
)

// prepare 让子进程不弹出控制台窗口：GUI 程序里每次 adb 调用都闪一下
// 黑框会很刺眼。
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}
