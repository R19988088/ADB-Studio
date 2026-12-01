package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"adbstudio/internal/adb"
)

// hostGroup 把一个 IP 上的无线调试服务合成一行。
type hostGroup struct {
	host     string
	connects []adb.MDNSService
	pair     *adb.MDNSService
}

func groupServices(list []adb.MDNSService) []*hostGroup {
	m := map[string]*hostGroup{}
	for i := range list {
		s := list[i]
		g := m[s.Host]
		if g == nil {
			g = &hostGroup{host: s.Host}
			m[s.Host] = g
		}
		if s.PairPort() {
			g.pair = &s
		} else if s.ConnectPort() {
			g.connects = append(g.connects, s)
		}
	}
	var out []*hostGroup
	for _, g := range m {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].host < out[j].host })
	return out
}

// connectPage 是“连接新设备”页面：附近的无线调试设备 + 手动连接与配对。
func (a *app) connectPage(c *ui.Context) {
	p := a.pal
	if a.conn == nil {
		a.conn = &connectState{}
	}
	conn := a.conn

	ui.Column(c).Fill().Padding(topPad(c)+4, 24, 20, 24).Gap(16).DragWindow().Children(func() {
		// 标题行。
		ui.Row(c).AlignItems(ui.Center).Gap(10).DragWindow().Children(func() {
			if a.iconButton(c, *icBack, "返回设备", p.muted).Clicked() {
				a.conn = nil
				if len(a.devices) > 0 {
					a.selected = a.devices[0].ID
				}
			}
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, "连接新设备").FontSize(24).Bold().TextColor(p.text)
				ui.Text(c, "同一个 Wi-Fi 下，用无线调试配对，不用数据线").FontSize(13).TextColor(p.muted)
			})
			ui.Spacer(c)
			if a.actionButton(c, icScan, "重新扫描", false).Clicked() {
				a.scan()
			}
		})

		ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
			// 附近设备。
			left := ui.Column(c).Gap(24).Children(func() {
				a.card(c, "附近的设备", scanSubtitle(conn), func() {
					if conn.scanning {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Spinner(c).Size(14, 14)
							ui.Text(c, "正在用 mDNS 搜索…").FontSize(12.5).TextColor(p.muted)
						})
						return
					}
					groups := groupServices(conn.services)
					if conn.err != "" {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, icAlert).Size(15, 15).TextColor(p.warn)
							ui.Text(c, conn.err).FontSize(12).TextColor(p.warn).MaxLines(3)
						})
					}
					if len(groups) == 0 {
						ui.Column(c).Gap(6).Padding(12, 0).Children(func() {
							ui.Text(c, "没有发现可连接的设备").FontSize(13).TextColor(p.text)
							ui.Text(c, "确认手机和电脑在同一个 Wi-Fi，手机已打开「无线调试」，然后点重新扫描。").
								FontSize(12).TextColor(p.muted).MaxLines(3)
						})
						return
					}
					ui.Column(c).Gap(8).Children(func() {
						for _, g := range groups {
							a.hostRow(c, g)
						}
					})
				})

				// 提示。
				ui.Column(c).Gap(6).Padding(2, 2).Children(func() {
					ui.Text(c, "怎么打开无线调试").FontSize(12.5).Bold().TextColor(p.muted)
					for _, s := range []string{
						"设置 → 关于手机 → 连续点七次「版本号」，打开开发者选项",
						"开发者选项 → 无线调试 → 打开开关",
						"点「使用配对码配对设备」，把弹窗里的 IP、端口和 6 位配对码填到右边",
					} {
						ui.Text(c, "· "+s).FontSize(11.5).TextColor(p.faint).MaxLines(2)
					}
				})
			})
			left.Grow(1).Basis(0)

			// 手动连接。
			manual := a.card(c, "手动连接", "知道地址时可以直接填 IP:端口", func() {
				ui.Column(c).Gap(5).Children(func() {
					a.fieldLabel(c, "设备地址")
					ui.TextInput(c, &conn.manual).WidthPercent(100).Height(32).FontSize(13).
						Placeholder("192.168.1.50:5555").Label("设备地址")
				})
				if a.actionButton(c, icLink, "连接", true).Clicked() {
					addr := strings.TrimSpace(conn.manual)
					if addr == "" {
						conn.err = "请输入设备地址"
					} else {
						a.connectTo(withPort(addr, 5555))
					}
				}
				ui.Divider(c)
				ui.Text(c, "用配对码连接").FontSize(13).FontWeight(600).TextColor(p.text)
				ui.Column(c).Gap(5).Children(func() {
					a.fieldLabel(c, "配对地址 ip:端口")
					ui.TextInput(c, &conn.pairAddr).WidthPercent(100).Height(32).FontSize(13).
						Placeholder("192.168.1.50:34567").Label("配对地址")
				})
				ui.Column(c).Gap(5).Children(func() {
					a.fieldLabel(c, "配对码")
					ui.TextInput(c, &conn.pairCode).WidthPercent(100).Height(32).FontSize(13).
						Placeholder("6 位数字").Label("配对码")
				})
				if a.actionButton(c, nil, "配对", false).Clicked() {
					a.pair(strings.TrimSpace(conn.pairAddr), strings.TrimSpace(conn.pairCode))
				}
				if conn.busy != "" {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Spinner(c).Size(12, 12)
						ui.Text(c, "正在连接 "+conn.busy+" …").FontSize(11.5).TextColor(p.muted)
					})
				}
				if conn.err != "" {
					ui.Row(c).Gap(6).Children(func() {
						ui.Icon(c, icAlert).Size(13, 13).TextColor(p.warn)
						ui.Text(c, conn.err).FontSize(11.5).TextColor(p.warn).MaxLines(3)
					})
				}
			})
			manual.Grow(1).Basis(0)
		})
	})
}

