package app

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"adbstudio/internal/adb"
	"adbstudio/internal/store"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// app 是窗口看到的所有状态。它只在主线程上读写：后台 goroutine 通过
// post 把结果送回来。
type app struct {
	win         *mygo.Window
	settingsWin *mygo.Window
	mirrorWin   *mygo.Window
	tray        *mygo.Tray
	quitting    atomic.Bool

	cli      *adb.Client
	store    *store.Store
	settings store.Settings
	demo     bool

	refreshEvery atomic.Int64 // 后台刷新间隔，秒；避免和界面写 settings 抢数据

	devices  []*device
	selected string
	tab      int
	search   string

	refreshing    atomic.Bool
	manualRefresh atomic.Bool
	discovering   atomic.Bool
	adbOK         bool
	hasCheckedADB bool
	serverRunning bool
	statusMsg     string
	adbVersion    string
	pendingToast  []string
	pal           palette

	navScroll    ui.ScrollState
	pageScroll   ui.ScrollState
	searchBox    ui.Handle
	focusSearch  bool
	wantSettings bool

	conn *connectState

	forwards        map[string][]adb.Forward
	forwardsLoading map[string]bool
	forwardsErr     map[string]string
	portsHook       map[string]bool // 预设已经自动应用过

	appsCache map[string]*appsState
	installs  map[string]*installState

	mirrors        map[string]*mirrorSession
	mirrorDeviceID string

	renaming   bool
	renameText string

	textDraft string
	textDelay float64
	tcpipPort string
	side      string

	portForm   devicePortForm
	presetForm presetForm

	settingsTab   int
	settingsDraft store.Settings
	adbProbe      string
}

// device 是合并后的设备：同一台机器的 USB 与无线连接算一台。
type device struct {
	ID      string // 持久标识：优先 ro.serialno，否则序列号
	Serials []string
	Primary adb.Device

	Props   adb.Props
	Screen  adb.Screen
	Battery adb.Battery
	Storage adb.Storage
	Memory  adb.Memory

	State    string
	Wireless bool
	Custom   string

	DetailsAt time.Time
	MetaAt    time.Time
	loading   bool
	failed    string
}

// label 是设备显示的名字。
func (d *device) label() string {
	if d.Custom != "" {
		return d.Custom
	}
	if d.Props.Model != "" {
		return d.Props.Model
	}
	if d.Primary.Model != "" {
		return d.Primary.Model
	}
	return d.ID
}

// brand 是品牌。
func (d *device) brand() string {
	if d.Props.Brand != "" {
		return d.Props.Brand
	}
	return d.Primary.Model
}

// connected 表示设备可以操作。
func (d *device) connected() bool { return d.State == "device" }

// bestSerial 返回操作设备时优先用的序列号：USB 优先。
func (d *device) bestSerial() string {
	for _, s := range d.Serials {
		if !strings.Contains(s, ":") {
			return s
		}
	}
	if len(d.Serials) > 0 {
		return d.Serials[0]
	}
	return d.ID
}

func (d *device) allSerials() []string {
	if len(d.Serials) == 0 {
		return []string{d.ID}
	}
	return d.Serials
}

// ip 与 port 是无线连接的地址。
func (d *device) ipPort() (string, int) {
	for _, s := range d.Serials {
		if host, port, ok := strings.Cut(s, ":"); ok {
			p := 0
			_, _ = fmt.Sscanf(port, "%d", &p)
			return host, p
		}
	}
	return "", 0
}

// stateLabel 是状态文字。
func (d *device) stateLabel() string {
	if d.State == "" {
		return "未知"
	}
	switch d.State {
	case "device":
		return "已连接"
	case "offline":
		return "离线"
	case "unauthorized":
		return "未授权"
	}
	return d.State
}

// statusKind 给状态点选颜色。
func (d *device) statusKind() string {
	switch {
	case d.connected():
		return "ok"
	case d.State == "unauthorized":
		return "warn"
	default:
		return "off"
	}
}

