package app

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"adbstudio/internal/adb"
)

// mirrorSession 是一个镜像窗口：定时截图、显示、把点击和滑动送回去。
type mirrorSession struct {
	a    *app
	d    *device
	win  *mygo.Window
	bmp  *ui.Bitmap
	imgW int
	imgH int

	running bool
	fps     int
	err     string
	frames  int
	started time.Time

	text    string
	pressed bool
	pressX  float32
	pressY  float32
}

// startMirror 打开（或聚焦）镜像窗口。
func (a *app) startMirror(d *device) {
	if d == nil || !d.connected() {
		a.toast("设备没有连接")
		return
	}
	if a.mirrorWin != nil {
		if a.mirrorDeviceID == d.ID {
			a.mirrorWin.Focus()
			return
		}
		a.mirrorWin.Close()
		a.mirrorWin = nil
	}
	s := &mirrorSession{a: a, d: d, fps: a.settings.MirrorFPS, running: true, started: time.Now()}
	if s.fps < 2 {
		s.fps = 8
	}
	if a.demo {
		s.bmp = demoMirrorBitmap(600, 1200)
		s.imgW, s.imgH = 600, 1200
	}
	width, height := 420, 880
	if d.Screen.Width > d.Screen.Height && d.Screen.Width > 0 {
		width, height = 820, 540
	}
	width, height = fitWindow(width, height)
	s.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           "镜像 · " + d.label(),
		Width:           width,
		Height:          height,
		MinWidth:        320,
		MinHeight:       420,
		BackgroundColor: "light-dark(#0b0b0d, #0b0b0d)",
		StateKey:        "mirror-" + d.ID,
		Content:         ui.View(s.view),
	})
	applyIcon(s.win)
	a.mirrorWin = s.win
	a.mirrorDeviceID = d.ID
	a.mirrors[d.ID] = s
	s.win.OnClosed(func() {
		s.running = false
		a.mirrorWin = nil
		a.mirrorDeviceID = ""
		delete(a.mirrors, d.ID)
	})
	go s.poll()
}

// stop 停止镜像并关掉窗口。
func (s *mirrorSession) stop() {
	s.running = false
	if s.win != nil {
		s.win.Close()
	}
}

// poll 按设置的帧率不断截屏。画面解码在工作线程，显示在主线程。
func (s *mirrorSession) poll() {
	serial := s.d.bestSerial()
	interval := time.Second / time.Duration(s.fps)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	first := true
	for {
		if !s.running {
			return
		}
		if !first {
			<-ticker.C
			if !s.running {
				return
			}
		}
		first = false
		data, err := s.a.cli.Screenshot(serial)
		if err != nil {
			if s.a.demo {
				return
			}
			s.a.post(func() {
				s.err = err.Error()
				s.running = false
			})
			return
		}
		bmp, err := ui.DecodeBitmapScaled(data, s.a.settings.MirrorMaxSide)
		if err != nil {
			continue
		}
		if s.a.demo {
			return
		}
		s.a.post(func() {
			s.bmp = bmp
			if w, h := bmp.Size(); w > 0 {
				s.imgW, s.imgH = w, h
			}
			s.frames++
			s.err = ""
			if s.win != nil {
				s.win.Invalidate()
			}
		})
	}
}

// view 是镜像窗口的界面。
func (s *mirrorSession) view(c *ui.Context) {
	a := s.a
	p := a.themeWith(c)
	_ = p
	ui.Column(c).Fill().Children(func() {
		ui.Box(c).Fill().Background(ui.Hex("#0b0b0d")).Children(func() {
			ui.Column(c).Fill().Children(func() {
				s.toolbar(c)
				s.canvas(c)
				s.bottomBar(c)
			})
		})
	})
}

// toolbar 是镜像窗口顶部的一行按钮。
func (s *mirrorSession) toolbar(c *ui.Context) {
	white := ui.Hex("#f2f2f7")
	muted := ui.RGBA(255, 255, 255, 0.5)
	bar := ui.Row(c).Height(48).Padding(10, 12).Gap(6).AlignItems(ui.Center).DragWindow().
		Background(ui.RGBA(255, 255, 255, 0.04))
	bar.Children(func() {
		ui.Text(c, s.d.label()).FontSize(12.5).FontWeight(600).TextColor(white).MaxLines(1)
		ui.Spacer(c)
		keyDefs := []struct {
			icon *ui.SVG
			key  adb.KeyCode
			name string
		}{
			{icBack, adb.KeyBack, "返回"},
			{icHome, adb.KeyHome, "主页"},
			{icMenu, adb.KeyMenu, "多任务"},
			{icPower, adb.KeyPower, "电源"},
		}
		for _, k := range keyDefs {
			kk := k
			b := ui.ButtonBase(c).Size(30, 30).Center().Radius(8).Label(kk.name).TextColor(white)
			if b.Hovered() {
				b.Background(ui.RGBA(255, 255, 255, 0.1))
			}
			b.Children(func() { ui.Icon(c, kk.icon).Size(15, 15) })
			if b.Clicked() {
				s.sendKey(kk.key, kk.name)
			}
		}
		stop := ui.ButtonBase(c).Height(28).Padding(0, 10).Radius(8).Label("停止").TextColor(ui.Hex("#ff6b6b"))
		if stop.Hovered() {
			stop.Background(ui.RGBA(255, 255, 255, 0.1))
		}
		stop.Children(func() { ui.Text(c, "停止").FontSize(11.5) })
		if stop.Clicked() {
			s.stop()
		}
		_ = muted
	})
}

