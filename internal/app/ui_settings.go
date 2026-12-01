package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"adbstudio/internal/store"
)

const appVersion = "0.8.1"

// openSettings 打开设置窗口（单例）。
func (a *app) openSettings() {
	if a.settingsWin != nil {
		a.settingsWin.Focus()
		return
	}
	a.settingsDraft = a.settings
	a.settingsTab = 0
	a.adbProbe = ""
	w, h := fitWindow(640, 600)
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "设置",
		Width:           w,
		Height:          h,
		MinWidth:        520,
		MinHeight:       440,
		BackgroundColor: "light-dark(#ffffff, #141416)",
		StateKey:        "settings",
		Content:         ui.View(a.settingsView),
	})
	applyIcon(a.settingsWin)
	a.settingsWin.OnClosed(func() {
		a.settingsWin = nil
	})
}

// settingsView 是设置窗口的内容。
func (a *app) settingsView(c *ui.Context) {
	a.themeWith(c)
	p := a.pal
	ui.Column(c).Fill().Children(func() {
		// 标题。
		ui.Row(c).AlignItems(ui.Center).Gap(10).Padding(20, 20, 10, 20).DragWindow().Children(func() {
			ui.Text(c, "设置").FontSize(20).Bold().TextColor(p.text)
			ui.Spacer(c)
			ui.Text(c, appName+" "+appVersion).FontSize(11.5).TextColor(p.faint)
		})
		// 页签。
		ui.Row(c).Gap(4).Padding(0, 20, 10, 20).Children(func() {
			for i, t := range []string{"通用", "ADB", "镜像", "关于"} {
				idx := i
				b := ui.ButtonBase(c).Height(30).Padding(0, 12).Radius(999).AlignItems(ui.Center).
					Label(t).TextColor(p.muted)
				if a.settingsTab == idx {
					b.Background(p.tint).TextColor(p.accent).FontWeight(600)
				} else if b.Hovered() {
					b.Background(p.hover)
				}
				b.Children(func() { ui.Text(c, t).FontSize(12.5) })
				if b.Clicked() {
					a.settingsTab = idx
				}
			}
		})
		ui.Divider(c)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(16, 20, 24, 20).Gap(18).Children(func() {
				switch a.settingsTab {
				case 0:
					a.settingsGeneral(c)
				case 1:
					a.settingsADB(c)
				case 2:
					a.settingsMirror(c)
				case 3:
					a.settingsAbout(c)
				}
			})
		})
		ui.Divider(c)
		ui.Row(c).Padding(12, 20).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "改动会立刻保存").FontSize(11.5).TextColor(p.faint)
			ui.Spacer(c)
			if a.actionButton(c, nil, "完成", true).Clicked() {
				if a.settingsWin != nil {
					a.settingsWin.Close()
				}
			}
		})
	})
}

// settingRow 是一行“标题说明 + 右侧控件”。
func (a *app) settingRow(c *ui.Context, title, desc string, control func()) ui.Element {
	p := a.pal
	return ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13).TextColor(p.text)
			if desc != "" {
				ui.Text(c, desc).FontSize(11.5).TextColor(p.muted).MaxLines(2)
			}
		})
		control()
	})
}

// applySettings 把草稿写回设置、客户端和磁盘；内容没变就不写磁盘。
func (a *app) applySettings() {
	s := a.settingsDraft
	if s.RefreshSeconds < 2 {
		s.RefreshSeconds = 2
	}
	if s.MirrorFPS < 2 {
		s.MirrorFPS = 2
	}
	if s.TCPIPPort <= 0 || s.TCPIPPort > 65535 {
		s.TCPIPPort = 5555
	}
	a.settingsDraft = s
	a.cli.SetPath(s.ADBPath)
	a.refreshEvery.Store(int64(s.RefreshSeconds))
	if s != a.settings {
		a.settings = s
		if a.store != nil {
			_ = a.store.SetSettings(s)
		}
	}
	a.redraw()
}

// sideIndex 把分辨率上限换成分段控件的位置。
func sideIndex(side int) int {
	switch side {
	case 480:
		return 0
	case 720:
		return 1
	case 0:
		return 3
	}
	return 2
}

func indexSide(idx int) int {
	switch idx {
	case 0:
		return 480
	case 1:
		return 720
	case 3:
		return 0
	}
	return 960
}