// connectState 是“连接新设备”页面的状态。
type connectState struct {
	scanning bool
	services []adb.MDNSService
	err      string
	manual   string
	pairAddr string
	pairCode string
	pairOpen bool
	busy     string // 正在进行的动作，显示成按钮上的“连接中…”
	scanned  time.Time
}

// appsState 是应用页的缓存。
type appsState struct {
	loading  bool
	err      string
	filter   adb.AppFilter
	query    string
	list     []string
	loaded   bool
	sort     appSort
	sortDesc bool
	disabled map[string]bool
	busy     map[string]bool
	versions map[string]string
	meta     map[string]adb.AppMeta
	metaOK   bool
	metaBusy bool
}

type appSort int

const (
	appSortName appSort = iota
	appSortInstall
	appSortSize
)

func newAppsState() *appsState {
	return &appsState{disabled: map[string]bool{}, busy: map[string]bool{}, versions: map[string]string{}, meta: map[string]adb.AppMeta{}}
}

// installState 是一次 APK 安装。
type installState struct {
	path     string
	line     string
	running  bool
	done     bool
	err      string
	cancel   func()
	progress int
}

// devicePortForm 是“添加端口”表单。
type devicePortForm struct {
	open       bool
	devicePort string
	localPort  string
	name       string
	preset     bool
	err        string
}

// presetForm 是编辑预设的弹层。
type presetForm struct {
	open  bool
	id    string
	name  string
	dport string
	lport string
	auto  bool
	err   string
}

// selectedDevice 返回当前选中的设备。
func (a *app) selectedDevice() *device {
	for _, d := range a.devices {
		if d.ID == a.selected {
			return d
		}
	}
	return nil
}

// deviceByID 按持久标识找设备。
func (a *app) deviceByID(id string) *device {
	for _, d := range a.devices {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// refreshDevices 是用户主动刷新：在侧边栏显示转圈。
func (a *app) refreshDevices() {
	a.refresh(true)
	if a.demo {
		return
	}
	// 只刷新设备列表找不到无线设备：同时扫一次 mDNS，把上次用过的
	// 手机按当前端口连回来，设备才会出现在左侧。
	go func() {
		a.autoConnectLast(true)
		a.refreshQuiet()
	}()
}

// refreshQuiet 是后台刷新：不改变任何可见状态，避免定时刷新时闪一下。
func (a *app) refreshQuiet() { a.refresh(false) }

// refresh 重新读设备列表并补齐属性。
func (a *app) refresh(manual bool) {
	if a.demo {
		return
	}
	if !a.refreshing.CompareAndSwap(false, true) {
		if manual {
			a.manualRefresh.Store(true)
			a.redraw()
		}
		return
	}
	a.manualRefresh.Store(manual)
	a.statusMsg = ""
	a.redraw()
	done := func() {
		a.refreshing.Store(false)
		a.manualRefresh.Store(false)
	}
	go func() {
		raw, err := a.cli.ListDevices()
		if err != nil {
			a.post(func() {
				done()
				a.serverRunning = false
				a.statusMsg = err.Error()
			})
			return
		}
		a.serverRunning = true
		merged := a.mergeDevices(raw, false)
		a.post(func() {
			done()
			a.hasCheckedADB = true
			a.applyDevices(merged)
		})
		go a.enrichDevices(merged)
		a.applyAutoPresets()
	}()
}

// mergeDevices 把 USB 与无线连接合并成一台。details 为真时顺带读
// 属性与屏幕参数；启动时先用 false 让列表立刻出来，再后台补齐。
func (a *app) mergeDevices(raw []adb.Device, details bool) []*device {
	byKey := map[string]*device{}
	var order []string
	for _, d := range raw {
		key := d.Serial
		props := adb.Props{}
		if d.Wireless() {
			// 无线设备的序列号是 IP；有历史记录时用硬件序列号认设备，
			// 这样 USB 和无线两条连接会合并成一台。
			if host, _, ok := strings.Cut(d.Serial, ":"); ok && host != "" && a.store != nil {
				if rec := a.store.RecordByIP(host); rec != nil {
					key = rec.Serial
				}
			}
		}
		if details && d.Connected() {
			p, err := a.cli.GetProps(d.Serial)
			if err == nil {
				props = p
				if p.SerialNo != "" {
					key = p.SerialNo
				}
			}
		}
		if ex, ok := byKey[key]; ok {
			ex.Serials = append(ex.Serials, d.Serial)
			if d.Connected() && !ex.connected() {
				ex.State = d.State
				ex.Primary = d
			}
			if !d.Wireless() && ex.Primary.Wireless() {
				ex.Primary = d
			}
			if ex.Props.Model == "" {
				ex.Props = props
			}
			continue
		}
		dv := &device{ID: key, Serials: []string{d.Serial}, Primary: d, Props: props, State: d.State, Wireless: d.Wireless()}
		if details {
			dv.MetaAt = time.Now()
		}
		if details && d.Connected() {
			dv.Screen = a.cli.GetScreen(d.Serial)
		}
		if a.store != nil {
			if rec := a.store.Record(key); rec != nil {
				dv.Custom = rec.CustomName
			}
		}
		byKey[key] = dv
		order = append(order, key)
	}
	var list []*device
	for _, k := range order {
		list = append(list, byKey[k])
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].connected() != list[j].connected() {
			return list[i].connected()
		}
		return strings.ToLower(list[i].label()) < strings.ToLower(list[j].label())
	})
	return list
}

