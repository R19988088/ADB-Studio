// Package store 保存设置和每台设备的历史（自定义名字、上次的 IP、
// 端口转发预设）。数据是用户配置目录下的两个 JSON 文件。
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Settings 是设置页能改的东西。
type Settings struct {
	ADBPath          string `json:"adbPath"`        // 空表示自动查找
	RefreshSeconds   int    `json:"refreshSeconds"` // 设备列表刷新间隔
	AutoConnect      bool   `json:"autoConnect"`    // 启动时连回上次的无线设备
	ScreenshotDir    string `json:"screenshotDir"`  // 空表示系统下载目录
	MirrorFPS        int    `json:"mirrorFps"`      // 镜像每秒刷新帧数
	MirrorMaxSide    int    `json:"mirrorMaxSide"`  // 镜像长边像素上限，0 表示原始
	TCPIPPort        int    `json:"tcpipPort"`      // 无线调试默认端口
	ConfirmUninstall bool   `json:"confirmUninstall"`
}

// DefaultSettings 是新用户看到的设置。
func DefaultSettings() Settings {
	return Settings{
		RefreshSeconds:   3,
		AutoConnect:      true,
		MirrorFPS:        8,
		MirrorMaxSide:    960,
		TCPIPPort:        5555,
		ConfirmUninstall: true,
	}
}

// Preset 是一台设备上保存的端口转发预设。
type Preset struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	DevicePort int    `json:"devicePort"`
	LocalPort  int    `json:"localPort"`
	AutoApply  bool   `json:"autoApply"`
}

// Label 是预设显示的名字。
func (p Preset) Label() string {
	if p.Name != "" {
		return p.Name
	}
	return "设备 " + itoa(p.DevicePort) + " → 本机 " + itoa(p.LocalPort)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

// DeviceRecord 是一台设备的历史。
type DeviceRecord struct {
	Serial     string    `json:"serial"`
	CustomName string    `json:"customName"`
	Model      string    `json:"model"`
	Brand      string    `json:"brand"`
	LastIP     string    `json:"lastIp"`
	LastPort   int       `json:"lastPort"`
	LastSeen   time.Time `json:"lastSeen"`
	Presets    []Preset  `json:"presets"`
}

// Display 是给界面看的名字。
func (r DeviceRecord) Display() string {
	if r.CustomName != "" {
		return r.CustomName
	}
	if r.Model != "" {
		return r.Model
	}
	return r.Serial
}

// Store 同时持有设置和设备历史。
type Store struct {
	mu       sync.Mutex
	dir      string
	settings Settings
	devices  map[string]*DeviceRecord
}

type historyFile struct {
	Devices []*DeviceRecord `json:"devices"`
}

// Open 读取（或创建）用户数据目录。
func Open() (*Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "ADBStudioGo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, settings: DefaultSettings(), devices: map[string]*DeviceRecord{}}
	if data, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		_ = json.Unmarshal(data, &s.settings)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "devices.json")); err == nil {
		var f historyFile
		if json.Unmarshal(data, &f) == nil {
			for _, d := range f.Devices {
				if d != nil && d.Serial != "" {
					s.devices[d.Serial] = d
				}
			}
		}
	}
	if s.settings.RefreshSeconds <= 0 {
		s.settings.RefreshSeconds = 3
	}
	if s.settings.MirrorFPS <= 0 {
		s.settings.MirrorFPS = 8
	}
	return s, nil
}

// Dir 返回数据目录。
func (s *Store) Dir() string { return s.dir }

// Settings 返回设置的一份拷贝。
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// SetSettings 保存设置。
func (s *Store) SetSettings(v Settings) error {
	s.mu.Lock()
	s.settings = v
	s.mu.Unlock()
	return s.saveSettings()
}

func (s *Store) saveSettings() error {
	s.mu.Lock()
	data, err := json.MarshalIndent(s.settings, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.dir, "settings.json"), data)
}

// Record 返回设备历史；没有时返回 nil。
func (s *Store) Record(serial string) *DeviceRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.devices[serial]; d != nil {
		cp := *d
		cp.Presets = append([]Preset(nil), d.Presets...)
		return &cp
	}
	return nil
}

// Records 返回全部历史，最近使用的在前。
func (s *Store) Records() []*DeviceRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*DeviceRecord, 0, len(s.devices))
	for _, d := range s.devices {
		cp := *d
		cp.Presets = append([]Preset(nil), d.Presets...)
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out
}

// RecordByIP 用上次的 IP 找设备，用于离线设备认身份。
func (s *Store) RecordByIP(ip string) *DeviceRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.devices {
		if d.LastIP == ip {
			cp := *d
			cp.Presets = append([]Preset(nil), d.Presets...)
			return &cp
		}
	}
	return nil
}

// Touch 记录一台设备最近一次出现的信息。
func (s *Store) Touch(serial, model, brand, ip string, port int) error {
	s.mu.Lock()
	d := s.devices[serial]
	if d == nil {
		d = &DeviceRecord{Serial: serial}
		s.devices[serial] = d
	}
	if model != "" {
		d.Model = model
	}
	if brand != "" {
		d.Brand = brand
	}
	if ip != "" {
		d.LastIP, d.LastPort = ip, port
	}
	d.LastSeen = time.Now()
	s.mu.Unlock()
	return s.saveDevices()
}

// SetCustomName 改设备名字。
func (s *Store) SetCustomName(serial, name string) error {
	s.mu.Lock()
	d := s.devices[serial]
	if d == nil {
		d = &DeviceRecord{Serial: serial}
		s.devices[serial] = d
	}
	d.CustomName = name
	s.mu.Unlock()
	return s.saveDevices()
}

// AddPreset 给设备加一条端口转发预设。
func (s *Store) AddPreset(serial string, p Preset) error {
	s.mu.Lock()
	d := s.devices[serial]
	if d == nil {
		d = &DeviceRecord{Serial: serial}
		s.devices[serial] = d
	}
	d.Presets = append(d.Presets, p)
	s.mu.Unlock()
	return s.saveDevices()
}

// UpdatePreset 修改预设。
func (s *Store) UpdatePreset(serial string, p Preset) error {
	s.mu.Lock()
	if d := s.devices[serial]; d != nil {
		for i := range d.Presets {
			if d.Presets[i].ID == p.ID {
				d.Presets[i] = p
			}
		}
	}
	s.mu.Unlock()
	return s.saveDevices()
}

// RemovePreset 删除预设。
func (s *Store) RemovePreset(serial, id string) error {
	s.mu.Lock()
	if d := s.devices[serial]; d != nil {
		var keep []Preset
		for _, p := range d.Presets {
			if p.ID != id {
				keep = append(keep, p)
			}
		}
		d.Presets = keep
	}
	s.mu.Unlock()
	return s.saveDevices()
}

// ClearPresets 清空一台设备的预设。
func (s *Store) ClearPresets(serial string) error {
	s.mu.Lock()
	if d := s.devices[serial]; d != nil {
		d.Presets = nil
	}
	s.mu.Unlock()
	return s.saveDevices()
}

func (s *Store) saveDevices() error {
	s.mu.Lock()
	f := historyFile{}
	for _, d := range s.devices {
		f.Devices = append(f.Devices, d)
	}
	data, err := json.MarshalIndent(f, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.dir, "devices.json"), data)
}

// writeAtomic 先写临时文件再改名，避免写一半时崩溃留下坏文件。
func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return nil
}

// DownloadDir 返回系统下载目录，找不到时退回用户数据目录。
func DownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	candidates := []string{
		filepath.Join(home, "Downloads"),
		filepath.Join(home, "下载"),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return home
}
