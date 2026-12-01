package adb

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Device 是 `adb devices -l` 的一行。
type Device struct {
	Serial      string
	State       string // device / offline / unauthorized / bootloader / recovery / sideload
	Model       string // 来自 devices -l，可能为空
	Product     string
	DeviceName  string
	TransportID string
	USB         string
}

// Connected 表示设备处于可操作状态。
func (d Device) Connected() bool { return d.State == "device" }

// Wireless 表示这是一条 TCP/IP 连接（序列号形如 ip:port）。
func (d Device) Wireless() bool { return strings.Contains(d.Serial, ":") }

// Address 返回无线连接的 ip:port。
func (d Device) Address() string {
	if !d.Wireless() {
		return ""
	}
	return d.Serial
}

// StateLabel 是给界面看的状态文字。
func (d Device) StateLabel() string {
	switch d.State {
	case "device":
		return "已连接"
	case "offline":
		return "离线"
	case "unauthorized":
		return "未授权"
	case "bootloader":
		return "Bootloader"
	case "recovery":
		return "Recovery"
	case "sideload":
		return "Sideload"
	case "connecting":
		return "连接中"
	default:
		if d.State == "" {
			return "未知"
		}
		return d.State
	}
}

// ListDevices 返回 `adb devices -l` 解析出的设备。
func (c *Client) ListDevices() ([]Device, error) {
	out, err := c.Run(15*time.Second, "devices", "-l")
	if err != nil {
		return nil, err
	}
	return ParseDevices(out), nil
}

// ParseDevices 解析 `adb devices -l` 的输出。
func ParseDevices(out string) []Device {
	var list []Device
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r ")
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		d := Device{Serial: fields[0], State: fields[1]}
		for _, f := range fields[2:] {
			k, v, ok := strings.Cut(f, ":")
			if !ok {
				continue
			}
			switch k {
			case "model":
				d.Model = strings.ReplaceAll(v, "_", " ")
			case "product":
				d.Product = v
			case "device":
				d.DeviceName = v
			case "transport_id":
				d.TransportID = v
			case "usb":
				d.USB = v
			}
		}
		list = append(list, d)
	}
	return list
}

// Props 是一组 getprop 的属性，只留下界面用得到的。
type Props struct {
	Model        string
	Brand        string
	Manufacturer string
	Device       string
	Android      string
	SDK          string
	SerialNo     string
	ABI          string
	Fingerprint  string
}

// GetProps 用一次 `getprop` 拿到全部属性，比逐条查询快得多。
func (c *Client) GetProps(serial string) (Props, error) {
	out, err := c.Shell(serial, 15*time.Second, "getprop")
	if err != nil {
		return Props{}, err
	}
	m := parseGetprop(out)
	p := Props{
		Model:        m["ro.product.model"],
		Brand:        m["ro.product.brand"],
		Manufacturer: m["ro.product.manufacturer"],
		Device:       m["ro.product.device"],
		Android:      m["ro.build.version.release"],
		SDK:          m["ro.build.version.sdk"],
		SerialNo:     m["ro.serialno"],
		ABI:          m["ro.product.cpu.abi"],
		Fingerprint:  m["ro.build.fingerprint"],
	}
	if p.Brand == "" {
		p.Brand = p.Manufacturer
	}
	return p, nil
}

// parseGetprop 解析 `[key]: [value]` 形式的属性。
func parseGetprop(out string) map[string]string {
	m := make(map[string]string, 256)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "[") {
			continue
		}
		i := strings.Index(line, "]: [")
		if i < 0 {
			continue
		}
		key := line[1:i]
		val := strings.TrimSuffix(line[i+4:], "]")
		m[key] = val
	}
	return m
}

// Screen 是屏幕尺寸和像素密度。
type Screen struct {
	Width, Height int
	Density       int
}

func (s Screen) String() string {
	if s.Width == 0 {
		return "未知"
	}
	return fmt.Sprintf("%dx%d · %d dpi", s.Width, s.Height, s.Density)
}