// enrichDevices 后台补齐设备的型号、系统版本和屏幕参数，不阻塞列表出现。
// 属性缓存一分钟，避免自动刷新时每两秒重复跑 adb shell。
func (a *app) enrichDevices(list []*device) {
	for _, dv := range list {
		if !dv.connected() || time.Since(dv.MetaAt) < time.Minute {
			continue
		}
		id, serial := dv.ID, dv.bestSerial()
		go func() {
			props, perr := a.cli.GetProps(serial)
			screen := a.cli.GetScreen(serial)
			a.post(func() {
				cur := a.deviceByID(id)
				if cur == nil {
					return
				}
				if perr == nil {
					cur.Props = props
				}
				if screen.Width > 0 {
					cur.Screen = screen
				}
				cur.MetaAt = time.Now()
				a.redraw()
			})
		}()
	}
}

// applyDevices 把刷新结果换进界面状态，并记住历史。
func (a *app) applyDevices(list []*device) {
	// 自动刷新每几秒重建一次设备对象；把已经读到的属性、屏幕和
	// 电量/存储/内存缓存带过去，否则右栏会每刷新一次就重新读一遍，
	// 数字和布局跟着闪。
	for _, d := range list {
		old := a.deviceByID(d.ID)
		if old == nil {
			continue
		}
		if d.Props.Model == "" {
			d.Props = old.Props
		}
		if d.Screen.Width == 0 {
			d.Screen = old.Screen
		}
		d.Battery, d.Storage, d.Memory = old.Battery, old.Storage, old.Memory
		d.DetailsAt = old.DetailsAt
		d.MetaAt = old.MetaAt
		d.loading = old.loading
		d.failed = old.failed
	}
	a.devices = list
	if a.store != nil {
		for _, d := range a.devices {
			if !d.connected() {
				continue
			}
			ip, port := d.ipPort()
			_ = a.store.Touch(d.ID, d.label(), d.brand(), ip, port)
		}
	}
	if a.selected == "" || a.deviceByID(a.selected) == nil {
		a.selected = ""
		for _, d := range a.devices {
			if d.connected() {
				a.selected = d.ID
				break
			}
		}
		if a.selected == "" && len(a.devices) > 0 {
			a.selected = a.devices[0].ID
		}
	}
	a.redraw()
}

