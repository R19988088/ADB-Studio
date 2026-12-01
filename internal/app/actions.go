package app

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"adbstudio/internal/adb"
	"adbstudio/internal/store"
)

// takeScreenshot 截图；toClipboard 为真时放进剪贴板，否则保存到下载目录。
func (a *app) takeScreenshot(d *device, toClipboard bool) {
	if d == nil {
		return
	}
	if a.demo {
		a.toast("演示模式：这里会截下设备屏幕")
		return
	}
	serial := d.bestSerial()
	go func() {
		data, err := a.cli.Screenshot(serial)
		if err != nil {
			a.post(func() { a.toast("截图失败：" + err.Error()) })
			return
		}
		if _, derr := png.DecodeConfig(bytes.NewReader(data)); derr != nil {
			a.post(func() { a.toast("截图失败：设备返回的不是 PNG") })
			return
		}
		if toClipboard {
			if err := mygo.Clipboard.WriteImage(data); err != nil {
				a.post(func() { a.toast("写入剪贴板失败：" + err.Error()) })
				return
			}
			a.post(func() { a.toast("截图已复制到剪贴板") })
			return
		}
		dir := a.screenshotDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			a.post(func() { a.toast("无法创建截图目录：" + err.Error()) })
			return
		}
		path := screenshotName(dir)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			a.post(func() { a.toast("保存截图失败：" + err.Error()) })
			return
		}
		a.post(func() { a.toast("截图已保存：" + filepath.Base(path)) })
	}()
}

// saveScreenshotAs 让用户选一个位置保存截图。
func (a *app) saveScreenshotAs(d *device) {
	if a.demo {
		a.toast("演示模式：这里会保存截图")
		return
	}
	serial := d.bestSerial()
	go func() {
		data, err := a.cli.Screenshot(serial)
		if err != nil {
			a.post(func() { a.toast("截图失败：" + err.Error()) })
			return
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "保存截图",
			DefaultPath: filepath.Join(a.screenshotDir(), "screenshot.png"),
			Filters:     []mygo.FileFilter{{Name: "PNG 图片", Extensions: []string{"png"}}},
		})
		if err != nil || path == "" {
			return
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			a.post(func() { a.toast("保存失败：" + err.Error()) })
			return
		}
		a.post(func() { a.toast("已保存到 " + shortPath(path)) })
	}()
}

// sendText 把文字打到设备当前焦点。
func (a *app) sendText(d *device, text string, delayMS int) {
	if strings.TrimSpace(text) == "" {
		return
	}
	if a.demo {
		a.toast("演示模式：会向设备输入 " + text)
		return
	}
	serial := d.bestSerial()
	go func() {
		err := a.cli.InputText(serial, text, time.Duration(delayMS)*time.Millisecond)
		a.post(func() {
			if err != nil {
				a.toast("发送失败：" + err.Error())
				return
			}
			a.toast("已发送文字")
		})
	}()
}

// sendKey 发送一个按键。
func (a *app) sendKey(d *device, key adb.KeyCode, name string) {
	if a.demo {
		a.toast("演示模式：" + name)
		return
	}
	serial := d.bestSerial()
	go func() {
		if err := a.cli.InputKey(serial, key); err != nil {
			a.post(func() { a.toast(name + " 失败：" + err.Error()) })
		}
	}()
}

// enableTcpip 打开 TCP/IP 调试，并提示新的连接地址。
func (a *app) enableTcpip(d *device, port int) {
	if d == nil {
		return
	}
	if a.demo {
		a.toast(fmt.Sprintf("演示模式：已在 %d 端口打开无线调试", port))
		return
	}
	serial := d.bestSerial()
	go func() {
		if err := a.cli.Tcpip(serial, port); err != nil {
			a.post(func() { a.toast("打开无线调试失败：" + err.Error()) })
			return
		}
		ip := a.cli.DeviceIP(serial)
		a.post(func() {
			if ip != "" {
				a.toast(fmt.Sprintf("无线调试已开启：%s:%d，拔掉数据线后可以连接", ip, port))
			} else {
				a.toast(fmt.Sprintf("无线调试已在 %d 端口开启", port))
			}
		})
	}()
}

