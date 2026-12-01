// Package app 是 ADB Studio 的界面：用 mygo 的 ui 包在 Go 里画出的
// 原生窗口，设计语言参考 MyGo 云音乐（侧边栏 + 内容区、圆角卡片、
// 克制的配色）。
package app

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"adbstudio/internal/adb"
	"adbstudio/internal/store"
)

const appName = "ADB Studio"

// Run 启动应用，直到用户退出。
func Run() error {
	// 双击第二次时结束已经在跑的旧实例，让新窗口直接接管。
	stopPreviousInstance()
	a := &app{
		cli:             adb.NewClient(),
		appsCache:       map[string]*appsState{},
		forwards:        map[string][]adb.Forward{},
		forwardsLoading: map[string]bool{},
		forwardsErr:     map[string]string{},
		portsHook:       map[string]bool{},
		mirrors:         map[string]*mirrorSession{},
		textDelay:       60,
		tcpipPort:       "5555",
	}
	s, err := store.Open()
	if err != nil {
		log.Printf("读取设置失败：%v", err)
		// 没有配置目录也能用，只是不保存。
	}
	a.store = s
	a.settings = store.DefaultSettings()
	if s != nil {
		a.settings = s.Settings()
	}
	a.cli.SetPath(a.settings.ADBPath)
	a.refreshEvery.Store(int64(a.settings.RefreshSeconds))
	a.demo = os.Getenv("ADBSTUDIO_DEMO") != ""

	mygo.App.WhenReady(func() {
		w, h := fitWindow(1180, 780)
		minW, minH := 940, 520
		if w < minW {
			minW = w
		}
		if h < minH {
			minH = h
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           appName,
			Width:           w,
			Height:          h,
			MinWidth:        minW,
			MinHeight:       minH,
			TitleBarStyle:   mygo.TitleBarHidden,
			BackgroundColor: "light-dark(#ffffff, #141416)",
			StateKey:        "main",
			Content:         ui.View(a.view),
		})
		applyIcon(a.win)
		a.setMenu()
		a.win.OnClose(a.onWindowClose)
		a.setupTray()
		if a.demo {
			a.loadDemo()
		} else {
			// 先让首帧画出来，再启动 adb；避免 adb 子进程和首帧抢 CPU。
			booted := false
			boot := func() {
				if booted {
					return
				}
				booted = true
				a.boot()
			}
			a.win.OnReadyToShow(boot)
			a.win.OnShow(boot)
			// ReadyToShow 在某些窗口恢复路径下可能在注册前已经触发；
			// 兜底，保证 adb 一定会启动。
			time.AfterFunc(1500*time.Millisecond, func() {
				mygo.RunOnMain(boot)
			})
		}
	})
	mygo.App.OnWindowAllClosed(func() {
		if a.tray == nil {
			mygo.App.Quit()
		}
	})
	err = mygo.App.Run()
	return err
}

// setMenu 给出原生菜单：刷新、连接、设置、退出都可以用快捷键。
func (a *app) setMenu() {
	run := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()
			a.redraw()
		}
	}
	appMenu := []*mygo.MenuItem{
		{Label: "关于 " + appName, Click: run(a.showAbout)},
		mygo.Separator(),
		{Label: "设置…", Accelerator: "CmdOrCtrl+,", Click: run(a.openSettings)},
		mygo.Separator(),
	}
	if runtime.GOOS == "darwin" {
		appMenu = append(appMenu,
			&mygo.MenuItem{Role: mygo.RoleServices, Label: "服务"},
			mygo.Separator(),
			&mygo.MenuItem{Role: mygo.RoleHide, Label: "隐藏 " + appName},
			&mygo.MenuItem{Role: mygo.RoleHideOthers, Label: "隐藏其他"},
			&mygo.MenuItem{Role: mygo.RoleUnhide, Label: "全部显示"},
			mygo.Separator(),
		)
	}
	appMenu = append(appMenu, &mygo.MenuItem{
		Label:       "退出 " + appName,
		Accelerator: "CmdOrCtrl+Q",
		Click:       func(*mygo.MenuItem, *mygo.Window) { a.quitApp() },
	})
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: appName, Submenu: appMenu},
		{Label: "设备", Submenu: []*mygo.MenuItem{
			{Label: "刷新设备", Accelerator: "CmdOrCtrl+R", Click: run(a.refreshDevices)},
			{Label: "连接无线设备…", Accelerator: "CmdOrCtrl+K", Click: run(a.openConnect)},
			mygo.Separator(),
			{Label: "启动 ADB 服务", Click: run(a.startServer)},
		}},
		{Label: "编辑", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleCopy, Label: "拷贝"},
			{Role: mygo.RolePaste, Label: "粘贴"},
			{Role: mygo.RoleSelectAll, Label: "全选"},
		}},
		{Label: "窗口", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize, Label: "最小化"},
			{Role: mygo.RoleZoom, Label: "缩放"},
			{Role: mygo.RoleClose, Label: "关闭窗口"},
		}},
	}))
}