// applyAutoPresets 在设备连上后自动应用勾了 autoApply 的预设。
func (a *app) applyAutoPresets() {
	if a.store == nil {
		return
	}
	for _, d := range a.devices {
		if !d.connected() {
			continue
		}
		serial := d.bestSerial()
		a.post(func() {
			if a.portsHook[serial] {
				return
			}
			a.portsHook[serial] = true
		})
		rec := a.store.Record(d.ID)
		if rec == nil {
			continue
		}
		for _, p := range rec.Presets {
			if p.AutoApply {
				_ = a.cli.AddReverse(serial, p.DevicePort, p.LocalPort)
			}
		}
	}
}

// ensureDetails 读电量、存储、内存，结果缓存 60 秒。
func (a *app) ensureDetails(d *device) {
	if d == nil || !d.connected() || !a.live() {
		return
	}
	if d.loading || time.Since(d.DetailsAt) < time.Minute {
		return
	}
	d.loading = true
	serial := d.bestSerial()
	id := d.ID
	go func() {
		b := a.cli.GetBattery(serial)
		st := a.cli.GetStorage(serial)
		mem := a.cli.GetMemory(serial)
		a.post(func() {
			if dd := a.deviceByID(id); dd != nil {
				dd.Battery, dd.Storage, dd.Memory = b, st, mem
				dd.DetailsAt = time.Now()
				dd.loading = false
			}
		})
	}()
}

// live 表示现在是真设备（不是演示）。
func (a *app) live() bool { return !a.demo }

// apps 返回设备的应用页缓存。
func (a *app) apps(id string) *appsState {
	st := a.appsCache[id]
	if st == nil {
		st = newAppsState()
		a.appsCache[id] = st
	}
	return st
}

// loadApps 读取设备上的应用列表。
func (a *app) loadApps(d *device, force bool) {
	if d == nil {
		return
	}
	st := a.apps(d.ID)
	if st.loading || (st.loaded && !force) {
		return
	}
	if !d.connected() || !a.live() {
		st.err = "设备未连接"
		return
	}
	st.loading = true
	st.err = ""
	serial, filter, id := d.bestSerial(), st.filter, d.ID
	needMeta := !st.metaOK && !st.metaBusy
	if needMeta {
		st.metaBusy = true
	}
	go func() {
		list, err := a.cli.ListPackages(serial, filter)
		var disabled []string
		if err == nil && filter == adb.AppsAll {
			disabled, _ = a.cli.ListPackages(serial, adb.AppsDisabled)
		}
		a.post(func() {
			s := a.apps(id)
			s.loading = false
			s.loaded = err == nil
			if err != nil {
				s.err = err.Error()
				s.metaBusy = false
				return
			}
			s.list = list
			for _, p := range disabled {
				s.disabled[p] = true
			}
		})
		// 安装信息比较慢，先让列表出现，再补大小和时间。
		if err == nil && needMeta {
			metas, mErr := a.cli.AppMetas(serial)
			a.post(func() {
				s := a.apps(id)
				s.metaBusy = false
				if mErr == nil {
					s.meta = metas
					s.metaOK = true
				}
			})
		}
	}()
}

// reloadApps 换了筛选条件时重新读。
func (a *app) reloadApps(d *device, filter adb.AppFilter) {
	if d == nil {
		return
	}
	st := a.apps(d.ID)
	st.filter = filter
	st.loaded = false
	a.loadApps(d, true)
}

// loadForwards 读取设备的 reverse 转发。
func (a *app) loadForwards(d *device) {
	if d == nil || a.forwardsLoading[d.ID] {
		return
	}
	if a.demo {
		return
	}
	if !d.connected() || !a.live() {
		a.forwardsErr[d.ID] = "设备未连接"
		return
	}
	a.forwardsLoading[d.ID] = true
	serial, id := d.bestSerial(), d.ID
	go func() {
		list, err := a.cli.ReverseForwards(serial)
		a.post(func() {
			a.forwardsLoading[id] = false
			if err != nil {
				a.forwardsErr[id] = err.Error()
				return
			}
			delete(a.forwardsErr, id)
			a.forwards[id] = list
		})
	}()
}

