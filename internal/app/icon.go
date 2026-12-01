package app

import (
	_ "embed"

	"github.com/egoist/mygo"
)

//go:embed assets/icon.png
var appIconPNG []byte

//go:embed assets/tray.png
var trayIconPNG []byte

// applyIcon 给原生窗口设置任务栏/标题栏图标；Windows 的 exe 图标
// 由同目录的 rsrc_windows_amd64.syso 提供。
func applyIcon(w *mygo.Window) {
	if w == nil {
		return
	}
	_ = w.SetIcon(appIconPNG)
}
