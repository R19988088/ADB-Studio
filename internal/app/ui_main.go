package app

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 页签：概览、工具、应用、端口、电源、镜像。
var tabDefs = []struct {
	icon  *ui.SVG
	label string
}{
	{icInfo, "概览"},
	{icWrench, "工具"},
	{icGrid, "应用"},
	{icNetwork, "端口"},
	{icPower, "电源"},
	{icMonitor, "镜像"},
}

// view 是整个主窗口的界面：一帧里按状态重新画一次。
func (a *app) view(c *ui.Context) {
	a.themeWith(c)
	a.shortcuts(c)
	a.pendingSettings()

	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c)
		a.content(c)
	})

	for _, msg := range a.pendingToast {
		c.Toast(msg)
	}
	a.pendingToast = nil

	if a.conn != nil {
		a.pairOverlay(c)
	}
}

// pendingSettings 在窗口建好后打开设置窗口。
func (a *app) pendingSettings() {
	if a.wantSettings && a.win != nil {
		a.wantSettings = false
		a.openSettings()
	}
}

// shortcuts 注册快捷键：⌘R 刷新、⌘K 连接、⌘F 搜索、Esc 关闭连接页。
func (a *app) shortcuts(c *ui.Context) {
	c.OnShortcut(ui.Cmd, ui.KeyR, a.refreshDevices)
	c.OnShortcut(ui.Cmd, ui.KeyK, a.openConnect)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() { a.focusSearch = true })
	c.OnShortcut(0, ui.KeyEscape, func() {
		if a.conn == nil {
			return
		}
		if a.conn.pairOpen {
			a.conn.pairOpen = false
			return
		}
		a.conn = nil
		if len(a.devices) > 0 {
			a.selected = a.devices[0].ID
		}
	})
}

// topPad 给窗口控制按钮（红绿灯或 Windows 的标题栏按钮）留出高度。
func topPad(c *ui.Context) float32 {
	bar := c.TitleBar()
	h := float32(38)
	if bar.Height > 0 && bar.Height+12 > h {
		h = bar.Height + 12
	}
	return h
}

// sidebar 是左边的一列：品牌、搜索、设备列表、服务器状态、设置。
func (a *app) sidebar(c *ui.Context) {
	p := a.pal
	side := ui.Column(c).Width(272).Shrink(0).Background(p.sidebar).
		BorderWidth(0, 0, 0, 1).BorderColor(p.hairline).
		Padding(topPad(c), 14, 12, 14).Gap(10).DragWindow()
	side.Children(func() {
		a.brandRow(c)
		a.searchField(c)
		a.deviceSection(c)
		a.serverFooter(c)
	})
}

// brandRow 是侧边栏顶部的名字，也是拖动窗口的区域。
func (a *app) brandRow(c *ui.Context) {
	p := a.pal
	row := ui.Row(c).Gap(10).AlignItems(ui.Center).DragWindow()
	row.Children(func() {
		tile := ui.Box(c).Size(34, 34).Radius(10).Center().
			LinearGradient(ui.LinearGradient{From: p.accent, To: p.accent.Mix(ui.Hex("#7c5cff"), 0.55), Angle: 150, Oklab: true})
		tile.Shadow(0, 4, 12, -4, p.accent.Alpha(0.8))
		tile.Children(func() { ui.Icon(c, icRobot).Size(19, 19).TextColor(ui.Hex("#ffffff")) })
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, appName).FontSize(15).Bold().TextColor(p.text)
			ui.Text(c, "Android 设备管理器").FontSize(11.5).TextColor(p.muted)
		})
	})
}

// searchField 按名字、型号或序列号过滤设备。
func (a *app) searchField(c *ui.Context) {
	p := a.pal
	field := ui.Row(c).Height(32).Padding(0, 10).Gap(7).Radius(9).AlignItems(ui.Center).
		Background(p.cardSoft).Border(1, p.hairline)
	field.Children(func() {
		ui.Icon(c, icSearch).Size(14, 14).TextColor(p.faint)
		in := ui.TextInputBase(c, &a.search).Fill().FontSize(12.5).Placeholder("搜索设备、型号、序列号").
			Label("搜索设备").TextColor(p.text)
		if a.focusSearch {
			in.Bind(&a.searchBox)
			a.searchBox.Focus(c)
			a.focusSearch = false
		}
	})
}

