package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"adbstudio/internal/adb"
)

// meter 是一条细进度条。
func (a *app) meter(c *ui.Context, frac float64, color ui.Color) ui.Element {
	p := a.pal
	return ui.Box(c).Height(6).Radius(3).Background(p.hover).Draw(func(pt *ui.Painter, r ui.Rect) {
		w := float32(frac) * r.W
		if w > 1 {
			pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, color, 3)
		}
	})
}

// overview 是“概览”页。
func (a *app) overview(c *ui.Context, d *device) {
	p := a.pal
	a.ensureDetails(d)

	// 设备信息：两列六格。
	a.card(c, "设备信息", "从设备上读到的硬件与系统信息", func() {
		rows := [][2][2]string{
			{{"型号", valueOr(d.Props.Model, d.Primary.Model)}, {"品牌", d.brand()}},
			{{"Android 版本", valueOr(d.Props.Android, "—")}, {"SDK", valueOr(d.Props.SDK, "—")}},
			{{"序列号", serialText(d)}, {"设备代号", valueOr(d.Props.Device, "—")}},
			{{"CPU 架构", valueOr(d.Props.ABI, "—")}, {"连接方式", connText(d)}},
		}
		ui.Column(c).Gap(10).Children(func() {
			for _, r := range rows {
				ui.Row(c).Gap(10).Children(func() {
					a.infoTile(c, r[0][0], r[0][1]).Grow(1)
					a.infoTile(c, r[1][0], r[1][1]).Grow(1)
				})
			}
		})
	})

	// 屏幕 + 电池。
	ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
		scr := a.card(c, "屏幕", "当前显示参数", func() {
			ui.Text(c, screenValue(d)).FontSize(22).Bold().TextColor(p.text)
			ui.Row(c).Gap(10).Children(func() {
				a.infoTile(c, "像素密度", fmt.Sprintf("%d dpi", d.Screen.Density)).Grow(1)
				a.infoTile(c, "逻辑尺寸", dpText(d)).Grow(1)
			})
		})
		scr.Grow(1).Basis(0)

		bat := a.card(c, "电池", "电量与温度", func() {
			if !d.connected() {
				ui.Text(c, "设备离线").FontSize(13).TextColor(p.muted)
				return
			}
			lv := d.Battery.Level
			ui.Row(c).AlignItems(ui.End).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("%d%%", lv)).FontSize(24).Bold().TextColor(p.text)
				ui.Text(c, d.Battery.StatusLabel()).FontSize(12).TextColor(p.muted)
			})
			a.meter(c, float64(lv)/100, batteryColor(p, lv))
			ui.Row(c).Gap(10).Children(func() {
				a.infoTile(c, "温度", fmt.Sprintf("%d ℃", d.Battery.Temperature)).Grow(1)
				a.infoTile(c, "电压", fmt.Sprintf("%d mV", d.Battery.Voltage)).Grow(1)
			})
		})
		bat.Grow(1).Basis(0)
	})

	// 存储 + 内存。
	ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
		st := a.card(c, "存储", "内部数据分区 /data", func() {
			if d.Storage.TotalKB == 0 {
				ui.Text(c, "没有读到存储信息").FontSize(13).TextColor(p.muted)
				return
			}
			ui.Row(c).AlignItems(ui.End).Gap(6).Children(func() {
				ui.Text(c, gb(d.Storage.UsedKB)).FontSize(21).Bold().TextColor(p.text)
				ui.Text(c, "/ "+gb(d.Storage.TotalKB)).FontSize(12.5).TextColor(p.muted)
			})
			a.meter(c, pct(float64(d.Storage.UsedKB), float64(d.Storage.TotalKB)), p.accent)
			ui.Text(c, fmt.Sprintf("可用 %s · 已用 %d%%", gb(d.Storage.FreeKB), d.Storage.UsedPercent())).
				FontSize(12).TextColor(p.muted)
		})
		st.Grow(1).Basis(0)

		mem := a.card(c, "内存", "RAM 占用", func() {
			if d.Memory.TotalKB == 0 {
				ui.Text(c, "没有读到内存信息").FontSize(13).TextColor(p.muted)
				return
			}
			used := d.Memory.TotalKB - d.Memory.AvailableKB
			ui.Row(c).AlignItems(ui.End).Gap(6).Children(func() {
				ui.Text(c, gb(used)).FontSize(21).Bold().TextColor(p.text)
				ui.Text(c, "/ "+gb(d.Memory.TotalKB)).FontSize(12.5).TextColor(p.muted)
			})
			a.meter(c, pct(float64(used), float64(d.Memory.TotalKB)), p.accent)
			ui.Text(c, fmt.Sprintf("可用 %s", gb(d.Memory.AvailableKB))).FontSize(12).TextColor(p.muted)
		})
		mem.Grow(1).Basis(0)
	})
}