// canvas 是画面本身：点击是 tap，拖动是 swipe。
func (s *mirrorSession) canvas(c *ui.Context) {
	area := ui.ButtonBase(c).Grow(1).Center().Background(ui.Transparent).Label("设备画面")
	if s.bmp != nil {
		area.Children(func() {
			ui.Image(c, s.bmp).Fill().Fit(ui.Contain)
		})
	} else {
		area.Children(func() {
			ui.Column(c).Gap(8).Center().Children(func() {
				ui.Spinner(c).Size(22, 22).TextColor(ui.RGBA(255, 255, 255, 0.5))
				ui.Text(c, "正在获取画面…").FontSize(12.5).TextColor(ui.RGBA(255, 255, 255, 0.5))
			})
		})
	}

	x, y, over := area.PointerPosition()
	if over && area.Pressed() && !s.pressed {
		s.pressed = true
		s.pressX, s.pressY = x, y
	}
	if area.Clicked() && s.bmp != nil {
		s.pressed = false
		b := area.Bounds()
		startX, startY, ok1 := s.devicePoint(s.pressX, s.pressY, b)
		endX, endY, ok2 := s.devicePoint(x, y, b)
		if ok1 && ok2 {
			dx := float64(endX - startX)
			dy := float64(endY - startY)
			if math.Hypot(dx, dy) < float64(s.imgH)*0.02 {
				s.tap(endX, endY)
			} else {
				s.swipe(startX, startY, endX, endY)
			}
		}
	}
	if !area.Pressed() {
		s.pressed = false
	}

	if s.err != "" {
		ui.Column(c).Absolute().Bottom(20).Left(0).Right(0).Center().Children(func() {
			ui.Row(c).Padding(8, 12).Radius(8).Background(ui.RGBA(0, 0, 0, 0.7)).Children(func() {
				ui.Text(c, "镜像已停止："+s.err).FontSize(11.5).TextColor(ui.Hex("#ff9f9f")).MaxLines(2)
			})
		})
	}
}

// bottomBar 是底部：分辨率、帧率，以及把文字发给设备。
func (s *mirrorSession) bottomBar(c *ui.Context) {
	bar := ui.Row(c).Height(52).Padding(0, 12).Gap(8).AlignItems(ui.Center).
		Background(ui.RGBA(255, 255, 255, 0.04))
	bar.Children(func() {
		text := "等待画面"
		if s.imgW > 0 {
			text = strconv.Itoa(s.imgW) + " × " + strconv.Itoa(s.imgH)
		}
		ui.Text(c, text).FontSize(10.5).TextColor(ui.RGBA(255, 255, 255, 0.45))
		ui.Spacer(c)
		in := ui.TextInput(c, &s.text).Width(200).Height(30).FontSize(12).
			Placeholder("向设备输入文字…").Label("向设备输入文字")
		in.TextColor(ui.Hex("#f2f2f7"))
		send := ui.ButtonBase(c).Height(30).Padding(0, 12).Radius(8).Label("发送").
			Background(ui.RGBA(255, 255, 255, 0.12)).TextColor(ui.Hex("#ffffff"))
		if send.Hovered() {
			send.Background(ui.RGBA(255, 255, 255, 0.18))
		}
		send.Children(func() { ui.Text(c, "发送").FontSize(12) })
		if (in.Submitted() || send.Clicked()) && s.text != "" {
			s.a.sendText(s.d, s.text, 0)
			s.text = ""
		}
	})
}

// devicePoint 把窗口里的坐标映射到设备像素（考虑等比留边）。
func (s *mirrorSession) devicePoint(px, py float32, b ui.Rect) (int, int, bool) {
	if s.imgW == 0 || s.imgH == 0 || b.W == 0 || b.H == 0 {
		return 0, 0, false
	}
	imgAspect := float64(s.imgW) / float64(s.imgH)
	areaAspect := float64(b.W) / float64(b.H)
	var w, h, ox, oy float64
	if areaAspect > imgAspect {
		h = float64(b.H)
		w = h * imgAspect
		ox = (float64(b.W) - w) / 2
	} else {
		w = float64(b.W)
		h = w / imgAspect
		oy = (float64(b.H) - h) / 2
	}
	rx := (float64(px) - ox) / w
	ry := (float64(py) - oy) / h
	if rx < 0 || rx > 1 || ry < 0 || ry > 1 {
		return 0, 0, false
	}
	return int(rx * float64(s.imgW)), int(ry * float64(s.imgH)), true
}

func (s *mirrorSession) tap(x, y int) {
	if s.a.demo {
		return
	}
	serial := s.d.bestSerial()
	go func() { _ = s.a.cli.InputTap(serial, x, y) }()
}

func (s *mirrorSession) swipe(x1, y1, x2, y2 int) {
	if s.a.demo {
		return
	}
	dist := math.Hypot(float64(x2-x1), float64(y2-y1))
	ms := int(dist / 1.6)
	if ms < 120 {
		ms = 120
	}
	if ms > 800 {
		ms = 800
	}
	serial := s.d.bestSerial()
	go func() { _ = s.a.cli.InputSwipe(serial, x1, y1, x2, y2, ms) }()
}

func (s *mirrorSession) sendKey(key adb.KeyCode, name string) {
	if s.a.demo {
		return
	}
	serial := s.d.bestSerial()
	go func() { _ = s.a.cli.InputKey(serial, key) }()
}
