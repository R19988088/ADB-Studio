package adb

import (
	"bufio"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// AppFilter 是应用列表的筛选方式。
type AppFilter int

const (
	AppsAll AppFilter = iota
	AppsThirdParty
	AppsSystem
	AppsDisabled
)

// ListPackages 列出包名。
func (c *Client) ListPackages(serial string, filter AppFilter) ([]string, error) {
	args := []string{"pm", "list", "packages", "--user", "0"}
	switch filter {
	case AppsThirdParty:
		args = append(args, "-3")
	case AppsSystem:
		args = append(args, "-s")
	case AppsDisabled:
		args = append(args, "-d")
	}
	out, err := c.ShellArgs(serial, 20*time.Second, args...)
	if err != nil {
		return nil, err
	}
	var pkgs []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if p, ok := strings.CutPrefix(line, "package:"); ok {
			p = strings.TrimSpace(p)
			if p != "" {
				pkgs = append(pkgs, p)
			}
		}
	}
	return pkgs, nil
}

var pkgPattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z][a-zA-Z0-9_]*)+$`)

// ValidPackage 判断包名是否合法（也挡住命令注入）。
func ValidPackage(pkg string) bool {
	return len(pkg) <= 255 && pkgPattern.MatchString(pkg)
}

func (c *Client) checkPkg(pkg string, err error) error {
	if err != nil {
		return err
	}
	if !ValidPackage(pkg) {
		return fmt.Errorf("包名不合法：%s", pkg)
	}
	return nil
}

// LaunchApp 启动应用。
func (c *Client) LaunchApp(serial, pkg string) error {
	if err := c.checkPkg(pkg, nil); err != nil {
		return err
	}
	out, err := c.ShellArgs(serial, 20*time.Second, "monkey", "-p", pkg, "-c", "android.intent.category.LAUNCHER", "1")
	if err != nil {
		return err
	}
	if strings.Contains(out, "No activities found") {
		return fmt.Errorf("%s 没有可启动的界面", pkg)
	}
	return nil
}

// ForceStop 强制停止应用。
func (c *Client) ForceStop(serial, pkg string) error {
	if err := c.checkPkg(pkg, nil); err != nil {
		return err
	}
	_, err := c.ShellArgs(serial, 12*time.Second, "am", "force-stop", pkg)
	return err
}

// Uninstall 卸载应用，keepData 保留数据。
func (c *Client) Uninstall(serial, pkg string, keepData bool) error {
	if err := c.checkPkg(pkg, nil); err != nil {
		return err
	}
	args := []string{"uninstall"}
	if keepData {
		args = append(args, "-k")
	}
	args = append(args, pkg)
	out, err := c.Run(60*time.Second, append([]string{"-s", serial}, args...)...)
	if strings.Contains(out, "Success") {
		return nil
	}
	if strings.Contains(out, "DELETE_FAILED_INTERNAL_ERROR") {
		return fmt.Errorf("系统应用不能卸载，可以改为停用")
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%s", strings.TrimSpace(out))
}

// SetEnabled 启用或停用应用。
func (c *Client) SetEnabled(serial, pkg string, enabled bool) error {
	if err := c.checkPkg(pkg, nil); err != nil {
		return err
	}
	args := []string{"pm", "disable-user", "--user", "0", pkg}
	if enabled {
		args = []string{"pm", "enable", pkg}
	}
	out, err := c.ShellArgs(serial, 15*time.Second, args...)
	if err != nil {
		if strings.Contains(out, "Exception") || strings.Contains(out, "Error") {
			return fmt.Errorf("%s", strings.TrimSpace(out))
		}
		return err
	}
	return nil
}

// IsDisabled 判断应用是否被停用。
func (c *Client) IsDisabled(serial, pkg string) bool {
	out, err := c.ShellArgs(serial, 12*time.Second, "pm", "list", "packages", "-d", pkg)
	if err != nil {
		return false
	}
	return strings.Contains(out, "package:"+pkg)
}

// OpenAppSettings 打开系统的应用详情页。
func (c *Client) OpenAppSettings(serial, pkg string) error {
	if err := c.checkPkg(pkg, nil); err != nil {
		return err
	}
	_, err := c.ShellArgs(serial, 12*time.Second, "am", "start",
		"-a", "android.settings.APPLICATION_DETAILS_SETTINGS", "-d", "package:"+pkg)
	return err
}

// VersionName 读取应用版本号（按需调用，比较慢）。
func (c *Client) VersionName(serial, pkg string) string {
	out, err := c.Shell(serial, 15*time.Second, "dumpsys package "+pkg)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "versionName="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Install 是一次正在进行的 APK 安装。
type Install struct {
	cmd    *exec.Cmd
	once   sync.Once
	done   chan error
	output strings.Builder
}

// StartInstall 安装 APK。每读到一行输出就调用 onLine；返回的 Install
// 可以取消，Wait 等待结果。
func (c *Client) StartInstall(serial, apkPath string, onLine func(string)) (*Install, error) {
	path, err := c.Resolve()
	if err != nil {
		return nil, err
	}
	ins := &Install{cmd: exec.Command(path, "-s", serial, "install", "-r", apkPath), done: make(chan error, 1)}
	prepare(ins.cmd)
	stdout, err := ins.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	ins.cmd.Stderr = ins.cmd.Stdout
	if err := ins.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			ins.output.WriteString(line + "\n")
			if onLine != nil {
				onLine(line)
			}
		}
		err := ins.cmd.Wait()
		if err != nil {
			msg := ins.output.String()
			ins.done <- fmt.Errorf("%s", installError(msg))
			return
		}
		msg := ins.output.String()
		if strings.Contains(msg, "Failure") {
			ins.done <- fmt.Errorf("%s", installError(msg))
			return
		}
		ins.done <- nil
	}()
	return ins, nil
}

// Cancel 结束安装进程。
func (in *Install) Cancel() {
	in.once.Do(func() {
		if in.cmd.Process != nil {
			_ = in.cmd.Process.Kill()
		}
	})
}

// Wait 等待安装结束。
func (in *Install) Wait() error {
	return <-in.done
}

// installError 把 adb 的安装失败码翻成人话。
func installError(out string) string {
	cases := map[string]string{
		"INSTALL_FAILED_ALREADY_EXISTS":        "已存在签名不同的同名应用",
		"INSTALL_FAILED_INVALID_APK":           "APK 文件无效",
		"INSTALL_FAILED_INSUFFICIENT_STORAGE":  "设备存储空间不足",
		"INSTALL_FAILED_VERSION_DOWNGRADE":     "不能降级安装",
		"INSTALL_PARSE_FAILED_NO_CERTIFICATES": "APK 没有签名",
		"INSTALL_FAILED_UPDATE_INCOMPATIBLE":   "与已安装版本不兼容，请先卸载",
		"INSTALL_FAILED_NO_MATCHING_ABIS":      "APK 与设备 CPU 架构不匹配",
		"INSTALL_FAILED_USER_RESTRICTED":       "设备限制了 USB 安装，请在开发者选项里允许",
		"INSTALL_FAILED_VERIFICATION_FAILURE":  "安装校验失败",
	}
	for code, msg := range cases {
		if strings.Contains(out, code) {
			return msg
		}
	}
	if i := strings.Index(out, "Failure"); i >= 0 {
		return strings.TrimSpace(out[i:])
	}
	if s := strings.TrimSpace(out); s != "" {
		return s
	}
	return "安装失败"
}