// settingsGeneral 是“通用”页。
func (a *app) settingsGeneral(c *ui.Context) {
	p := a.pal
	a.sectionGroup(c, "外观与行为", func() {
		a.settingRow(c, "刷新设备列表", "多久查询一次 ADB，单位秒", func() {
			v := float64(a.settingsDraft.RefreshSeconds)
			if ui.Slider(c, &v, 2, 20).Width(160).Changed() {
				a.settingsDraft.RefreshSeconds = int(v)
				a.applySettings()
			}
			ui.Text(c, fmt.Sprintf("%d 秒", int(v))).FontSize(11.5).TextColor(p.muted).Width(40)
		})
		ui.Divider(c)
		a.switchRow(c, "启动时自动连接", "连回上次用过的无线设备",
			&a.settingsDraft.AutoConnect)
		ui.Divider(c)
		a.switchRow(c, "卸载前确认", "卸载应用时弹出确认框",
			&a.settingsDraft.ConfirmUninstall)
		a.applySettings()
	})

	a.sectionGroup(c, "截图", func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, "默认保存位置").FontSize(13).TextColor(p.text)
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, shortPath(valueOr(a.settingsDraft.ScreenshotDir, store.DownloadDir()))).
					FontSize(11.5).TextColor(p.muted).Grow(1).MaxLines(1)
				if a.actionButton(c, icFolder, "更改…", false).Clicked() {
					a.pickScreenshotDir()
				}
			})
		})
	})
}

// sectionGroup 是带标题的一组设置。
func (a *app) sectionGroup(c *ui.Context, title string, body func()) {
	p := a.pal
	ui.Column(c).Gap(10).Children(func() {
		a.sectionLabel(c, title)
		panel := ui.Column(c).Padding(14).Gap(12).Radius(12).Background(p.cardSoft).Border(1, p.hairline)
		panel.Children(body)
	})
}

// settingsADB 是“ADB”页。
func (a *app) settingsADB(c *ui.Context) {
	p := a.pal
	a.sectionGroup(c, "ADB 可执行文件", func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c, &a.settingsDraft.ADBPath).Fill().Height(32).FontSize(12).
					Placeholder("留空则自动查找").Label("adb 路径")
				if a.actionButton(c, icFolder, "浏览…", false).Clicked() {
					a.pickADBPath()
				}
			})
			ui.Row(c).Gap(8).Children(func() {
				if a.actionButton(c, icScan, "检测", false).Clicked() {
					a.probeADB()
				}
				if a.actionButton(c, nil, "恢复自动查找", false).Clicked() {
					a.settingsDraft.ADBPath = ""
					a.applySettings()
					a.probeADB()
				}
				if a.adbProbe != "" {
					ui.Text(c, a.adbProbe).FontSize(11.5).TextColor(p.muted).MaxLines(2)
				} else if a.adbOK {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icCheck).Size(13, 13).TextColor(p.ok)
						ui.Text(c, "adb 可用").FontSize(11.5).TextColor(p.ok)
					})
				}
			})
		})
	})

	a.sectionGroup(c, "无线调试", func() {
		a.settingRow(c, "TCP/IP 端口", "adb tcpip 使用的默认端口", func() {
			port := fmt.Sprint(a.settingsDraft.TCPIPPort)
			if ui.TextInput(c, &port).Width(100).Height(30).FontSize(12).Changed() {
				var v int
				fmt.Sscanf(port, "%d", &v)
				a.settingsDraft.TCPIPPort = v
				a.applySettings()
			}
		})
	})

	a.sectionGroup(c, "诊断", func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "数据目录："+a.dataDir()).FontSize(11).TextColor(p.faint).MaxLines(2)
			ui.Text(c, "adb 路径："+valueOr(a.settings.ADBPath, "自动查找")).FontSize(11).TextColor(p.faint).MaxLines(2)
			ui.Text(c, "ADB 版本："+valueOr(a.adbVersion, "未知")).FontSize(11).TextColor(p.faint)
		})
	})
}

// settingsMirror 是“镜像”页。
func (a *app) settingsMirror(c *ui.Context) {
	p := a.pal
	a.sectionGroup(c, "镜像窗口", func() {
		a.settingRow(c, "刷新帧率", "帧率越高越流畅，也更吃 CPU", func() {
			v := float64(a.settingsDraft.MirrorFPS)
			if ui.Slider(c, &v, 2, 20).Width(160).Changed() {
				a.settingsDraft.MirrorFPS = int(v)
				a.applySettings()
			}
			ui.Text(c, fmt.Sprintf("%d fps", int(v))).FontSize(11.5).TextColor(p.muted).Width(46)
		})
		ui.Divider(c)
		a.settingRow(c, "分辨率上限", "长边超过上限时缩小，减少卡顿", func() {
			idx := sideIndex(a.settingsDraft.MirrorMaxSide)
			seg := ui.Segmented(c, &idx, "480", "720", "960", "原始")
			if seg.Changed() {
				a.settingsDraft.MirrorMaxSide = indexSide(idx)
				a.applySettings()
			}
		})
	})

	ui.Column(c).Gap(5).Children(func() {
		ui.Text(c, "关于镜像的画质").FontSize(12.5).Bold().TextColor(p.text)
		ui.Text(c, "镜像走的是 adb 截图轮询 + input 注入，任何设备、任何系统都能用，不需要往手机里装 scrcpy-server。").
			FontSize(11.5).TextColor(p.muted).MaxLines(3)
		ui.Text(c, "代价是帧率低于 scrcpy 的 H.264 串流。需要 60fps 时可以继续用 scrcpy，这个窗口负责“看和点”。").
			FontSize(11.5).TextColor(p.faint).MaxLines(3)
	})
}