// serialText 优先显示硬件序列号；无线设备在 adb 里只有 IP:port，
// 但 ro.serialno 才是用户认得的那串。
func serialText(d *device) string {
	if d.Props.SerialNo != "" {
		return d.Props.SerialNo
	}
	return d.bestSerial()
}

func screenValue(d *device) string {
	if d.Screen.Width == 0 {
		return "未知"
	}
	return fmt.Sprintf("%d × %d", d.Screen.Width, d.Screen.Height)
}

// dpText 把物理像素换成 Android 的 dp 尺寸（dpi 以 160 为基准）。
func dpText(d *device) string {
	if d.Screen.Width == 0 || d.Screen.Density == 0 {
		return "—"
	}
	scale := float64(d.Screen.Density) / 160
	return fmt.Sprintf("%.0f × %.0f dp", float64(d.Screen.Width)/scale, float64(d.Screen.Height)/scale)
}

func connText(d *device) string {
	if d.Wireless {
		if ip, port := d.ipPort(); ip != "" {
			return fmt.Sprintf("无线 %s:%d", ip, port)
		}
		return "无线调试"
	}
	return "USB"
}

func batteryColor(p palette, level int) ui.Color {
	switch {
	case level <= 15:
		return p.danger
	case level <= 40:
		return p.warn
	default:
		return p.ok
	}
}

// tools 是“工具”页：截图、输入文字、按键、无线调试。
func (a *app) tools(c *ui.Context, d *device) {
	p := a.pal
	on := d.connected()

	ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
		shot := a.card(c, "截图", "把设备当前画面存下来", func() {
			ui.Row(c).Gap(8).Children(func() {
				if a.actionButton(c, icClipboard, "复制到剪贴板", true).Clicked() && on {
					a.takeScreenshot(d, true)
				}
				if a.actionButton(c, icDownload, "另存为…", false).Clicked() && on {
					a.saveScreenshotAs(d)
				}
			})
			ui.Text(c, "默认保存目录："+shortPath(a.screenshotDir())+"（可在设置里改）").
				FontSize(11.5).TextColor(p.faint).MaxLines(2)
		})
		shot.Grow(1).Basis(0)

		keys := a.card(c, "快捷按键", "常用的系统导航键", func() {
			keyDefs := []struct {
				icon *ui.SVG
				key  adb.KeyCode
				name string
			}{
				{icBack, adb.KeyBack, "返回"},
				{icHome, adb.KeyHome, "主页"},
				{icMenu, adb.KeyMenu, "菜单"},
				{icReturn, adb.KeyEnter, "回车"},
			}
			ui.Row(c).Gap(8).Children(func() {
				for _, k := range keyDefs {
					kid := k
					b := ui.ButtonBase(c).Width(64).Height(60).Radius(12).Center().Gap(4).
						Background(p.cardSoft).Border(1, p.hairline).Label(k.name)
					if b.Hovered() {
						b.Background(p.hover)
					}
					b.Children(func() {
						ui.Icon(c, kid.icon).Size(18, 18).TextColor(p.text)
						ui.Text(c, kid.name).FontSize(11.5).TextColor(p.muted)
					})
					if b.Clicked() && on {
						a.sendKey(d, kid.key, kid.name)
					}
				}
			})
		})
		keys.Grow(1).Basis(0)
	})

	// 文字输入。
	a.card(c, "输入文字", "把一段文字打进设备上正在输入的框", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			in := ui.TextInput(c, &a.textDraft).Fill().Height(34).FontSize(13).
				Placeholder("例如：你好，设备").Label("要发送的文字")
			btn := a.actionButton(c, icSend, "发送", true)
			btn.Shrink(0)
			if (in.Submitted() || btn.Clicked()) && on {
				a.sendText(d, a.textDraft, int(a.textDelay))
				a.textDraft = ""
			}
		})
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "逐字间隔").FontSize(12).TextColor(p.muted)
			ui.Slider(c, &a.textDelay, 0, 300).Width(220)
			ui.Text(c, fmt.Sprintf("%d ms", int(a.textDelay))).FontSize(12).TextColor(p.faint).Width(64)
		})
		ui.Text(c, "中文和表情需要设备安装 ADBKeyboard 才能输入；纯英文和数字可以用所有设备。").
			FontSize(11.5).TextColor(p.faint).MaxLines(2)
	})

	// 无线调试。
	a.card(c, "无线调试", "adb tcpip，让设备可以在 Wi-Fi 上被连接", func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "端口").FontSize(12.5).TextColor(p.muted)
			ui.TextInput(c, &a.tcpipPort).Width(110).Height(32).FontSize(13).Label("TCP/IP 端口")
			if a.actionButton(c, icWifi, "开启无线调试", false).Clicked() && on {
				port := 5555
				fmt.Sscanf(a.tcpipPort, "%d", &port)
				a.enableTcpip(d, port)
			}
			ui.Spacer(c)
		})
		ui.Text(c, "开启后拔掉数据线，在“连接新设备”里填 手机IP:端口 即可。").
			FontSize(11.5).TextColor(p.faint).MaxLines(2)
	})
}