// GetScreen 读取 wm size 与 wm density。
func (c *Client) GetScreen(serial string) Screen {
	var s Screen
	out, err := c.Shell(serial, 8*time.Second, "wm size")
	if err == nil {
		var plain, override string
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			lower := strings.ToLower(line)
			if strings.HasPrefix(lower, "physical size:") {
				plain = strings.TrimSpace(line[len("physical size:"):])
			}
			if strings.HasPrefix(lower, "override size:") {
				override = strings.TrimSpace(line[len("override size:"):])
			}
		}
		if override != "" {
			plain = override
		}
		if w, h, ok := parseSize(plain); ok {
			s.Width, s.Height = w, h
		}
	}
	out, err = c.Shell(serial, 8*time.Second, "wm density")
	if err == nil {
		var plain, override int
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			lower := strings.ToLower(line)
			if strings.HasPrefix(lower, "physical density:") {
				plain, _ = strconv.Atoi(strings.TrimSpace(line[len("physical density:"):]))
			}
			if strings.HasPrefix(lower, "override density:") {
				override, _ = strconv.Atoi(strings.TrimSpace(line[len("override density:"):]))
			}
		}
		if override > 0 {
			plain = override
		}
		s.Density = plain
	}
	return s
}

func parseSize(s string) (int, int, bool) {
	w, h, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	if !ok {
		return 0, 0, false
	}
	a, err1 := strconv.Atoi(strings.TrimSpace(w))
	b, err2 := strconv.Atoi(strings.TrimSpace(h))
	if err1 != nil || err2 != nil || a <= 0 || b <= 0 {
		return 0, 0, false
	}
	return a, b, true
}

// Battery 是 `dumpsys battery` 里界面关心的部分。
type Battery struct {
	Level       int
	Status      int
	Temperature int // 摄氏度
	Voltage     int // 毫伏
	Health      int
}

// StatusLabel 把 Android 的电池状态码写成中文。
func (b Battery) StatusLabel() string {
	switch b.Status {
	case 2:
		return "充电中"
	case 3:
		return "放电中"
	case 4:
		return "已充满"
	case 5:
		return "未充电"
	default:
		return "未知"
	}
}

// GetBattery 读取电量信息。
func (c *Client) GetBattery(serial string) Battery {
	var b Battery
	out, err := c.Shell(serial, 8*time.Second, "dumpsys battery")
	if err != nil {
		return b
	}
	m := parseColon(out)
	b.Level, _ = strconv.Atoi(m["level"])
	b.Status, _ = strconv.Atoi(m["status"])
	b.Health, _ = strconv.Atoi(m["health"])
	b.Voltage, _ = strconv.Atoi(m["voltage"])
	if t, err := strconv.Atoi(m["temperature"]); err == nil {
		b.Temperature = t / 10
	}
	return b
}

// parseColon 解析 `key: value` 形式的 dumpsys 输出。
func parseColon(out string) map[string]string {
	m := make(map[string]string, 32)
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		m[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return m
}

// Storage 是 /data 分区的占用。
type Storage struct {
	TotalKB, UsedKB, FreeKB int64
}

// UsedPercent 返回已用百分比。
func (s Storage) UsedPercent() int {
	if s.TotalKB <= 0 {
		return 0
	}
	return int(float64(s.UsedKB) / float64(s.TotalKB) * 100)
}

// GetStorage 读取设备存储占用。
func (c *Client) GetStorage(serial string) Storage {
	var s Storage
	out, err := c.Shell(serial, 8*time.Second, "df -k /data")
	if err != nil {
		return s
	}
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "/data") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		total, err1 := strconv.ParseInt(fields[1], 10, 64)
		used, err2 := strconv.ParseInt(fields[2], 10, 64)
		free, err3 := strconv.ParseInt(fields[3], 10, 64)
		if err1 == nil && err2 == nil && err3 == nil && total > 0 {
			s = Storage{TotalKB: total, UsedKB: used, FreeKB: free}
		}
	}
	return s
}

// Memory 是 /proc/meminfo 的总量与可用量。
type Memory struct {
	TotalKB, AvailableKB int64
}

// GetMemory 读取内存信息。
func (c *Client) GetMemory(serial string) Memory {
	var m Memory
	out, err := c.Shell(serial, 8*time.Second, "cat /proc/meminfo")
	if err != nil {
		return m
	}
	for _, line := range strings.Split(out, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(val), "kB")), 10, 64)
		if err != nil {
			continue
		}
		switch strings.TrimSpace(key) {
		case "MemTotal":
			m.TotalKB = n
		case "MemAvailable":
			m.AvailableKB = n
		}
	}
	return m
}