// settingsAbout 是“关于”页。
func (a *app) settingsAbout(c *ui.Context) {
	p := a.pal
	ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
		tile := ui.Box(c).Size(56, 56).Radius(16).Center().
			LinearGradient(ui.LinearGradient{From: p.accent, To: p.accent.Mix(ui.Hex("#7c5cff"), 0.55), Angle: 150, Oklab: true})
		tile.Children(func() { ui.Icon(c, icRobot).Size(28, 28).TextColor(ui.Hex("#ffffff")) })
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, appName).FontSize(19).Bold().TextColor(p.text)
			ui.Text(c, "版本 "+appVersion+" · "+osLabel).FontSize(12).TextColor(p.muted)
		})
	})

	a.sectionGroup(c, "它是什么", func() {
		ui.Text(c, "用 Go 重写的 ADB Studio：跨平台的 Android 设备管理器。界面是 mygo 原生 UI，GPU 绘制，没有网页外壳，也没有 cgo。").
			FontSize(12).TextColor(p.muted).MaxLines(4)
	})

	a.sectionGroup(c, "功能", func() {
		for _, s := range []string{
			"USB / 无线调试设备的发现、配对与重命名",
			"设备信息、电池、存储、内存一眼看清",
			"截图（剪贴板 / 另存）、文字与按键注入",
			"APK 拖拽安装、应用启停 / 停用 / 卸载",
			"端口转发与自动应用预设",
			"重启到系统、Recovery、Bootloader、Fastboot",
			"屏幕镜像：实时画面 + 点击 / 滑动控制",
		} {
			ui.Row(c).Gap(8).Children(func() {
				ui.Icon(c, icCheck).Size(13, 13).TextColor(p.ok)
				ui.Text(c, s).FontSize(12).TextColor(p.muted)
			})
		}
	})

	a.sectionGroup(c, "数据", func() {
		ui.Text(c, a.dataDir()).FontSize(11).TextColor(p.faint).MaxLines(2)
	})
}

func (a *app) dataDir() string {
	if a.store == nil {
		return "—"
	}
	return a.store.Dir()
}

// pickScreenshotDir 选截图保存目录。
func (a *app) pickScreenshotDir() {
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.settingsWin,
			Title:     "选择截图保存目录",
			Directory: true,
		})
		if err != nil || len(dirs) == 0 {
			return
		}
		a.post(func() {
			a.settingsDraft.ScreenshotDir = dirs[0]
			a.applySettings()
		})
	}()
}

// pickADBPath 选 adb 可执行文件。
func (a *app) pickADBPath() {
	go func() {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.settingsWin,
			Title:  "选择 adb",
		})
		if err != nil || len(files) == 0 {
			return
		}
		a.post(func() {
			a.settingsDraft.ADBPath = files[0]
			a.applySettings()
			a.probeADB()
		})
	}()
}

// probeADB 检查当前的 adb 是否可运行。
func (a *app) probeADB() {
	a.adbProbe = "检测中…"
	a.redraw()
	go func() {
		path, err := a.cli.Resolve()
		if err != nil {
			a.post(func() {
				a.adbOK = false
				a.adbProbe = err.Error()
			})
			return
		}
		ver, err := a.cli.Version()
		a.post(func() {
			if err != nil {
				a.adbOK = false
				a.adbProbe = "无法运行 " + path
				return
			}
			a.adbOK = true
			a.adbVersion = strings.TrimPrefix(ver, "Android Debug Bridge version ")
			a.adbProbe = "可用：" + path
		})
	}()
}

// openDataDir 在文件管理器里打开数据目录。
func (a *app) openDataDir() {
	dir := a.dataDir()
	if dir == "—" {
		return
	}
	_ = mygo.Shell.OpenPath(dir)
}
