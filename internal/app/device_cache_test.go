package app

import (
	"testing"
	"time"

	"adbstudio/internal/adb"
)

// applyDevices 每次自动刷新都会换一批 device 对象，但右栏已经读到的
// 属性、屏幕和电量/存储/内存不能因此丢掉，否则会反复重新读一遍。
func TestApplyDevicesKeepsCachedDetails(t *testing.T) {
	now := time.Now()
	old := &device{
		ID:        "SERIAL",
		Primary:   adb.Device{Serial: "SERIAL", State: "device"},
		State:     "device",
		Props:     adb.Props{Model: "Xiaomi 14 Ultra", Android: "16", SDK: "36"},
		Screen:    adb.Screen{Width: 1080, Height: 2400, Density: 469},
		Battery:   adb.Battery{Level: 80, Temperature: 31, Voltage: 4200},
		Storage:   adb.Storage{TotalKB: 100, UsedKB: 60},
		Memory:    adb.Memory{TotalKB: 100, AvailableKB: 40},
		DetailsAt: now.Add(-10 * time.Second),
		MetaAt:    now.Add(-10 * time.Second),
	}
	a := &app{devices: []*device{old}, selected: old.ID}
	fresh := &device{ID: old.ID, Primary: old.Primary, State: "device"}

	a.applyDevices([]*device{fresh})

	got := a.devices[0]
	if got.Screen.Width != 1080 || got.Props.Model != "Xiaomi 14 Ultra" {
		t.Fatalf("属性/屏幕缓存丢失：%+v", got)
	}
	if got.Battery.Level != 80 || got.Storage.TotalKB != 100 || got.Memory.TotalKB != 100 {
		t.Fatalf("详情缓存丢失：%+v", got)
	}
	if !got.DetailsAt.Equal(old.DetailsAt) || !got.MetaAt.Equal(old.MetaAt) {
		t.Fatalf("缓存时间丢失：details=%v meta=%v", got.DetailsAt, got.MetaAt)
	}
}