// reboot 重启设备，mode 为空表示正常重启。
func (a *app) reboot(d *device, mode string) {
	if d == nil {
		return
	}
	if a.demo {
		a.toast("演示模式：设备会重启")
		return
	}
	serial := d.bestSerial()
	go func() {
		err := a.cli.Reboot(serial, mode)
		a.post(func() {
			if err != nil {
				a.toast("重启失败：" + err.Error())
				return
			}
			if mode != "" {
				a.toast("设备正在重启到 " + mode)
			} else {
				a.toast("设备正在重启")
			}
		})
		a.refreshQuiet()
	}()
}

// shutdown 关机。
func (a *app) shutdown(d *device) {
	if a.demo {
		a.toast("演示模式：设备会关机")
		return
	}
	serial := d.bestSerial()
	go func() {
		if err := a.cli.Shutdown(serial); err != nil {
			a.post(func() { a.toast("关机失败：" + err.Error()) })
			return
		}
		a.post(func() { a.toast("设备正在关机") })
	}()
}

// deviceSettings 打开设备的系统设置。
func (a *app) deviceSettings(d *device) {
	if a.demo {
		a.toast("演示模式：会打开设备设置")
		return
	}
	serial := d.bestSerial()
	go func() {
		_, err := a.cli.ShellArgs(serial, 12*time.Second, "am", "start", "-a", "android.settings.SETTINGS")
		if err != nil {
			a.post(func() { a.toast("打开设置失败：" + err.Error()) })
		}
	}()
}

// disconnect 断开无线连接。
func (a *app) disconnect(d *device) {
	if d == nil || !d.Wireless {
		return
	}
	if a.demo {
		a.toast("演示模式：已断开 " + d.label())
		return
	}
	var addrs []string
	for _, s := range d.Serials {
		if strings.Contains(s, ":") {
			addrs = append(addrs, s)
		}
	}
	go func() {
		for _, addr := range addrs {
			_ = a.cli.Disconnect(addr)
		}
		a.post(func() {
			a.toast("已断开 " + d.label())
			a.selected = ""
		})
		a.refreshQuiet()
	}()
}

// reconnect 连接离线的无线设备。
func (a *app) reconnect(d *device) {
	if d == nil {
		return
	}
	addr := d.bestSerial()
	if !strings.Contains(addr, ":") {
		a.toast("这台设备没有可用的无线地址")
		return
	}
	a.connectTo(addr)
}

// startRename 打开重命名输入框。
func (a *app) startRename(d *device) {
	a.renaming = true
	a.renameText = d.label()
	a.selected = d.ID
	a.redraw()
}

// commitRename 保存名字到设置里。
func (a *app) commitRename(d *device) {
	name := strings.TrimSpace(a.renameText)
	if a.store != nil {
		_ = a.store.SetCustomName(d.ID, name)
	}
	d.Custom = name
	a.renaming = false
	a.toast("已重命名")
}

// pickInstall 选一个 APK 并安装。
func (a *app) pickInstall(d *device) {
	if d == nil {
		return
	}
	files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   a.win,
		Title:    "选择 APK",
		Filters:  []mygo.FileFilter{{Name: "Android 安装包", Extensions: []string{"apk"}}},
		Multiple: true,
	})
	if err != nil || len(files) == 0 {
		return
	}
	for _, f := range files {
		a.installAPK(d, f)
	}
}