// powerPage 是“电源”页：重启到不同模式、关机与屏幕控制。
func (a *app) powerPage(c *ui.Context, d *device) {
	p := a.pal
	on := d.connected()

	modes := []struct {
		icon  *ui.SVG
		title string
		desc  string
		mode  string
	}{
		{icRestart, "正常重启", "重新启动 Android 系统", ""},
		{icWrench, "Recovery", "进入恢复模式", "recovery"},
		{icTerminal, "Bootloader", "进入引导程序", "bootloader"},
		{icUsb, "Fastboot", "进入 fastboot 模式", "fastboot"},
	}
	a.card(c, "重启", "重启会断开连接，几分钟后自动回来", func() {
		ui.Row(c).Gap(10).Children(func() {
			for _, m := range modes {
				md := m
				b := ui.Column(c).Grow(1).Padding(14).Gap(8).Radius(12).
					Background(p.cardSoft).Border(1, p.hairline).Cursor(ui.CursorPointer)
				if b.Hovered() {
					b.Background(p.hover)
				}
				b.Children(func() {
					ui.Icon(c, md.icon).Size(22, 22).TextColor(p.accent)
					ui.Text(c, md.title).FontSize(13.5).FontWeight(600).TextColor(p.text)
					ui.Text(c, md.desc).FontSize(12).TextColor(p.muted)
				})
				if b.Clicked() && on {
					a.reboot(d, md.mode)
				}
			}
		})
	})

	a.card(c, "设备电源", "关机、息屏、唤醒", func() {
		ui.Row(c).Gap(10).Children(func() {
			if a.actionButton(c, icPower, "关机", false).Clicked() && on {
				a.shutdown(d)
			}
			if a.actionButton(c, icMoon, "息屏", false).Clicked() && on {
				a.sendKey(d, adb.KeySleep, "息屏")
			}
			if a.actionButton(c, icSun, "唤醒", false).Clicked() && on {
				a.sendKey(d, adb.KeyWakeUp, "唤醒")
			}
			if a.actionButton(c, icLock, "锁屏", false).Clicked() && on {
				a.sendKey(d, adb.KeyPower, "锁屏")
			}
		})
		ui.Text(c, "关机后需要长按机身电源键才能重新开机。").
			FontSize(11.5).TextColor(p.faint)
	})
}
