package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"adbstudio/internal/adb"
	"adbstudio/internal/store"
)

// newShotApp 造一个演示状态的应用，用来离屏截图看设计。
func newShotApp() *app {
	a := &app{
		cli:             adb.NewClient(),
		settings:        store.DefaultSettings(),
		appsCache:       map[string]*appsState{},
		forwards:        map[string][]adb.Forward{},
		forwardsLoading: map[string]bool{},
		forwardsErr:     map[string]string{},
		portsHook:       map[string]bool{},
		mirrors:         map[string]*mirrorSession{},
		textDelay:       60,
		tcpipPort:       "5555",
		demo:            true,
		adbOK:           true,
		serverRunning:   true,
		hasCheckedADB:   true,
		adbVersion:      "1.0.41",
	}
	a.loadDemo()
	return a
}

func saveShot(t *testing.T, name string, view func(c *ui.Context), w, h int, dark bool) {
	t.Helper()
	tt := ui.NewTesterWith(view, w, h, ui.TesterOptions{Dark: dark})
	img := tt.Image()
	if img == nil {
		t.Fatalf("%s: 没有拿到图像", name)
	}
	dir := filepath.Join("..", "..", "docs", "shots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestShots(t *testing.T) {
	if testing.Short() {
		t.Skip("截图")
	}
	light := false
	dark := true

	// 概览。
	a := newShotApp()
	a.selected = a.devices[0].ID
	saveShot(t, "01-overview-light", a.view, 1280, 820, light)

	a = newShotApp()
	a.selected = a.devices[0].ID
	saveShot(t, "02-overview-dark", a.view, 1280, 820, dark)

	// 工具。
	a = newShotApp()
	a.selected = a.devices[0].ID
	a.tab = 1
	saveShot(t, "03-tools", a.view, 1280, 820, light)

	// 应用。
	a = newShotApp()
	a.selected = a.devices[0].ID
	a.tab = 2
	saveShot(t, "04-apps", a.view, 1280, 820, light)

	// 端口。
	a = newShotApp()
	a.selected = a.devices[0].ID
	a.tab = 3
	saveShot(t, "05-ports", a.view, 1280, 820, light)

	// 连接页。
	a = newShotApp()
	a.conn = &connectState{services: demoMDNS(), scanned: time.Now()}
	saveShot(t, "06-connect", a.view, 1280, 820, light)

	// 配对弹层。
	a = newShotApp()
	a.conn = &connectState{services: demoMDNS(), pairOpen: true, pairAddr: "192.168.2.212:37123"}
	saveShot(t, "07-pair", a.view, 1280, 820, light)

	// 设置。
	a = newShotApp()
	a.settingsDraft = a.settings
	saveShot(t, "08-settings", a.settingsView, 680, 660, light)

	// 设置（深色）。
	a = newShotApp()
	a.settingsDraft = a.settings
	saveShot(t, "09-settings-dark", a.settingsView, 680, 660, dark)

	// 镜像窗口：用一张假画面。
	a = newShotApp()
	d := a.devices[0]
	s := &mirrorSession{a: a, d: d, running: true, imgW: 600, imgH: 1200, fps: 8, frames: 42}
	s.bmp = demoMirrorBitmap(600, 1200)
	saveShot(t, "10-mirror", s.view, 440, 900, dark)

	// 空状态。
	a = newShotApp()
	a.devices = nil
	a.selected = ""
	saveShot(t, "11-welcome", a.view, 1280, 820, light)

	// 电源。
	a = newShotApp()
	a.selected = a.devices[0].ID
	a.tab = 4
	saveShot(t, "12-power", a.view, 1280, 820, light)

	// 镜像页。
	a = newShotApp()
	a.selected = a.devices[0].ID
	a.tab = 5
	saveShot(t, "13-mirror-page", a.view, 1280, 820, light)

	// 设置-ADB。
	a = newShotApp()
	a.settingsDraft = a.settings
	a.settingsTab = 1
	saveShot(t, "14-settings-adb", a.settingsView, 680, 660, light)
}