// boot 检查 adb、启动服务端，然后开始轮询设备。
func (a *app) boot() {
	go func() {
		// 先用一次 Resolve 确认 adb 存在；不再额外跑一次 `adb version`。
		if _, err := a.cli.Resolve(); err != nil {
			a.post(func() {
				a.adbOK = false
				a.statusMsg = err.Error()
			})
			return
		}
		a.post(func() { a.adbOK = true })
		if err := a.cli.StartServer(); err != nil {
			a.post(func() {
				a.serverRunning = false
				a.statusMsg = err.Error()
			})
			return
		}
		a.post(func() { a.serverRunning = true })
		// 设备列表先出来，再慢慢连回上次的无线设备。
		a.refreshQuiet()
		go func() {
			a.autoConnectLast(false)
			a.refreshQuiet()
		}()
		a.refreshLoop()
	}()
}

// refreshLoop 按设置的间隔刷新设备列表。
func (a *app) refreshLoop() {
	for {
		interval := int(a.refreshEvery.Load())
		if interval < 2 {
			interval = 2
		}
		time.Sleep(time.Duration(interval) * time.Second)
		if a.demo {
			continue
		}
		a.refreshQuiet()
	}
}

// autoConnectLast 连回上次用过的无线设备。force 为真时忽略
// “启动时自动连接”开关（手动刷新用），仍不会在演示模式里跑。
func (a *app) autoConnectLast(force bool) {
	if a.demo || a.store == nil {
		return
	}
	if !force && !a.settings.AutoConnect {
		return
	}
	if !a.discovering.CompareAndSwap(false, true) {
		return
	}
	defer a.discovering.Store(false)

	// 先按保存的 IP 归类；mDNS 能拿到手机当前的随机调试端口，
	// 比历史里的旧端口可靠。
	byHost := map[string]*store.DeviceRecord{}
	for _, rec := range a.store.Records() {
		if rec.LastIP != "" {
			byHost[rec.LastIP] = rec
		}
	}
	if len(byHost) == 0 {
		return
	}
	services, _ := a.cli.MDNSServicesTimeout(4 * time.Second)
	candidates := map[string][]string{}
	for _, s := range services {
		if byHost[s.Host] != nil && s.ConnectPort() {
			candidates[s.Host] = append(candidates[s.Host], fmt.Sprintf("%s:%d", s.Host, s.Port))
		}
	}
	for host, rec := range byHost {
		addrs := candidates[host]
		if len(addrs) == 0 && rec.LastPort != 0 {
			addrs = []string{fmt.Sprintf("%s:%d", host, rec.LastPort)}
		}
		for _, addr := range addrs {
			if err := a.cli.Connect(addr); err != nil {
				continue
			}
			if _, ok := a.waitForSerial(addr); ok {
				log.Printf("自动连接 %s", addr)
				a.refreshQuiet()
				break
			}
			// adb 说连上了，但设备没出现在列表里，多半是端口过期。
			_ = a.cli.Disconnect(addr)
		}
	}
}

// startServer 手动启动 adb server。
func (a *app) startServer() {
	if a.demo {
		a.toast("演示模式下没有真实的 adb")
		return
	}
	go func() {
		err := a.cli.StartServer()
		a.post(func() {
			if err != nil {
				a.toast("启动 ADB 服务失败：" + err.Error())
				return
			}
			a.serverRunning = true
			a.toast("ADB 服务已启动")
		})
		a.refreshQuiet()
	}()
}

// redraw 重画主窗口。
func (a *app) redraw() {
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
	}
	if a.mirrorWin != nil {
		a.mirrorWin.Invalidate()
	}
}

// post 在主线程上跑 fn 并重画；只在 goroutine 里调用。
func (a *app) post(fn func()) {
	mygo.RunOnMain(func() {
		fn()
		a.redraw()
	})
}

// toast 在窗口底部弹一条提示。
func (a *app) toast(msg string) {
	a.pendingToast = append(a.pendingToast, msg)
	a.redraw()
}

// showAbout 弹一个系统对话框说版本。
func (a *app) showAbout() {
	go func() {
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{
			Title:   "关于 " + appName,
			Message: appName + " " + appVersion + " · Go + mygo",
			Detail:  "用 Go 重写的跨平台 Android 设备管理器。\n界面由 mygo 原生绘制，不依赖网页、不依赖 cgo。\n\n功能：设备发现与配对、截图、输入、应用管理、APK 安装、端口转发、屏幕镜像。",
			Buttons: []string{"好"},
		})
	}()
}

// fitWindow 把窗口限制在当前屏幕的可用区域里，避免在高分屏上
// 窗口比桌面还大、底部按钮点不到。
func fitWindow(w, h int) (int, int) {
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return w, h
	}
	wa := displays[0].WorkArea
	if wa.Width <= 0 || wa.Height <= 0 {
		return w, h
	}
	maxW := wa.Width - 32
	maxH := wa.Height - 32
	if maxW < 640 {
		maxW = 640
	}
	if maxH < 480 {
		maxH = 480
	}
	if w > maxW {
		w = maxW
	}
	if h > maxH {
		h = maxH
	}
	return w, h
}

// shortPath 把过长的路径缩成尾部，用于提示。
func shortPath(p string) string {
	if len(p) <= 60 {
		return p
	}
	return "…" + p[len(p)-58:]
}

// 语言：界面写死中文，但保留这个钩子，方便以后加英文。
func isChinese() bool { return !strings.EqualFold(os.Getenv("ADBSTUDIO_LANG"), "en") }