// filteredDevices 返回符合搜索词的设备。
func (a *app) filteredDevices() []*device {
	q := strings.ToLower(strings.TrimSpace(a.search))
	if q == "" {
		return a.devices
	}
	var out []*device
	for _, d := range a.devices {
		hay := strings.ToLower(d.label() + " " + d.brand() + " " + strings.Join(d.Serials, " ") + " " + d.ID)
		if strings.Contains(hay, q) {
			out = append(out, d)
		}
	}
	return out
}

// deviceSection 是“设备”标题、刷新按钮和列表。
func (a *app) deviceSection(c *ui.Context) {
	p := a.pal
	head := ui.Row(c).Height(32).AlignItems(ui.Center).Gap(8).Margin(6, 0, 2, 0)
	head.Children(func() {
		ui.Text(c, "设备").FontSize(11.5).Bold().TextColor(p.faint)
		if n := len(a.devices); n > 0 {
			ui.Row(c).Height(18).Padding(0, 6).Radius(999).Background(p.hover).Center().
				Children(func() { ui.Text(c, fmt.Sprint(n)).FontSize(10.5).TextColor(p.muted) })
		}
		ui.Spacer(c)
		// 固定 32×32，转圈和按钮同尺寸，刷新时这一行不会上下跳。
		ui.Box(c).Size(32, 32).Center().Children(func() {
			if a.refreshing.Load() && a.manualRefresh.Load() {
				ui.Spinner(c).Size(16, 16)
				return
			}
			if a.iconButton(c, *icRefresh, "刷新设备", p.muted).Clicked() {
				a.refreshDevices()
			}
		})
	})

	list := ui.Scroll(c).Grow(1).Gap(4).TrackScroll(&a.navScroll)
	list.Children(func() {
		devices := a.filteredDevices()
		if len(devices) == 0 {
			a.sidebarEmpty(c)
		}
		for _, d := range devices {
			a.deviceRow(c, d)
		}
	})

	connect := ui.ButtonBase(c).Height(36).Padding(0, 10).Gap(9).Radius(9).
		AlignItems(ui.Center).Label("连接新设备")
	if connect.Hovered() {
		connect.Background(p.hover)
	}
	connect.Children(func() {
		ui.Box(c).Size(26, 26).Radius(8).Center().Background(p.tint).
			Children(func() { ui.Icon(c, icWifi).Size(14, 14).TextColor(p.accent) })
		ui.Text(c, "连接新设备").FontSize(13).TextColor(p.text)
		ui.Spacer(c)
		ui.Text(c, "⌘K").FontSize(11).TextColor(p.faint)
	})
	if connect.Clicked() {
		a.openConnect()
	}
}

// sidebarEmpty 是设备列表为空时的引导。
func (a *app) sidebarEmpty(c *ui.Context) {
	p := a.pal
	ui.Column(c).Padding(14, 4).Gap(6).Children(func() {
		ui.Text(c, "还没有发现设备").FontSize(13).TextColor(p.text)
		ui.Text(c, "打开手机的开发者选项和 USB 调试；点右上角刷新会重新扫描并连回上次的无线设备。").FontSize(12).TextColor(p.muted)
	})
}

// deviceRow 是侧边栏的一行设备。
func (a *app) deviceRow(c *ui.Context, d *device) {
	p := a.pal
	selected := a.selected == d.ID
	row := ui.ButtonBase(c).Height(58).Padding(0, 8).Gap(10).Radius(10).AlignItems(ui.Center).Label(d.label())
	switch {
	case selected:
		row.Background(p.tint)
	case row.Hovered():
		row.Background(p.hover)
	}
	row.Children(func() {
		// 图标：圆角方块 + 右下角状态点。
		tile := ui.Box(c).Size(34, 34).Radius(9).Center().Background(p.card).
			Border(1, p.hairline)
		col := p.text
		if selected {
			col = p.accent
		}
		tile.Children(func() { ui.Icon(c, icPhone).Size(17, 17).TextColor(col) })
		box := ui.Box(c).Width(34).Height(34)
		box.Children(func() {
			tile.Absolute().Left(0).Top(0)
			ui.Box(c).Absolute().Left(25).Top(25).Size(9, 9).Radius(5).Background(p.sidebar).
				Children(func() {
					ui.Box(c).Size(7, 7).Radius(4).Background(statusColor(p, d))
				})
		})

		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, d.label()).FontSize(13).FontWeight(600).TextColor(p.text).MaxLines(1)
			ui.Text(c, d.subtitle()).FontSize(11.5).TextColor(p.muted).MaxLines(1)
		})
		if selected {
			ui.Icon(c, icChevron).Size(13, 13).TextColor(p.accent)
		}
	})
	if row.Clicked() {
		a.selectDevice(d)
	}
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("重命名…").Chosen() {
			a.startRename(d)
		}
		if d.Wireless {
			if m.Item("断开无线连接").Chosen() {
				a.disconnect(d)
			}
		}
		m.Separator()
		if m.Item("拷贝序列号").Chosen() {
			mygo.Clipboard.WriteText(d.bestSerial())
			a.toast("序列号已复制")
		}
	})
}

