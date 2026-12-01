package app

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"adbstudio/internal/adb"
	"adbstudio/internal/store"
)

// portsPage 是“端口”页：reverse 转发与预设。
func (a *app) portsPage(c *ui.Context, d *device) {
	p := a.pal
	if !d.connected() {
		a.card(c, "端口转发", "", func() {
			ui.Text(c, "设备离线，连上之后才能建立转发。").FontSize(13).TextColor(p.muted)
		})
		return
	}
	a.loadForwards(d)
	list := a.forwards[d.ID]

	a.card(c, "端口转发", "把设备上的端口映射到电脑，常用在 React Native、Expo、Web 调试", func() {
		switch {
		case a.forwardsLoading[d.ID] && len(list) == 0:
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Size(14, 14)
				ui.Text(c, "正在读取转发…").FontSize(12.5).TextColor(p.muted)
			})
		case a.forwardsErr[d.ID] != "":
			ui.Text(c, a.forwardsErr[d.ID]).FontSize(12.5).TextColor(p.warn)
		case len(list) == 0:
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "还没有转发规则").FontSize(13).TextColor(p.text)
				ui.Text(c, "添加一条：设备 8081 → 本机 8081，就能在手机里访问电脑上的开发服务器。").
					FontSize(12).TextColor(p.muted)
			})
		default:
			ui.Column(c).Gap(6).Children(func() {
				for _, f := range list {
					fw := f
					row := ui.Row(c).Height(46).Padding(0, 10).Gap(10).Radius(9).AlignItems(ui.Center).
						Background(p.cardSoft).Border(1, p.hairline)
					row.Children(func() {
						ui.Icon(c, icNetwork).Size(16, 16).TextColor(p.accent)
						ui.Column(c).Gap(1).Grow(1).Children(func() {
							ui.Text(c, fmt.Sprintf("设备 %d  →  本机 %d", fw.DevicePort, fw.LocalPort)).
								FontSize(13).TextColor(p.text)
							ui.Text(c, fmt.Sprintf("adb reverse tcp:%d tcp:%d", fw.DevicePort, fw.LocalPort)).
								FontSize(11).TextColor(p.faint).Font("monospace")
						})
						if a.iconButton(c, *icCopy, "复制命令", p.muted).Clicked() {
							mygo.Clipboard.WriteText(fmt.Sprintf("adb reverse tcp:%d tcp:%d", fw.DevicePort, fw.LocalPort))
							a.toast("命令已复制")
						}
						if a.iconButton(c, *icTrash, "删除转发", p.danger).Clicked() {
							a.removeForward(d, fw.DevicePort)
						}
					})
				}
			})
		}
		if len(list) > 0 {
			ui.Row(c).Children(func() {
				ui.Spacer(c)
				if a.actionButton(c, nil, "全部删除", false).Clicked() {
					a.removeAllForwards(d)
				}
			})
		}
	})

	// 添加转发。
	a.card(c, "添加转发", "设备端口和本机端口可以不同", func() {
		ui.Row(c).Gap(10).AlignItems(ui.End).Wrap().Children(func() {
			ui.Column(c).Gap(5).Width(130).Children(func() {
				a.fieldLabel(c, "设备端口")
				ui.TextInput(c, &a.portForm.devicePort).Height(32).FontSize(13).Placeholder("8081").Label("设备端口")
			})
			ui.Column(c).Gap(5).Width(130).Children(func() {
				a.fieldLabel(c, "本机端口")
				ui.TextInput(c, &a.portForm.localPort).Height(32).FontSize(13).Placeholder("留空则相同").Label("本机端口")
			})
			ui.Column(c).Gap(5).Grow(1).Basis(160).Children(func() {
				a.fieldLabel(c, "备注（可选）")
				ui.TextInput(c, &a.portForm.name).Height(32).FontSize(13).Placeholder("例如 Metro").Label("备注")
			})
			if a.actionButton(c, icPlus, "添加", true).Clicked() {
				a.addForward(d)
			}
		})
		a.switchRow(c, "同时保存为预设", "下次连接这台设备时可以自动应用", &a.portForm.preset)
		if a.portForm.err != "" {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icAlert).Size(14, 14).TextColor(p.warn)
				ui.Text(c, a.portForm.err).FontSize(12).TextColor(p.warn)
			})
		}
	})

	// 预设。
	presets := a.presets(d)
	a.card(c, "这台设备的预设", "保存常用的端口组合，连上就能用", func() {
		if len(presets) == 0 {
			ui.Text(c, "还没有预设。添加转发时勾选“保存为预设”即可。").FontSize(12.5).TextColor(p.muted)
			if a.actionButton(c, icPlus, "新建预设", false).Clicked() {
				a.editPreset(d, store.Preset{ID: ""})
			}
			return
		}
		ui.Column(c).Gap(6).Children(func() {
			for _, pr := range presets {
				preset := pr
				auto := preset.AutoApply
				row := ui.Row(c).Height(46).Padding(0, 10).Gap(10).Radius(9).AlignItems(ui.Center).
					Background(p.cardSoft).Border(1, p.hairline)
				row.Children(func() {
					ui.Icon(c, icLink).Size(16, 16).TextColor(p.muted)
					ui.Column(c).Gap(1).Grow(1).Children(func() {
						ui.Text(c, preset.Label()).FontSize(13).TextColor(p.text).MaxLines(1)
						ui.Text(c, fmt.Sprintf("设备 %d → 本机 %d", preset.DevicePort, preset.LocalPort)).
							FontSize(11).TextColor(p.faint)
					})
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "自动").FontSize(11).TextColor(p.muted)
						if ui.Switch(c, &auto).Changed() {
							preset.AutoApply = auto
							if a.store != nil {
								_ = a.store.UpdatePreset(d.ID, preset)
							}
						}
					})
					if a.actionButton(c, nil, "应用", false).Clicked() {
						a.applyPreset(d, preset)
					}
					if a.iconButton(c, *icEdit, "编辑预设", p.muted).Clicked() {
						a.editPreset(d, preset)
					}
					if a.iconButton(c, *icTrash, "删除预设", p.danger).Clicked() {
						if a.store != nil {
							_ = a.store.RemovePreset(d.ID, preset.ID)
						}
						a.toast("预设已删除")
					}
				})
			}
		})
		ui.Row(c).Children(func() {
			ui.Spacer(c)
			if a.actionButton(c, icPlus, "新建预设", false).Clicked() {
				a.editPreset(d, store.Preset{ID: ""})
			}
		})
	})

	if a.presetForm.open {
		a.presetOverlay(c, d)
	}
}

