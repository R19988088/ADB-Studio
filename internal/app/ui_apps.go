package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"adbstudio/internal/adb"
)

// appsPage 是“应用”页：APK 安装 + 已安装应用管理。
func (a *app) appsPage(c *ui.Context, d *device) {
	p := a.pal
	if !d.connected() {
		a.card(c, "应用管理", "", func() {
			ui.Text(c, "设备当前离线，连上之后可以管理应用。").FontSize(13).TextColor(p.muted)
			if a.actionButton(c, icRefresh, "重新连接", false).Clicked() {
				a.reconnect(d)
			}
		})
		return
	}
	a.loadApps(d, false)
	apps := a.apps(d.ID)

	// 安装区。
	ins := a.install(d)
	a.card(c, "安装 APK", "", func() {
		drop := ui.ButtonBase(c).Height(84).Radius(12).Center().Gap(4).
			Background(p.cardSoft).Border(1, p.hairline).Label("拖入 APK 安装")
		if drop.FileDragOver() {
			drop.Background(p.tint).Border(1, p.accent)
		} else if drop.Hovered() {
			drop.Background(p.hover)
		}
		drop.Children(func() {
			ui.Column(c).Center().Gap(3).Children(func() {
				ui.Icon(c, icDownload).Size(22, 22).TextColor(p.accent)
				ui.Text(c, "把 APK 拖到这里，或点击选择文件").FontSize(13).TextColor(p.text)
				ui.Text(c, "支持一次选多个，会依次安装").FontSize(11.5).TextColor(p.faint)
			})
		})
		if drop.DroppedFiles() != nil {
			for _, f := range drop.DroppedFiles() {
				a.installAPK(d, f)
			}
		}
		if drop.Clicked() {
			a.pickInstall(d)
		}

		if ins == nil {
			return
		}
		ui.Divider(c)
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, filepathBase(ins.path)).FontSize(13).TextColor(p.text).MaxLines(1)
				ui.Spacer(c)
				switch {
				case ins.running:
					ui.Spinner(c).Size(14, 14)
					ui.Text(c, "安装中…").FontSize(12).TextColor(p.muted)
					if a.iconButton(c, *icStop, "取消安装", p.danger).Clicked() && ins.cancel != nil {
						ins.cancel()
					}
				case ins.err != "":
					ui.Text(c, "失败").FontSize(12).TextColor(p.danger)
				default:
					ui.Icon(c, icCheck).Size(14, 14).TextColor(p.ok)
					ui.Text(c, "完成").FontSize(12).TextColor(p.ok)
					if a.iconButton(c, *icClose, "关闭", p.muted).Clicked() {
						delete(a.installs, d.ID)
					}
				}
			})
			ui.Progress(c, float64(ins.progress)/100).Fill()
			if ins.line != "" && ins.running {
				ui.Text(c, ins.line).FontSize(11.5).TextColor(p.faint).MaxLines(1)
			}
			if ins.err != "" {
				ui.Text(c, ins.err).FontSize(12).TextColor(p.danger).MaxLines(2)
			}
		})
	})

	// 列表区。
	listCard := a.card(c, "", "", func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "已安装应用").FontSize(15).Bold().TextColor(p.text)
			ui.Row(c).Height(20).Padding(0, 8).Radius(999).Background(p.hover).Center().
				Children(func() {
					ui.Text(c, fmt.Sprintf("%d", len(apps.list))).FontSize(11).TextColor(p.muted)
				})
			ui.Spacer(c)
			a.appSortButton(c, apps)
			fi := filterIndex(apps.filter)
			seg := ui.Segmented(c, &fi, "全部", "用户", "系统", "已停用")
			if seg.Changed() {
				a.reloadApps(d, indexFilter(fi))
			}
			search := ui.TextInput(c, &apps.query).Width(170).Height(28).FontSize(12.5).
				Placeholder("搜索应用").Label("搜索应用")
			_ = search
			if a.iconButton(c, *icRefresh, "刷新应用列表", p.muted).Clicked() {
				a.loadApps(d, true)
			}
		})

		if apps.loading {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Size(14, 14)
				ui.Text(c, "正在读取应用列表…").FontSize(12.5).TextColor(p.muted)
			})
			return
		}
		if apps.err != "" {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icAlert).Size(16, 16).TextColor(p.warn)
				ui.Text(c, apps.err).FontSize(12.5).TextColor(p.warn).Grow(1)
				if a.actionButton(c, nil, "重试", false).Clicked() {
					a.loadApps(d, true)
				}
			})
			return
		}
		if len(apps.list) == 0 {
			ui.Text(c, "没有找到应用").FontSize(13).TextColor(p.muted)
			return
		}
		ui.Scroll(c).Height(430).Gap(2).Children(func() {
			n := 0
			for _, pkg := range sortedAppList(apps) {
				a.appRow(c, d, apps, pkg)
				n++
				if n > 400 {
					break
				}
			}
			if n == 0 {
				ui.Text(c, "没有匹配的应用").FontSize(12.5).TextColor(p.muted)
			}
		})
		ui.Text(c, "共 "+fmt.Sprint(len(apps.list))+" 个包，长按行尾的按钮可以停用、卸载或查看详情。").
			FontSize(11.5).TextColor(p.faint)
	})
	listCard.Grow(1)
}

