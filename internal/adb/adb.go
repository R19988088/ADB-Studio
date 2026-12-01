// Package adb 是 ADB 命令行的一层薄封装：它只负责启动 adb、解析输出，
// 不持有界面状态，所有方法都可以从任意 goroutine 调用。
package adb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ErrNotFound 表示没有找到 adb 可执行文件。
var ErrNotFound = errors.New("没有找到 adb，请安装 Android SDK platform-tools，或在设置里指定 adb 路径")

// Error 是一次 adb 调用失败：执行的命令、退出码和输出。
type Error struct {
	Op     string
	Code   int
	Output string
}

func (e *Error) Error() string {
	if msg := strings.TrimSpace(e.Output); msg != "" {
		return msg
	}
	return fmt.Sprintf("%s 失败（退出码 %d）", e.Op, e.Code)
}

// Client 调用 adb。Path 可以被设置页改成用户自己的 platform-tools。
type Client struct {
	mu   sync.RWMutex
	path string // 空表示按顺序查找
}

// NewClient 返回一个使用默认查找顺序的客户端。
func NewClient() *Client { return &Client{} }

// SetPath 指定 adb 的完整路径，空字符串表示恢复自动查找。
func (c *Client) SetPath(p string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.path = strings.TrimSpace(p)
}

// ConfiguredPath 返回设置里指定的路径。
func (c *Client) ConfiguredPath() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.path
}

// Resolve 返回本次要用的 adb 路径：设置里的，环境变量 ADB 的，
// 程序旁边的，PATH 里的，最后是各平台 SDK 的默认位置。
func (c *Client) Resolve() (string, error) {
	if p := c.ConfiguredPath(); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
		return "", fmt.Errorf("%w（设置的路径不存在：%s）", ErrNotFound, p)
	}
	for _, p := range candidatePaths() {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", ErrNotFound
}

// Available 报告 adb 是否能运行。
func (c *Client) Available() bool {
	p, err := c.Resolve()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, "version")
	prepare(cmd)
	if err := cmd.Run(); err != nil {
		return false
	}
	return true
}

// Version 返回 adb 的版本行，比如 "Android Debug Bridge version 1.0.41"。
func (c *Client) Version() (string, error) {
	out, err := c.Run(8*time.Second, "version")
	if err != nil {
		return "", err
	}
	if i := strings.IndexByte(out, '\n'); i >= 0 {
		out = out[:i]
	}
	return strings.TrimSpace(out), nil
}

// StartServer 启动 adb server。
func (c *Client) StartServer() error {
	_, err := c.Run(15*time.Second, "start-server")
	return err
}

// Run 执行一次 adb 命令，返回标准输出（标准错误合并进来）。
func (c *Client) Run(timeout time.Duration, args ...string) (string, error) {
	out, code, err := c.runBytes(timeout, nil, args...)
	if err != nil {
		return "", err
	}
	if code != 0 && !meaningfulOutput(out) {
		// 有些命令（如 disconnect 未连接）退出码非 0 但输出为空，
		// 上层更需要退出码。
		return "", &Error{Op: strings.Join(args, " "), Code: code}
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(string(out))), "error:") {
		return string(out), &Error{Op: strings.Join(args, " "), Code: code, Output: string(out)}
	}
	return string(out), nil
}

// Shell 在设备上执行一条 shell 命令。
func (c *Client) Shell(serial string, timeout time.Duration, command string) (string, error) {
	return c.Run(timeout, "-s", serial, "shell", command)
}

// ShellArgs 在设备上执行 shell 命令，参数不做 shell 拼接。
func (c *Client) ShellArgs(serial string, timeout time.Duration, args ...string) (string, error) {
	all := append([]string{"-s", serial, "shell"}, args...)
	return c.Run(timeout, all...)
}

// ExecOut 执行 adb exec-out，返回原始字节，用于 screencap。
func (c *Client) ExecOut(serial string, timeout time.Duration, args ...string) ([]byte, error) {
	all := append([]string{"-s", serial, "exec-out"}, args...)
	out, _, err := c.runBytes(timeout, nil, all...)
	return out, err
}

// runBytes 跑 adb，stdin 可以是 nil。它把 stdout 和 stderr 分开收集，
// 出错时把 stderr 当作错误信息。
func (c *Client) runBytes(timeout time.Duration, stdin *bytes.Reader, args ...string) ([]byte, int, error) {
	p, err := c.Resolve()
	if err != nil {
		return nil, -1, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, args...)
	prepare(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if stdin != nil {
		cmd.Stdin = stdin
	}
	err = cmd.Run()
	code := 0
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	if err != nil && code == 0 {
		code = -1
	}
	if code != 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return stdout.Bytes(), code, &Error{Op: strings.Join(args, " "), Code: code, Output: msg}
	}
	return stdout.Bytes(), code, nil
}

// meaningfulOutput 判断一段输出是不是真的说了什么（有些命令退出码非 0
// 但 stdout 里有结果，比如 reverse --list）。
func meaningfulOutput(b []byte) bool {
	s := strings.ToLower(strings.TrimSpace(string(b)))
	if s == "" {
		return false
	}
	return !strings.HasPrefix(s, "error:") && !strings.HasPrefix(s, "failed")
}

// candidatePaths 按顺序给出可能装着 adb 的位置。
func candidatePaths() []string {
	var out []string
	if p := strings.TrimSpace(os.Getenv("ADB")); p != "" {
		out = append(out, p)
	}
	var names []string
	if runtime.GOOS == "windows" {
		names = []string{"adb.exe"}
	} else {
		names = []string{"adb"}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, n := range names {
			out = append(out, filepath.Join(dir, n))
			out = append(out, filepath.Join(dir, "platform-tools", n))
		}
	}
	if p, err := exec.LookPath("adb"); err == nil {
		out = append(out, p)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if sdk := os.Getenv("ANDROID_HOME"); sdk != "" {
			out = append(out, filepath.Join(sdk, "platform-tools", "adb.exe"))
		}
		if sdk := os.Getenv("ANDROID_SDK_ROOT"); sdk != "" {
			out = append(out, filepath.Join(sdk, "platform-tools", "adb.exe"))
		}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			out = append(out, filepath.Join(local, "Android", "Sdk", "platform-tools", "adb.exe"))
		}
		out = append(out, `C:\platform-tools\adb.exe`)
	case "darwin":
		out = append(out,
			filepath.Join(home, "Library", "Android", "sdk", "platform-tools", "adb"),
			"/opt/homebrew/bin/adb",
			"/usr/local/bin/adb",
			filepath.Join(home, "Applications", "platform-tools", "adb"),
		)
	default:
		out = append(out,
			filepath.Join(home, "Android", "Sdk", "platform-tools", "adb"),
			filepath.Join(home, "android-sdk", "platform-tools", "adb"),
			"/usr/lib/android-sdk/platform-tools/adb",
			"/usr/local/bin/adb",
		)
	}
	return out
}