func (a *app) fieldLabel(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(11).TextColor(a.pal.faint)
}

// applyPreset 立即建立一条预设的转发。
func (a *app) applyPreset(d *device, p store.Preset) {
	if a.demo {
		a.forwards[d.ID] = append(a.forwards[d.ID], adb.Forward{DevicePort: p.DevicePort, LocalPort: p.LocalPort})
		a.toast("已应用预设（演示）")
		return
	}
	serial := d.bestSerial()
	go func() {
		err := a.cli.AddReverse(serial, p.DevicePort, p.LocalPort)
		a.post(func() {
			if err != nil {
				a.toast("应用预设失败：" + err.Error())
				return
			}
			a.toast(fmt.Sprintf("已应用 %s", p.Label()))
			a.forwards[d.ID] = nil
			a.forwardsLoading[d.ID] = false
			a.loadForwards(d)
		})
	}()
}

// removeAllForwards 删除所有转发。
func (a *app) removeAllForwards(d *device) {
	if a.demo {
		a.forwards[d.ID] = nil
		return
	}
	serial := d.bestSerial()
	go func() {
		if err := a.cli.RemoveAllReverse(serial); err != nil {
			a.post(func() { a.toast("删除失败：" + err.Error()) })
			return
		}
		a.post(func() {
			a.forwards[d.ID] = nil
			a.loadForwards(d)
			a.toast("已删除全部转发")
		})
	}()
}

// presetOverlay 是编辑预设的小弹层。
func (a *app) presetOverlay(c *ui.Context, d *device) {
	p := a.pal
	ui.Overlay(c, func() {
		panel := ui.Column(c).Width(380).Padding(20).Gap(14).Radius(16).Background(p.card).
			Border(1, p.hairline)
		if !p.dark {
			panel.Shadow(0, 18, 50, -10, ui.RGBA(0, 0, 0, 0.25))
		}
		panel.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "端口预设").FontSize(16).Bold().TextColor(p.text)
				ui.Spacer(c)
				if a.iconButton(c, *icClose, "关闭", p.muted).Clicked() {
					a.presetForm = presetForm{}
				}
			})
			ui.Column(c).Gap(5).Children(func() {
				a.fieldLabel(c, "名称")
				ui.TextInput(c, &a.presetForm.name).Height(32).FontSize(13).Placeholder("例如 React Native")
			})
			ui.Row(c).Gap(10).Children(func() {
				ui.Column(c).Gap(5).Grow(1).Children(func() {
					a.fieldLabel(c, "设备端口")
					ui.TextInput(c, &a.presetForm.dport).Height(32).FontSize(13).Placeholder("8081")
				})
				ui.Column(c).Gap(5).Grow(1).Children(func() {
					a.fieldLabel(c, "本机端口")
					ui.TextInput(c, &a.presetForm.lport).Height(32).FontSize(13).Placeholder("8081")
				})
			})
			a.switchRow(c, "连接时自动应用", "设备一插上就建立这条转发", &a.presetForm.auto)
			if a.presetForm.err != "" {
				ui.Text(c, a.presetForm.err).FontSize(12).TextColor(p.warn)
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.Spacer(c)
				if a.actionButton(c, nil, "取消", false).Clicked() {
					a.presetForm = presetForm{}
				}
				if a.actionButton(c, nil, "保存", true).Clicked() {
					a.savePreset(d)
				}
			})
		})
	})
}