func filepathBase(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func appSortLabel(apps *appsState) string {
	name := "标题"
	switch apps.sort {
	case appSortInstall:
		name = "安装时间"
	case appSortSize:
		name = "体积"
	}
	return "排序：" + name + " " + sortDirText(apps)
}

// appSortButton 是排序入口：菜单里同时选择字段和方向。
func (a *app) appSortButton(c *ui.Context, apps *appsState) ui.Element {
	p := a.pal
	b := ui.ButtonBase(c).Height(28).Padding(0, 9).Gap(5).Radius(8).
		Border(1, p.hairline).Background(p.cardSoft).AlignItems(ui.Center).Label("排序应用")
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Text(c, appSortLabel(apps)).FontSize(11.5).TextColor(p.muted)
		ui.Icon(c, icChevronDn).Size(10, 10).TextColor(p.faint)
	})
	b.Menu(func(m *ui.Menu) {
		pick := func(label string, by appSort, desc bool) {
			if m.Item(label).Checked(apps.sort == by && apps.sortDesc == desc).Chosen() {
				apps.sort = by
				apps.sortDesc = desc
				a.redraw()
			}
		}
		pick("标题 A → Z", appSortName, false)
		pick("标题 Z → A", appSortName, true)
		m.Separator()
		pick("安装时间 新 → 旧", appSortInstall, true)
		pick("安装时间 旧 → 新", appSortInstall, false)
		m.Separator()
		pick("体积 大 → 小", appSortSize, true)
		pick("体积 小 → 大", appSortSize, false)
	})
	return b
}

func sortDirText(apps *appsState) string {
	switch apps.sort {
	case appSortInstall:
		if apps.sortDesc {
			return "新 → 旧"
		}
		return "旧 → 新"
	case appSortSize:
		if apps.sortDesc {
			return "大 → 小"
		}
		return "小 → 大"
	default:
		if apps.sortDesc {
			return "Z → A"
		}
		return "A → Z"
	}
}

// sortedAppList 先按搜索词过滤，再按当前规则排序。
func sortedAppList(apps *appsState) []string {
	q := strings.ToLower(strings.TrimSpace(apps.query))
	out := make([]string, 0, len(apps.list))
	for _, pkg := range apps.list {
		if q != "" && !strings.Contains(strings.ToLower(pkg), q) && !strings.Contains(strings.ToLower(appLabel(pkg)), q) {
			continue
		}
		out = append(out, pkg)
	}
	sort.SliceStable(out, func(i, j int) bool { return appSortLess(apps, out[i], out[j]) })
	return out
}

func appSortLess(apps *appsState, a, b string) bool {
	desc := apps.sortDesc
	switch apps.sort {
	case appSortInstall:
		am, aok := apps.meta[a]
		bm, bok := apps.meta[b]
		aok = aok && !am.FirstInstall.IsZero()
		bok = bok && !bm.FirstInstall.IsZero()
		if aok != bok {
			return aok
		}
		if aok {
			if am.FirstInstall.Equal(bm.FirstInstall) {
				return a < b
			}
			if desc {
				return am.FirstInstall.After(bm.FirstInstall)
			}
			return am.FirstInstall.Before(bm.FirstInstall)
		}
	case appSortSize:
		am, aok := apps.meta[a]
		bm, bok := apps.meta[b]
		aok = aok && am.SizeKB > 0
		bok = bok && bm.SizeKB > 0
		if aok != bok {
			return aok
		}
		if aok {
			if am.SizeKB == bm.SizeKB {
				return a < b
			}
			if desc {
				return am.SizeKB > bm.SizeKB
			}
			return am.SizeKB < bm.SizeKB
		}
	}

	an, bn := strings.ToLower(appLabel(a)), strings.ToLower(appLabel(b))
	if an != bn {
		if desc {
			return an > bn
		}
		return an < bn
	}
	if desc {
		return a > b
	}
	return a < b
}

