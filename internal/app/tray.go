package app

import (
	"log"

	"github.com/egoist/mygo"
)

// setupTray 在通知区放一个常驻图标；窗口关闭后应用仍可以在这里
// 重新打开或退出。
func (a *app) setupTray() {
	if a.tray != nil {
		return
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:    trayIconPNG,
		ToolTip: appName,
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { a.showMainWindow() }},
			mygo.Separator(),
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { a.quitApp() }},
		}),
	})
	if err != nil {
		log.Printf("创建托盘失败：%v", err)
		return
	}
	a.tray = tray
}

// showMainWindow 从托盘恢复主窗口；最小化时先取消最小化。
func (a *app) showMainWindow() {
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
}

// quitApp 明确表示要退出，让主窗口的关闭拦截放行。
func (a *app) quitApp() {
	a.quitting.Store(true)
	mygo.App.Quit()
}

// onWindowClose 让关闭按钮收进托盘，而不是结束进程；只有从托盘
// 选择退出时才真正关闭窗口。
func (a *app) onWindowClose(e *mygo.CloseEvent) {
	if a.quitting.Load() || a.tray == nil {
		return
	}
	e.PreventDefault()
	if a.win != nil {
		a.win.Hide()
	}
}