// subtitle 是设备行的第二行字。
func (d *device) subtitle() string {
	if !d.connected() {
		return d.stateLabel() + " · " + d.bestSerial()
	}
	kind := "USB"
	if d.Wireless {
		kind = "无线"
	}
	brand := d.brand()
	if brand == "" {
		return kind + " · " + d.bestSerial()
	}
	return brand + " · " + kind
}

func statusColor(p palette, d *device) ui.Color {
	if d.connected() {
		return p.ok
	}
	if d.State == "unauthorized" {
		return p.warn
	}
	return p.faint
}

// selectDevice 选中一台设备，并预读详情。
func (a *app) selectDevice(d *device) {
	a.selected = d.ID
	a.conn = nil
	a.tab = 0
	a.portForm.open = false
	a.ensureDetails(d)
	a.redraw()
}

// serverFooter 是侧边栏底部的服务状态与设置入口。
func (a *app) serverFooter(c *ui.Context) {
	p := a.pal
	ui.Divider(c)
	row := ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(2, 2)
	row.Children(func() {
		switch {
		case a.refreshing.Load() && !a.adbOK:
			ui.Spinner(c).Size(12, 12)
		case a.adbOK:
			ui.Box(c).Size(7, 7).Radius(4).Background(p.ok)
		default:
			ui.Box(c).Size(7, 7).Radius(4).Background(p.danger)
		}
		ui.Column(c).Gap(1).Children(func() {
			text := "ADB 服务运行中"
			switch {
			case !a.adbOK && a.hasCheckedADB:
				text = "没有找到 adb"
			case !a.adbOK:
				text = "检查 adb…"
			}
			ui.Text(c, text).FontSize(12).TextColor(p.muted).MaxLines(1)
			if a.demo {
				ui.Text(c, "演示模式").FontSize(11).TextColor(p.warn)
			} else if a.adbVersion != "" {
				ui.Text(c, a.adbVersion).FontSize(11).TextColor(p.faint).MaxLines(1)
			}
		})
		ui.Spacer(c)
		if !a.adbOK && a.hasCheckedADB {
			if a.actionButton(c, nil, "启动", true).Clicked() {
				a.startServer()
			}
		}
		if a.iconButton(c, *icSettings, "设置", p.muted).Clicked() {
			a.openSettings()
		}
	})
}

// content 是右边的内容区：设备详情、连接页或欢迎页。
func (a *app) content(c *ui.Context) {
	p := a.pal
	ui.Box(c).Grow(1).Background(p.bg).Children(func() {
		switch {
		case a.conn != nil:
			a.connectPage(c)
		case a.selectedDevice() != nil:
			a.devicePage(c)
		default:
			a.welcomePage(c)
		}
	})
}

// devicePage 是选中设备后的页面：头部 + 页签 + 内容。
func (a *app) devicePage(c *ui.Context) {
	d := a.selectedDevice()
	if d == nil {
		a.welcomePage(c)
		return
	}
	p := a.pal
	ui.Column(c).Fill().Children(func() {
		a.deviceHeader(c, d)
		a.tabBar(c, d)
		ui.Scroll(c).Grow(1).TrackScroll(&a.pageScroll).Children(func() {
			ui.Column(c).Padding(6, 24, 28, 24).Gap(16).Children(func() {
				switch a.tab {
				case 0:
					a.overview(c, d)
				case 1:
					a.tools(c, d)
				case 2:
					a.appsPage(c, d)
				case 3:
					a.portsPage(c, d)
				case 4:
					a.powerPage(c, d)
				case 5:
					a.mirrorPage(c, d)
				}
			})
		})
	})
	_ = p
}

