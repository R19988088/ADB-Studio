package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// mirrorPage 是“镜像”页：介绍、参数和启动按钮。
func (a *app) mirrorPage(c *ui.Context, d *device) {
	p := a.pal
	open := a.mirrors[d.ID]
	a.card(c, "屏幕镜像", "在电脑上看到手机画面，点击、滑动都能直接操作", func() {
		ui.Row(c).Gap(18).AlignItems(ui.Center).Children(func() {
			tile := ui.Box(c).Size(72, 72).Radius(20).Center().
				LinearGradient(ui.LinearGradient{From: p.accent.Alpha(0.2), To: p.accent.Alpha(0.04), Angle: 150, Oklab: true})
			tile.Children(func() { ui.Icon(c, icMonitor).Size(34, 34).TextColor(p.accent) })
			ui.Column(c).Gap(4).Grow(1).Children(func() {
				ui.Text(c, fmt.Sprintf("%d × %d", d.Screen.Width, d.Screen.Height)).FontSize(20).Bold().TextColor(p.text)
				ui.Text(c, "实时画面 · 点击 / 滑动控制 · 支持文字输入").FontSize(12.5).TextColor(p.muted)
			})
		})
		ui.Row(c).Gap(8).Children(func() {
			if open != nil {
				if a.actionButton(c, icMonitor, "聚焦镜像窗口", true).Clicked() && a.mirrorWin != nil {
					a.mirrorWin.Focus()
				}
				if a.actionButton(c, icStop, "停止镜像", false).Clicked() {
					open.stop()
				}
			} else {
				if a.actionButton(c, icPlay, "开始镜像", true).Clicked() {
					a.startMirror(d)
				}
				if a.actionButton(c, icSettings, "镜像设置", false).Clicked() {
					a.openSettings()
					a.settingsTab = 2
				}
			}
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d fps · 长边上限 %s", a.settings.MirrorFPS, sideLabel(a.settings.MirrorMaxSide))).
				FontSize(11.5).TextColor(p.faint)
		})
	})

	ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
		a.card(c, "操作方式", "", func() {
			for _, s := range []string{
				"单击画面 = 手机上的点击",
				"按住拖动 = 滑动，松手时发送",
				"顶部按钮 = 返回、主页、多任务、电源",
				"底部输入框 = 把文字打进手机当前输入框",
			} {
				ui.Row(c).Gap(8).Children(func() {
					ui.Icon(c, icCheck).Size(12, 12).TextColor(p.ok)
					ui.Text(c, s).FontSize(12).TextColor(p.muted)
				})
			}
		}).Grow(1).Basis(0)

		a.card(c, "为什么不是 60fps", "", func() {
			ui.Text(c, "镜像用 adb 截图轮询实现：任何设备、任何 Android 版本都能用，不用往手机里装 scrcpy-server。").
				FontSize(12).TextColor(p.muted).MaxLines(3)
			ui.Text(c, "代价是帧率受截图速度限制。需要高帧率打游戏时，还是用 scrcpy；这个窗口负责看消息、点按钮、截屏。").
				FontSize(11.5).TextColor(p.faint).MaxLines(3)
		}).Grow(1).Basis(0)
	})
}

func sideLabel(side int) string {
	if side == 0 {
		return "原始"
	}
	return fmt.Sprintf("%d px", side)
}
