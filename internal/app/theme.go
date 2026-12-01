package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// palette 是这个应用在浅色/深色外观下的颜色。
type palette struct {
	dark     bool
	bg       ui.Color // 内容区背景
	sidebar  ui.Color // 侧边栏背景
	card     ui.Color // 卡片
	cardSoft ui.Color // 卡片里的次级面（信息格子、输入框）
	text     ui.Color
	muted    ui.Color
	faint    ui.Color
	hairline ui.Color
	hover    ui.Color
	press    ui.Color
	accent   ui.Color
	onAccent ui.Color
	tint     ui.Color // 强调色的浅色底
	ok       ui.Color
	warn     ui.Color
	danger   ui.Color
}

func darkPalette() palette {
	return palette{
		dark:     true,
		bg:       ui.Hex("#141416"),
		sidebar:  ui.Hex("#1a1a1c"),
		card:     ui.Hex("#1d1d20"),
		cardSoft: ui.RGBA(255, 255, 255, 0.05),
		text:     ui.Hex("#f5f5f7"),
		muted:    ui.RGBA(235, 235, 245, 0.58),
		faint:    ui.RGBA(235, 235, 245, 0.32),
		hairline: ui.RGBA(255, 255, 255, 0.09),
		hover:    ui.RGBA(255, 255, 255, 0.06),
		press:    ui.RGBA(255, 255, 255, 0.11),
		accent:   ui.Oklch(0.68, 0.17, 278),
		onAccent: ui.Hex("#ffffff"),
		tint:     ui.RGBA(120, 132, 255, 0.16),
		ok:       ui.Oklch(0.74, 0.15, 155),
		warn:     ui.Oklch(0.78, 0.14, 75),
		danger:   ui.Oklch(0.68, 0.18, 25),
	}
}

func lightPalette() palette {
	return palette{
		bg:       ui.Hex("#ffffff"),
		sidebar:  ui.Hex("#f3f3f5"),
		card:     ui.Hex("#ffffff"),
		cardSoft: ui.Hex("#f6f6f8"),
		text:     ui.Hex("#1d1d1f"),
		muted:    ui.RGBA(60, 60, 67, 0.62),
		faint:    ui.RGBA(60, 60, 67, 0.34),
		hairline: ui.RGBA(0, 0, 0, 0.09),
		hover:    ui.RGBA(0, 0, 0, 0.045),
		press:    ui.RGBA(0, 0, 0, 0.09),
		accent:   ui.Oklch(0.61, 0.18, 275),
		onAccent: ui.Hex("#ffffff"),
		tint:     ui.RGBA(86, 101, 250, 0.10),
		ok:       ui.Oklch(0.62, 0.15, 155),
		warn:     ui.Oklch(0.66, 0.14, 70),
		danger:   ui.Oklch(0.58, 0.19, 25),
	}
}

// themeWith 在当前主题上换成应用的调色板，让按钮、输入框等控件
// 也跟着走。
func (a *app) themeWith(c *ui.Context) palette {
	t := *c.Theme()
	var p palette
	if t.Dark {
		p = darkPalette()
	} else {
		p = lightPalette()
	}
	a.pal = p
	t.Background = p.bg
	t.Surface = p.cardSoft
	t.SurfaceHover = p.hover
	t.SurfacePressed = p.press
	t.Border = p.hairline
	t.Text = p.text
	t.TextMuted = p.muted
	t.Accent = p.accent
	t.AccentHover = p.accent.Mix(ui.Hex("#ffffff"), 0.12)
	t.AccentPressed = p.accent.Mix(ui.Hex("#000000"), 0.10)
	t.AccentText = p.onAccent
	t.Selection = p.accent.Alpha(0.22)
	t.Focus = p.accent
	t.Success = p.ok
	t.Warning = p.warn
	t.Danger = p.danger
	t.Radius = 10
	t.Spacing = 4
	t.FontSize = 13.5
	c.SetTheme(&t)
	return p
}