// deviceHeader 是设备的大标题：图标、名字、状态、连接方式和常用动作。
func (a *app) deviceHeader(c *ui.Context, d *device) {
	p := a.pal
	head := ui.Row(c).AlignItems(ui.Center).Gap(16).Padding(topPad(c)+4, 24, 16, 24).DragWindow()
	head.Children(func() {
		tile := ui.Box(c).Size(62, 62).Radius(18).Center()
		if d.connected() {
			tile.LinearGradient(ui.LinearGradient{From: p.accent.Alpha(0.16), To: p.accent.Alpha(0.04), Angle: 150, Oklab: true})
		} else {
			tile.Background(p.cardSoft)
		}
		tile.Children(func() { ui.Icon(c, icPhone).Size(30, 30).TextColor(colorOr(p, d)) })

		ui.Column(c).Gap(5).Grow(1).Children(func() {
			row := ui.Row(c).Gap(8).AlignItems(ui.Center)
			row.Children(func() {
				if a.renaming && a.selected == d.ID {
					in := ui.TextInput(c, &a.renameText).Width(220).Height(28).FontSize(18).Label("设备名称")
					if in.Submitted() {
						a.commitRename(d)
					}
					if a.iconButton(c, *icCheck, "保存名称", p.accent).Clicked() {
						a.commitRename(d)
					}
					if a.iconButton(c, *icClose, "取消重命名", p.muted).Clicked() {
						a.renaming = false
					}
				} else {
					ui.Text(c, d.label()).FontSize(24).Bold().TextColor(p.text).SingleLine()
					if a.iconButton(c, *icEdit, "重命名设备", p.faint).Clicked() {
						a.startRename(d)
					}
				}
				ui.Spacer(c)
				ui.Row(c).Gap(6).Children(func() {
					ui.Row(c).Height(22).Padding(0, 9).Radius(999).Gap(5).Center().
						Background(p.ok.Alpha(0.14)).Children(func() {
						ui.Box(c).Size(6, 6).Radius(3).Background(statusColor(p, d))
						ui.Text(c, d.stateLabel()).FontSize(11.5).TextColor(statusColor(p, d))
					})
					conn := "USB"
					if d.Wireless {
						conn = "无线调试"
						if ip, port := d.ipPort(); ip != "" {
							conn = fmt.Sprintf("无线 · %s:%d", ip, port)
						}
					}
					ui.Row(c).Height(22).Padding(0, 9).Radius(999).Gap(5).Center().Background(p.hover).
						Children(func() {
							if d.Wireless {
								ui.Icon(c, icWifi).Size(12, 12).TextColor(p.muted)
							} else {
								ui.Icon(c, icUsb).Size(12, 12).TextColor(p.muted)
							}
							ui.Text(c, conn).FontSize(11.5).TextColor(p.muted)
						})
				})
			})
			sub := []string{}
			if d.brand() != "" {
				sub = append(sub, d.brand())
			}
			if d.Props.Android != "" {
				sub = append(sub, "Android "+d.Props.Android)
			}
			if d.Props.SDK != "" {
				sub = append(sub, "SDK "+d.Props.SDK)
			}
			ui.Text(c, strings.Join(sub, " · ")).FontSize(13).TextColor(p.muted).MaxLines(1)
			ui.Text(c, d.bestSerial()).FontSize(11.5).TextColor(p.faint).Font("monospace").MaxLines(1)
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if !d.connected() {
				if d.Wireless {
					if a.actionButton(c, icRefresh, "重新连接", true).Clicked() {
						a.reconnect(d)
					}
				}
			} else {
				if a.iconButton(c, *icCamera, "截图", p.muted).Clicked() {
					a.takeScreenshot(d, false)
				}
				if a.iconButton(c, *icDownload, "安装 APK", p.muted).Clicked() {
					a.pickInstall(d)
				}
				if a.actionButton(c, icMonitor, "镜像", false).Clicked() {
					a.startMirror(d)
				}
				a.moreMenu(c, d)
			}
		})
	})
}

func colorOr(p palette, d *device) ui.Color {
	if d.connected() {
		return p.accent
	}
	return p.faint
}