// installAPK 在后台安装一个 APK，并把输出显示在应用页。
func (a *app) installAPK(d *device, path string) {
	if !strings.HasSuffix(strings.ToLower(path), ".apk") {
		a.toast("请选择 .apk 文件")
		return
	}
	if a.installs == nil {
		a.installs = map[string]*installState{}
	}
	st := &installState{path: path, running: true, line: "正在安装…"}
	a.installs[d.ID] = st
	if a.demo {
		st.running = false
		st.done = true
		st.progress = 100
		a.toast("演示模式：安装成功")
		return
	}
	ins, err := a.cli.StartInstall(d.bestSerial(), path, func(line string) {
		a.post(func() {
			s := a.installs[d.ID]
			if s == nil {
				return
			}
			s.line = line
			if s.progress < 30 {
				s.progress = 30
			}
			if strings.Contains(line, "Success") {
				s.progress = 100
			}
		})
	})
	if err != nil {
		st.running = false
		st.err = err.Error()
		a.toast("安装失败：" + err.Error())
		return
	}
	st.cancel = ins.Cancel
	go func() {
		err := ins.Wait()
		a.post(func() {
			s := a.installs[d.ID]
			if s == nil {
				return
			}
			s.running = false
			if err != nil {
				s.err = err.Error()
				if !strings.Contains(strings.ToLower(err.Error()), "kill") {
					a.toast("安装失败：" + err.Error())
				}
				return
			}
			s.done = true
			s.progress = 100
			// 新装的应用不在旧列表里，下一次进入应用页时重新读取。
			as := a.apps(d.ID)
			as.loaded = false
			as.metaOK = false
			a.toast("安装成功：" + filepath.Base(path))
		})
	}()
}

// install 返回设备当前的安装状态。
func (a *app) install(d *device) *installState {
	if a.installs == nil {
		return nil
	}
	return a.installs[d.ID]
}

// refreshOne 重新读一台设备的属性与详情。
func (a *app) refreshOne(d *device) {
	d.DetailsAt = time.Time{}
	d.MetaAt = time.Time{}
	a.ensureDetails(d)
	a.enrichDevices([]*device{d})
	a.toast("正在刷新设备信息")
}

// appAction 是应用列表里的各种操作。
func (a *app) appAction(d *device, pkg, action string) {
	if d == nil {
		return
	}
	if a.demo {
		a.toast("演示模式：" + action + " " + pkg)
		return
	}
	if !adb.ValidPackage(pkg) {
		a.toast("包名不合法")
		return
	}
	st := a.apps(d.ID)
	st.busy[pkg] = true
	a.redraw()
	serial := d.bestSerial()
	go func() {
		var err error
		switch action {
		case "启动":
			err = a.cli.LaunchApp(serial, pkg)
		case "停止":
			err = a.cli.ForceStop(serial, pkg)
		case "卸载":
			err = a.cli.Uninstall(serial, pkg, false)
		case "保留数据卸载":
			err = a.cli.Uninstall(serial, pkg, true)
		case "停用":
			err = a.cli.SetEnabled(serial, pkg, false)
		case "启用":
			err = a.cli.SetEnabled(serial, pkg, true)
		case "应用信息":
			err = a.cli.OpenAppSettings(serial, pkg)
		case "版本":
			v := a.cli.VersionName(serial, pkg)
			a.post(func() {
				st.busy[pkg] = false
				st.versions[pkg] = v
			})
			return
		}
		a.post(func() {
			st.busy[pkg] = false
			if err != nil {
				a.toast(action + " 失败：" + err.Error())
				return
			}
			switch action {
			case "停用":
				st.disabled[pkg] = true
			case "启用":
				delete(st.disabled, pkg)
			case "卸载", "保留数据卸载":
				delete(st.disabled, pkg)
				var keep []string
				for _, p := range st.list {
					if p != pkg {
						keep = append(keep, p)
					}
				}
				st.list = keep
			case "应用信息":
				return
			}
			a.toast(action + " 完成：" + pkg)
		})
	}()
}

// uninstallWithConfirm 先弹确认再卸载。
func (a *app) uninstallWithConfirm(d *device, pkg string, keepData bool) {
	if a.demo {
		a.appAction(d, pkg, "卸载")
		return
	}
	go func() {
		label := "卸载后应用数据也会删除。"
		if keepData {
			label = "应用会被卸载，但数据保留在设备上。"
		}
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             a.win,
			Type:               mygo.MessageWarning,
			Message:            "卸载 " + pkg + "？",
			Detail:             label,
			Buttons:            []string{"取消", "卸载"},
			DestructiveButtons: []int{1},
			CancelButton:       0,
		})
		if err != nil || res.Button != 1 {
			return
		}
		if keepData {
			a.appAction(d, pkg, "保留数据卸载")
		} else {
			a.appAction(d, pkg, "卸载")
		}
	}()
}