func scanSubtitle(conn *connectState) string {
	if conn.scanning {
		return "正在搜索…"
	}
	if !conn.scanned.IsZero() {
		return "上次扫描 " + timeAgo(conn.scanned)
	}
	return "使用 adb 的 mDNS 发现服务"
}

// hostRow 是发现到的一台设备。
func (a *app) hostRow(c *ui.Context, g *hostGroup) {
	p := a.pal
	row := ui.Row(c).Height(58).Padding(0, 10).Gap(10).Radius(10).AlignItems(ui.Center).
		Background(p.cardSoft).Border(1, p.hairline)
	row.Children(func() {
		tile := ui.Box(c).Size(34, 34).Radius(9).Center().Background(p.tint)
		tile.Children(func() { ui.Icon(c, icWifi).Size(17, 17).TextColor(p.accent) })
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, g.host).FontSize(13).FontWeight(600).TextColor(p.text).MaxLines(1)
			var parts []string
			if len(g.connects) > 0 {
				ports := make([]string, 0, len(g.connects))
				for _, s := range g.connects {
					ports = append(ports, fmt.Sprintf("%d", s.Port))
				}
				parts = append(parts, "连接端口 "+strings.Join(ports, " / "))
			}
			if g.pair != nil {
				parts = append(parts, fmt.Sprintf("配对端口 %d", g.pair.Port))
			}
			ui.Text(c, strings.Join(parts, " · ")).FontSize(11.5).TextColor(p.muted).MaxLines(1)
		})
		if g.pair != nil {
			if a.actionButton(c, nil, "配对", false).Clicked() {
				a.conn.pairOpen = true
				a.conn.pairAddr = fmt.Sprintf("%s:%d", g.pair.Host, g.pair.Port)
				a.conn.pairCode = ""
				a.conn.err = ""
			}
		}
		if len(g.connects) > 0 {
			if a.actionButton(c, nil, "连接", true).Clicked() {
				a.connectHost(g)
			}
		}
	})
	row.ContextMenu(func(m *ui.Menu) {
		if len(g.connects) > 0 && m.Item("拷贝连接命令").Chosen() {
			var cmds []string
			for _, s := range g.connects {
				cmds = append(cmds, fmt.Sprintf("adb connect %s:%d", s.Host, s.Port))
			}
			mygo.Clipboard.WriteText(strings.Join(cmds, "\n"))
			a.toast("命令已复制")
		}
	})
}

// displayServiceName 把 adb 的服务名收短一点。
func displayServiceName(name string) string {
	name = strings.TrimSuffix(name, "._adb-tls-connect._tcp.")
	if strings.HasPrefix(name, "adb-") {
		parts := strings.Split(name, "-")
		if len(parts) >= 2 {
			return "Android 设备 " + parts[len(parts)-1]
		}
	}
	return name
}

func withPort(addr string, port int) string {
	if strings.Contains(addr, ":") {
		return addr
	}
	return fmt.Sprintf("%s:%d", addr, port)
}

// pairOverlay 是配对码弹层。
func (a *app) pairOverlay(c *ui.Context) {
	if a.conn == nil || !a.conn.pairOpen {
		return
	}
	p := a.pal
	conn := a.conn
	ui.Overlay(c, func() {
		scrim := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
			Background(ui.RGBA(0, 0, 0, 0.28))
		scrim.Children(func() {
			panel := ui.Column(c).Width(400).Padding(22).Gap(14).Radius(16).Background(p.card).
				Border(1, p.hairline)
			if !p.dark {
				panel.Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.28))
			}
			panel.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "用配对码连接").FontSize(17).Bold().TextColor(p.text)
					ui.Spacer(c)
					if a.iconButton(c, *icClose, "关闭", p.muted).Clicked() {
						conn.pairOpen = false
					}
				})
				ui.Text(c, "在手机上打开「无线调试 → 使用配对码配对设备」，把 6 位配对码填进来。").
					FontSize(12.5).TextColor(p.muted).MaxLines(3)
				ui.Column(c).Gap(5).Children(func() {
					a.fieldLabel(c, "配对地址")
					ui.TextInput(c, &conn.pairAddr).WidthPercent(100).Height(32).FontSize(13).Label("配对地址")
				})
				ui.Column(c).Gap(5).Children(func() {
					a.fieldLabel(c, "配对码")
					in := ui.TextInput(c, &conn.pairCode).Height(40).FontSize(18).Label("配对码").
						Placeholder("6 位数字")
					if in.Submitted() {
						a.pair(strings.TrimSpace(conn.pairAddr), strings.TrimSpace(conn.pairCode))
					}
				})
				if conn.err != "" {
					ui.Row(c).Gap(6).Children(func() {
						ui.Icon(c, icAlert).Size(13, 13).TextColor(p.warn)
						ui.Text(c, conn.err).FontSize(11.5).TextColor(p.warn).MaxLines(3)
					})
				}
				ui.Row(c).Gap(8).Children(func() {
					ui.Spacer(c)
					if a.actionButton(c, nil, "取消", false).Clicked() {
						conn.pairOpen = false
					}
					if conn.busy != "" {
						ui.Spinner(c).Size(14, 14)
					}
					if a.actionButton(c, nil, "配对", true).Clicked() {
						a.pair(strings.TrimSpace(conn.pairAddr), strings.TrimSpace(conn.pairCode))
					}
				})
			})
		})
	})
}