// moreMenu 是设备头部的“更多”。
func (a *app) moreMenu(c *ui.Context, d *device) {
	p := a.pal
	b := a.iconButton(c, *icMore, "更多操作", p.muted)
	b.Menu(func(m *ui.Menu) {
		if m.Item("刷新信息").Chosen() {
			a.refreshOne(d)
		}
		if m.Item("截图到剪贴板").Chosen() {
			a.takeScreenshot(d, true)
		}
		if m.Item("打开设备设置页").Chosen() {
			a.deviceSettings(d)
		}
		if m.Item("无线调试 (TCP/IP)").Chosen() {
			a.enableTcpip(d, 5555)
		}
		m.Separator()
		if d.Wireless {
			if m.Item("断开连接").Chosen() {
				a.disconnect(d)
			}
		}
		if m.Item("重启设备").Chosen() {
			a.reboot(d, "")
		}
	})
}

// tabBar 是自绘的胶囊页签。
func (a *app) tabBar(c *ui.Context, d *device) {
	p := a.pal
	row := ui.Row(c).Gap(4).Padding(0, 24, 10, 24)
	row.Children(func() {
		for i, t := range tabDefs {
			idx := i
			b := ui.ButtonBase(c).Height(32).Padding(0, 12).Gap(7).Radius(999).
				AlignItems(ui.Center).Label(t.label).TextColor(p.muted)
			switch {
			case a.tab == idx:
				b.Background(p.tint).TextColor(p.accent)
			case b.Hovered():
				b.Background(p.hover)
			}
			if a.tab == idx {
				b.FontWeight(600)
			}
			b.Children(func() {
				ui.Icon(c, t.icon).Size(14, 14)
				ui.Text(c, t.label).FontSize(13)
			})
			if b.Clicked() {
				a.tab = idx
				switch idx {
				case 2:
					a.loadApps(d, false)
				case 3:
					a.loadForwards(d)
				}
			}
		}
		ui.Spacer(c)
		if d.connected() {
			ui.Text(c, "刷新于 "+timeAgo(d.DetailsAt)).FontSize(11.5).TextColor(p.faint)
		}
	})
}

// welcomePage 是没有选中设备时的引导页。
func (a *app) welcomePage(c *ui.Context) {
	p := a.pal
	ui.Column(c).Fill().Center().Padding(24).DragWindow().Children(func() {
		ui.Column(c).MaxWidth(520).Gap(18).Center().Children(func() {
			hero := ui.Box(c).Size(96, 96).Radius(28).Center().
				LinearGradient(ui.LinearGradient{From: p.accent.Alpha(0.18), To: p.accent.Alpha(0.04), Angle: 150, Oklab: true})
			hero.Children(func() { ui.Icon(c, icDevices).Size(44, 44).TextColor(p.accent) })
			ui.Column(c).Gap(6).Center().Children(func() {
				ui.Text(c, "连接你的 Android 设备").FontSize(26).Bold().TextColor(p.text)
				ui.Text(c, "插上 USB，或在同一 Wi-Fi 下用无线调试。").FontSize(13.5).TextColor(p.muted)
			})
			steps := []string{"在手机上打开「开发者选项」和「USB 调试」", "用数据线连接电脑，手机弹窗点允许", "也可以打开「无线调试」，用配对码连进来"}
			ui.Column(c).Gap(10).Width(420).Children(func() {
				for i, s := range steps {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(22, 22).Radius(11).Center().Background(p.tint).
							Children(func() { ui.Text(c, fmt.Sprint(i+1)).FontSize(11).Bold().TextColor(p.accent) })
						ui.Text(c, s).FontSize(13).TextColor(p.muted)
					})
				}
			})
			ui.Row(c).Gap(10).Children(func() {
				if a.actionButton(c, icWifi, "扫描无线设备", true).Clicked() {
					a.openConnect()
				}
				if a.actionButton(c, icRefresh, "刷新设备", false).Clicked() {
					a.refreshDevices()
				}
			})
		})
	})
}

// timeAgo 是“刚刚 / 3 分钟前”。
func timeAgo(t time.Time) string {
	if t.IsZero() {
		return "尚未刷新"
	}
	d := time.Since(t)
	switch {
	case d < 10*time.Second:
		return "刚刚"
	case d < time.Minute:
		return fmt.Sprintf("%d 秒前", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	default:
		return t.Format("15:04")
	}
}

// osLabel 是平台名，用于“关于”。
var osLabel = func() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	}
	return runtime.GOOS
}()