// card 是一张圆角卡片：标题、可选的一行说明，然后是内容。
func (a *app) card(c *ui.Context, title, subtitle string, body func()) ui.Element {
	p := a.pal
	col := ui.Column(c).Padding(18).Gap(14).Radius(14).Background(p.card).Border(1, p.hairline)
	if !p.dark {
		col.Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.05))
		col.Shadow(0, 6, 18, -8, ui.RGBA(0, 0, 0, 0.08))
	}
	col.Children(func() {
		if title != "" {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, title).FontSize(15).Bold()
				if subtitle != "" {
					ui.Text(c, subtitle).FontSize(12.5).TextColor(p.muted)
				}
			})
		}
		body()
	})
	return col
}

// cardHeader 是卡片里“标题 + 右侧操作”的一行。
func (a *app) cardHeader(c *ui.Context, title, subtitle string, trailing func()) ui.Element {
	p := a.pal
	return ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(15).Bold()
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12.5).TextColor(p.muted)
			}
		})
		if trailing != nil {
			trailing()
		}
	})
}

// infoTile 是详情页里的一个信息格子：小标签 + 值。
func (a *app) infoTile(c *ui.Context, label, value string) ui.Element {
	p := a.pal
	return ui.Column(c).Gap(4).Padding(12, 14).Radius(10).Background(p.cardSoft).
		Border(1, p.hairline).Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(p.faint)
		ui.Text(c, valueOr(value, "—")).FontSize(13.5).TextColor(p.text).MaxLines(1)
	})
}

// pill 是一个小圆角标签，用于状态、连接方式。
func (a *app) pill(c *ui.Context, text string, fg, bg ui.Color) ui.Element {
	return ui.Row(c).Height(22).Padding(0, 9).Radius(999).Background(bg).Center().
		Children(func() { ui.Text(c, text).FontSize(11.5).TextColor(fg) })
}

// dot 是状态圆点。
func (a *app) dot(c *ui.Context, color ui.Color) ui.Element {
	return ui.Box(c).Size(7, 7).Radius(4).Background(color)
}

// iconButton 是圆形/圆角的图标按钮：悬停时浮起一层底色，按下缩一点。
func (a *app) iconButton(c *ui.Context, icon ui.SVG, label string, color ui.Color) ui.Element {
	b := ui.ButtonBase(c).Size(32, 32).Center().Radius(9).Label(label).TextColor(color)
	bg := ui.Transparent
	if b.Hovered() {
		bg = a.pal.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.94
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, &icon).Size(16, 16) })
	return b
}

// actionButton 是带图标和文字的药丸按钮。
func (a *app) actionButton(c *ui.Context, icon *ui.SVG, label string, primary bool) ui.Element {
	p := a.pal
	bg, fg := p.card, p.text
	if primary {
		bg, fg = p.accent, p.onAccent
	}
	b := ui.ButtonBase(c).Height(34).Padding(0, 14).Gap(7).Radius(999).AlignItems(ui.Center).
		AlignSelf(ui.Start).TextColor(fg)
	if !primary {
		b.Border(1, p.hairline)
	}
	fill := bg
	if b.Hovered() {
		if primary {
			fill = p.accent.Mix(ui.Hex("#ffffff"), 0.1)
		} else {
			fill = p.hover
		}
	}
	b.Background(b.AnimateColor("bg", fill, ui.Animation{Duration: 130 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15)
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).SingleLine()
	})
	return b
}

// switchRow 是一行“左边标题和说明、右边开关”。
func (a *app) switchRow(c *ui.Context, title, subtitle string, on *bool) ui.Element {
	p := a.pal
	return ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(13.5)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12).TextColor(p.muted).MaxLines(2)
			}
		})
		ui.Switch(c, on).Label(title)
	})
}

// label 是小节标题。
func (a *app) sectionLabel(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).FontSize(11.5).Bold().TextColor(a.pal.faint)
}

// valueOr 在值为空时给出占位。
func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// spacer 是高度 n 的空隙。
func (a *app) spacer(c *ui.Context, n float32) ui.Element { return ui.Box(c).Height(n) }