// presets 返回设备的端口预设。
func (a *app) presets(d *device) []store.Preset {
	if d == nil || a.store == nil {
		return nil
	}
	if rec := a.store.Record(d.ID); rec != nil {
		return rec.Presets
	}
	return nil
}

// openConnect 打开连接页。
func (a *app) openConnect() {
	a.selected = ""
	a.conn = &connectState{manual: "", busy: ""}
	a.scan()
}

// scan 用 adb 的 mDNS 找无线调试的设备。
func (a *app) scan() {
	if a.conn == nil {
		return
	}
	if a.demo {
		a.conn.services = demoMDNS()
		return
	}
	c := a.conn
	c.scanning = true
	c.err = ""
	a.redraw()
	go func() {
		list, err := a.cli.MDNSServices()
		a.post(func() {
			c.scanning = false
			if err != nil {
				c.err = err.Error()
				return
			}
			c.services = list
			c.scanned = time.Now()
		})
	}()
}

// connectTo 连接一个无线设备地址。
func (a *app) connectTo(addr string) {
	a.connectToCandidates(addr, nil)
}

// connectHost 连接附近列表里的一台设备：同一台手机可能广告了多个
// 调试端口，全部作为候选逐个尝试。
func (a *app) connectHost(g *hostGroup) {
	if g == nil || len(g.connects) == 0 {
		return
	}
	addrs := make([]string, 0, len(g.connects))
	for _, s := range g.connects {
		addrs = append(addrs, fmt.Sprintf("%s:%d", s.Host, s.Port))
	}
	a.connectToCandidates(addrs[0], addrs)
}

// connectToCandidates 连接 addr，失败或设备没出现时依次尝试 extra。
func (a *app) connectToCandidates(addr string, extra []string) {
	if a.conn == nil {
		a.openConnect()
	}
	if a.demo {
		a.toast("演示模式：已经“连接”到 " + addr)
		a.conn.busy = ""
		a.addDemoWireless(addr)
		return
	}
	c := a.conn
	c.busy = addr
	c.err = ""
	host, _, hasHost := strings.Cut(addr, ":")
	seen := map[string]bool{}
	var candidates []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			candidates = append(candidates, s)
		}
	}
	add(addr)
	for _, s := range extra {
		add(s)
	}
	// 手动输入的地址也能用上附近列表里的其它端口。
	if hasHost {
		for _, s := range c.services {
			if s.ConnectPort() && s.Host == host {
				add(fmt.Sprintf("%s:%d", s.Host, s.Port))
			}
		}
	}
	go func() {
		type outcome struct {
			addr string
			err  error
		}
		// 新旧端口同时试，哪个先让设备出现在 adb 列表里就用哪个；
		// 顺序尝试会被失效端口拖住十几秒。
		results := make(chan outcome, len(candidates))
		for _, cand := range candidates {
			go func(cand string) {
				if err := a.cli.Connect(cand); err != nil {
					results <- outcome{err: err}
					return
				}
				if _, ok := a.waitForSerial(cand); ok {
					results <- outcome{addr: cand}
					return
				}
				_ = a.cli.Disconnect(cand)
				results <- outcome{}
			}(cand)
		}
		var winner string
		var lastErr error
		for i := 0; i < len(candidates); i++ {
			r := <-results
			if r.err != nil {
				lastErr = r.err
			}
			if r.addr != "" {
				winner = r.addr
				break
			}
		}
		var merged []*device
		var found *device
		if winner != "" {
			if raw, err := a.cli.ListDevices(); err == nil {
				merged = a.mergeDevices(raw, true)
				found = findDeviceSerial(merged, winner)
			}
		}
		if found == nil {
			if raw, err := a.cli.ListDevices(); err == nil {
				merged = a.mergeDevices(raw, true)
			}
		}
		a.post(func() {
			c.busy = ""
			if merged != nil {
				a.applyDevices(merged)
			}
			if found != nil {
				c.err = ""
				a.conn = nil
				a.selected = found.ID
				a.tab = 0
				a.ensureDetails(found)
				if found.connected() {
					a.toast("已连接 " + found.label())
				} else {
					a.toast("设备已找到，当前状态：" + found.stateLabel())
				}
				return
			}
			if winner != "" {
				c.err = fmt.Sprintf("连上了 %s，但设备没有出现在列表里。确认手机已解锁、无线调试仍开着，然后点「重新扫描」。", winner)
				a.toast("连接成功，但设备未出现在列表")
				return
			}
			if lastErr != nil {
				c.err = "连接失败：" + lastErr.Error()
				a.toast("连接失败：" + addr)
				return
			}
			c.err = "端口有响应，但设备没有出现在列表里。请确认手机已解锁、无线调试仍开着。"
			a.toast("连接未成功")
		})
	}()
}