// addForward 添加一条端口转发，可选保存成预设。
func (a *app) addForward(d *device) {
	f := a.portForm
	dp, lp, err := parsePorts(f.devicePort, f.localPort)
	if err != nil {
		f.err = err.Error()
		a.portForm = f
		return
	}
	if a.demo {
		a.forwards[d.ID] = append(a.forwards[d.ID], adb.Forward{DevicePort: dp, LocalPort: lp})
		a.portForm = devicePortForm{}
		a.toast("已添加转发（演示）")
		return
	}
	serial := d.bestSerial()
	preset := f.preset && a.store != nil
	if preset {
		_ = a.store.AddPreset(d.ID, storePreset(strings.TrimSpace(f.name), dp, lp, false))
	}
	go func() {
		err := a.cli.AddReverse(serial, dp, lp)
		a.post(func() {
			if err != nil {
				a.portForm.err = err.Error()
				return
			}
			a.portForm = devicePortForm{}
			a.toast(fmt.Sprintf("已转发 设备 %d → 本机 %d", dp, lp))
			a.forwards[d.ID] = nil
			a.forwardsLoading[d.ID] = false
			a.loadForwards(d)
		})
	}()
}

// removeForward 删除转发。
func (a *app) removeForward(d *device, port int) {
	if a.demo {
		var keep []adb.Forward
		for _, f := range a.forwards[d.ID] {
			if f.DevicePort != port {
				keep = append(keep, f)
			}
		}
		a.forwards[d.ID] = keep
		a.toast("已删除转发（演示）")
		return
	}
	serial := d.bestSerial()
	go func() {
		err := a.cli.RemoveReverse(serial, port)
		a.post(func() {
			if err != nil {
				a.toast("删除失败：" + err.Error())
				return
			}
			a.forwards[d.ID] = nil
			a.forwardsLoading[d.ID] = false
			a.loadForwards(d)
			a.toast("已删除转发")
		})
	}()
}

// savePreset 保存一条端口预设。
func (a *app) savePreset(d *device) {
	f := a.presetForm
	dp, lp, err := parsePorts(f.dport, f.lport)
	if err != nil {
		f.err = err.Error()
		a.presetForm = f
		return
	}
	if a.store != nil {
		p := storePreset(strings.TrimSpace(f.name), dp, lp, f.auto)
		p.ID = f.id
		if p.ID == "" {
			_ = a.store.AddPreset(d.ID, p)
		} else {
			_ = a.store.UpdatePreset(d.ID, p)
		}
	}
	a.presetForm = presetForm{}
	a.toast("预设已保存")
}

// editPreset 打开预设编辑层。
func (a *app) editPreset(d *device, p store.Preset) {
	a.presetForm = presetForm{
		open: true, id: p.ID, name: p.Name,
		dport: fmt.Sprint(p.DevicePort), lport: fmt.Sprint(p.LocalPort), auto: p.AutoApply,
	}
}

func storePreset(name string, dp, lp int, auto bool) store.Preset {
	return store.Preset{
		ID:         fmt.Sprintf("%d-%d-%d", time.Now().UnixNano(), dp, lp),
		Name:       name,
		DevicePort: dp,
		LocalPort:  lp,
		AutoApply:  auto,
	}
}

func parsePorts(dp, lp string) (int, int, error) {
	var d, l int
	if _, err := fmt.Sscanf(strings.TrimSpace(dp), "%d", &d); err != nil || d <= 0 || d > 65535 {
		return 0, 0, fmt.Errorf("设备端口要在 1-65535 之间")
	}
	if strings.TrimSpace(lp) == "" {
		l = d
	} else if _, err := fmt.Sscanf(strings.TrimSpace(lp), "%d", &l); err != nil || l <= 0 || l > 65535 {
		return 0, 0, fmt.Errorf("本机端口要在 1-65535 之间")
	}
	return d, l, nil
}