func filterIndex(f adb.AppFilter) int {
	switch f {
	case adb.AppsThirdParty:
		return 1
	case adb.AppsSystem:
		return 2
	case adb.AppsDisabled:
		return 3
	}
	return 0
}

func indexFilter(i int) adb.AppFilter {
	switch i {
	case 1:
		return adb.AppsThirdParty
	case 2:
		return adb.AppsSystem
	case 3:
		return adb.AppsDisabled
	}
	return adb.AppsAll
}

// appRow 是应用列表的一行。
func (a *app) appRow(c *ui.Context, d *device, apps *appsState, pkg string) {
	p := a.pal
	row := ui.Row(c).Height(50).Padding(0, 8).Gap(10).Radius(9).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		// 用包名的首字母做占位图标，比空白更像真实的应用列表。
		tint := appTint(pkg)
		tile := ui.Box(c).Size(30, 30).Radius(8).Center().Background(tint.Alpha(0.16))
		letter := strings.ToUpper(string([]rune(appLabel(pkg))[:1]))
		tile.Children(func() { ui.Text(c, letter).FontSize(13).Bold().TextColor(tint) })

		ui.Column(c).Grow(1).Gap(1).Children(func() {
			row := ui.Row(c).Gap(6).AlignItems(ui.Center)
			row.Children(func() {
				ui.Text(c, appLabel(pkg)).FontSize(13).FontWeight(600).TextColor(p.text).MaxLines(1)
				if apps.disabled[pkg] {
					a.pill(c, "已停用", p.warn, p.warn.Alpha(0.14))
				}
				if v := apps.versions[pkg]; v != "" {
					a.pill(c, "v"+v, p.muted, p.hover)
				}
			})
			ui.Text(c, pkg).FontSize(11.5).TextColor(p.faint).Font("monospace").MaxLines(1)
		})
		// 固定宽度的信息列：即使还没读到数据也占位，避免数据到达时行内元素位移。
		ui.Column(c).Width(116).Gap(1).AlignItems(ui.End).Children(func() {
			if m, ok := apps.meta[pkg]; ok {
				if s := adb.HumanSize(m.SizeKB); s != "" {
					ui.Text(c, s).FontSize(12).FontWeight(600).TextColor(p.text)
				}
				if !m.FirstInstall.IsZero() {
					ui.Text(c, "安装 "+m.FirstInstall.Format("2006-01-02")).FontSize(10.5).TextColor(p.muted)
				}
			}
		})
		if apps.busy[pkg] {
			ui.Spinner(c).Size(14, 14)
		} else {
			a.appMenu(c, d, pkg, apps)
		}
	})
	row.ContextMenu(func(m *ui.Menu) {
		a.fillAppMenu(m, d, pkg, apps)
	})
}

func (a *app) appMenu(c *ui.Context, d *device, pkg string, apps *appsState) {
	b := a.iconButton(c, *icMore, "应用操作 "+pkg, a.pal.muted)
	b.Menu(func(m *ui.Menu) { a.fillAppMenu(m, d, pkg, apps) })
}

func (a *app) fillAppMenu(m *ui.Menu, d *device, pkg string, apps *appsState) {
	if m.Item("启动应用").Chosen() {
		a.appAction(d, pkg, "启动")
	}
	if m.Item("强制停止").Chosen() {
		a.appAction(d, pkg, "停止")
	}
	if apps.disabled[pkg] {
		if m.Item("启用应用").Chosen() {
			a.appAction(d, pkg, "启用")
		}
	} else if m.Item("停用应用").Chosen() {
		a.appAction(d, pkg, "停用")
	}
	if m.Item("查看版本").Chosen() {
		a.appAction(d, pkg, "版本")
	}
	if m.Item("应用详情").Chosen() {
		a.appAction(d, pkg, "应用信息")
	}
	m.Separator()
	if m.Item("卸载（保留数据）").Chosen() {
		a.uninstallWithConfirm(d, pkg, true)
	}
	if m.Item("卸载").Chosen() {
		a.uninstallWithConfirm(d, pkg, false)
	}
	if m.Item("拷贝包名").Chosen() {
		mygo.Clipboard.WriteText(pkg)
		a.toast("包名已复制")
	}
}

// installLine 把安装输出截短显示。
func installLine(s string) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 70 {
		return string([]rune(s)[:70]) + "…"
	}
	return s
}