// waitForSerial 等指定地址真的出现在 adb 设备列表里，最多 1 秒。
func (a *app) waitForSerial(serial string) ([]adb.Device, bool) {
	var last []adb.Device
	for i := 0; i < 5; i++ {
		raw, err := a.cli.ListDevices()
		if err != nil {
			return nil, false
		}
		last = raw
		for _, d := range raw {
			if d.Serial == serial {
				return raw, true
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return last, false
}

// findDeviceSerial 在合并后的设备里按连接地址找设备。
func findDeviceSerial(list []*device, serial string) *device {
	for _, d := range list {
		for _, s := range d.Serials {
			if s == serial {
				return d
			}
		}
	}
	return nil
}

// pair 用配对码配对；配对端口不能直接用来连接，成功后引导回附近设备列表。
func (a *app) pair(addr, code string) {
	if a.demo {
		a.toast("演示模式：配对成功")
		if a.conn != nil {
			a.conn.pairOpen = false
		}
		return
	}
	if a.conn == nil {
		a.conn = &connectState{}
	}
	c := a.conn
	c.busy = addr
	go func() {
		err := a.cli.Pair(addr, code)
		a.post(func() {
			c.busy = ""
			if err != nil {
				c.err = err.Error()
				return
			}
			c.err = ""
			c.pairOpen = false
			c.pairCode = ""
			a.toast("配对成功，正在刷新附近的设备")
			// 配对端口在配对完成后就关了；重新扫描，让用户点连接
			// 走真正的调试端口。
			a.scan()
		})
	}()
}

// refreshConnect 重新扫描。
func (a *app) refreshConnect() {
	a.scan()
}

// demoMDNS 是演示模式下的发现结果。
func demoMDNS() []adb.MDNSService {
	return []adb.MDNSService{
		{Name: "adb-2f4eb0ad-bZUWJU", Type: "_adb-tls-connect._tcp", Host: "192.168.2.170", Port: 40285},
		{Name: "adb-9c81d7f2-QPLM3X", Type: "_adb-tls-pairing._tcp", Host: "192.168.2.212", Port: 37123},
		{Name: "adb-4a77c1ee-RTKH8W", Type: "_adb-tls-connect._tcp", Host: "192.168.2.212", Port: 38011},
	}
}

// demoWiFiDevices 记录演示模式里新“连接”的地址。
var demoWiFi = []string{}

func (a *app) addDemoWireless(addr string) {
	for _, s := range demoWiFi {
		if s == addr {
			return
		}
	}
	demoWiFi = append(demoWiFi, addr)
}

// loadDemo 造三台设备，方便在没有手机时把界面跑起来看设计。
func (a *app) loadDemo() {
	a.adbOK = true
	a.serverRunning = true
	a.conn = nil
	demoWiFi = []string{"192.168.2.170:40285"}

	pixel := &device{
		ID: "DEMO-PIXEL-8-PRO", Serials: []string{"35281FDH2004Q7"}, State: "device",
		Primary: adb.Device{Serial: "35281FDH2004Q7", State: "device", Model: "Pixel 8 Pro"},
		Props: adb.Props{Model: "Pixel 8 Pro", Brand: "Google", Manufacturer: "Google", Device: "husky",
			Android: "16", SDK: "36", SerialNo: "35281FDH2004Q7", ABI: "arm64-v8a", Fingerprint: "google/husky/husky:16/BP2A.250605.031/1337:user/release-keys"},
		Screen:    adb.Screen{Width: 1344, Height: 2992, Density: 480},
		Battery:   adb.Battery{Level: 82, Status: 2, Temperature: 31, Voltage: 4321, Health: 2},
		Storage:   adb.Storage{TotalKB: 121110528, UsedKB: 64225280, FreeKB: 56885248},
		Memory:    adb.Memory{TotalKB: 7952444, AvailableKB: 3125488},
		DetailsAt: time.Now(),
	}
	mi := &device{
		ID: "DEMO-XIAOMI-14", Serials: []string{"192.168.2.170:40285", "f3b9c1d7"}, State: "device", Wireless: true,
		Primary: adb.Device{Serial: "f3b9c1d7", State: "device", Model: "Xiaomi 14"},
		Props: adb.Props{Model: "Xiaomi 14", Brand: "Xiaomi", Manufacturer: "Xiaomi", Device: "houji",
			Android: "15", SDK: "35", SerialNo: "f3b9c1d7", ABI: "arm64-v8a", Fingerprint: "xiaomi/houji/houji:15/AP3A.240905.015/1337:user/release-keys"},
		Screen:    adb.Screen{Width: 1200, Height: 2670, Density: 440},
		Battery:   adb.Battery{Level: 64, Status: 3, Temperature: 34, Voltage: 4102, Health: 2},
		Storage:   adb.Storage{TotalKB: 244277248, UsedKB: 178257920, FreeKB: 66019328},
		Memory:    adb.Memory{TotalKB: 11632640, AvailableKB: 5242880},
		DetailsAt: time.Now(),
	}
	redmi := &device{
		ID: "DEMO-REDMI-NOTE12", Serials: []string{"192.168.2.212:38011"}, State: "offline", Wireless: true,
		Primary: adb.Device{Serial: "192.168.2.212:38011", State: "offline", Model: "Redmi Note 12"},
		Props: adb.Props{Model: "Redmi Note 12", Brand: "Redmi", Device: "tapas",
			Android: "14", SDK: "34", SerialNo: "DEMO-REDMI-NOTE12", ABI: "arm64-v8a"},
		Screen:    adb.Screen{Width: 1080, Height: 2400, Density: 395},
		DetailsAt: time.Now(),
	}
	pixel.Custom = "Pixel 8 Pro"
	mi.Custom = "小米 14"
	redmi.Custom = "Redmi Note 12"

	a.devices = []*device{pixel, mi, redmi}
	a.selected = pixel.ID
	// 预置几条端口预设，展示设置页与端口页。
	_ = a.store
	if a.store != nil {
		_ = a.store.AddPreset(pixel.ID, store.Preset{ID: "demo-1", Name: "React Native Metro", DevicePort: 8081, LocalPort: 8081, AutoApply: true})
		_ = a.store.AddPreset(pixel.ID, store.Preset{ID: "demo-2", Name: "Web 调试", DevicePort: 9222, LocalPort: 9222})
		_ = a.store.AddPreset(mi.ID, store.Preset{ID: "demo-3", Name: "Expo", DevicePort: 19000, LocalPort: 19000})
	}
	a.forwards = map[string][]adb.Forward{
		pixel.ID: {{DevicePort: 8081, LocalPort: 8081}},
	}
	appList := demoAppPackages()
	st := a.apps(pixel.ID)
	st.list = appList
	st.loaded = true
	st.meta = demoAppMetas(appList)
	st.metaOK = true
	for _, p := range []string{"com.google.android.youtube", "com.android.chrome"} {
		st.disabled[p] = true
	}
	a.apps(mi.ID).list = appList
	a.apps(mi.ID).loaded = true
	a.apps(mi.ID).meta = st.meta
	a.apps(mi.ID).metaOK = true
	a.apps(redmi.ID).err = "设备离线"
}

// demoAppMetas 给演示应用一组稳定的占用空间与安装日期。
func demoAppMetas(pkgs []string) map[string]adb.AppMeta {
	res := map[string]adb.AppMeta{}
	base := time.Date(2025, 6, 1, 12, 0, 0, 0, time.Local)
	for i, pkg := range pkgs {
		r := rand.New(rand.NewPCG(uint64(i+1), 11))
		first := base.AddDate(0, 0, -r.IntN(300))
		res[pkg] = adb.AppMeta{
			SizeKB:       int64(12*1024 + r.IntN(160*1024)),
			FirstInstall: first,
			LastUpdate:   first.AddDate(0, 0, r.IntN(40)),
		}
	}
	return res
}

// demoAppPackages 是演示用的包名。
func demoAppPackages() []string {
	return []string{
		"com.google.android.apps.photos", "com.android.chrome", "com.google.android.youtube",
		"com.google.android.apps.maps", "com.android.settings", "com.google.android.gm",
		"com.google.android.apps.docs", "com.android.vending", "com.google.android.apps.wallet",
		"com.android.dialer", "com.android.messaging", "com.android.camera2",
		"com.android.gallery3d", "com.android.contacts", "com.android.calendar",
		"com.github.android", "com.termux", "com.whatsapp",
		"com.instagram.android", "com.spotify.music", "com.android.systemui",
		"com.android.bluetooth", "com.android.phone", "com.android.shell",
		"com.example.demoapp", "com.xiaomi.mihome", "com.tencent.mm",
	}
}

// demoAppsWithVersions 给演示应用一点随机版本号。
func demoVersion(pkg string) string {
	r := rand.New(rand.NewPCG(uint64(len(pkg)), 7))
	return fmt.Sprintf("%d.%d.%d", 1+r.IntN(9), r.IntN(40), r.IntN(99))
}

// appLabel 从包名推一个容易读的短名字。
func appLabel(pkg string) string {
	if i := strings.LastIndexByte(pkg, '.'); i >= 0 {
		pkg = pkg[i+1:]
	}
	pkg = strings.ReplaceAll(pkg, "_", " ")
	if pkg == "" {
		return "应用"
	}
	r := []rune(pkg)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// appTint 给每个包一个稳定的颜色，占位图标用。
func appTint(pkg string) ui.Color {
	hues := []float64{212, 265, 160, 24, 340, 190, 48, 300}
	var sum int
	for _, r := range pkg {
		sum += int(r)
	}
	h := hues[sum%len(hues)]
	return ui.Oklch(0.68, 0.14, float32(h))
}

// gb 把 KB 写成 GB。
func gb(kb int64) string {
	if kb <= 0 {
		return "—"
	}
	v := float64(kb) / 1024 / 1024
	if v < 1 {
		return fmt.Sprintf("%.0f MB", float64(kb)/1024)
	}
	return fmt.Sprintf("%.1f GB", v)
}

func pct(v, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return math.Min(1, v/total)
}

// saveScreenshot 返回截图保存目录。
func (a *app) screenshotDir() string {
	if a.settings.ScreenshotDir != "" {
		return a.settings.ScreenshotDir
	}
	return store.DownloadDir()
}

// screenshotName 生成一个不重名的文件名。
func screenshotName(dir string) string {
	base := "ADB-Studio-" + time.Now().Format("20060102-150405")
	p := filepath.Join(dir, base+".png")
	for i := 2; ; i++ {
		if _, err := os.Stat(p); err != nil {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s-%d.png", base, i))
	}
}
