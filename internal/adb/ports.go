package adb

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Forward 是一条 adb reverse 转发：设备上的 DevicePort 转到电脑的 LocalPort。
type Forward struct {
	DevicePort int    // 设备侧端口，tcp:<port>
	LocalPort  int    // 电脑侧端口
	DeviceName string // localabstract:<name> 时非空
}

// String 是给人看的形式。
func (f Forward) String() string {
	if f.DeviceName != "" {
		return fmt.Sprintf("%s → 本机 %d", f.DeviceName, f.LocalPort)
	}
	return fmt.Sprintf("设备 %d → 本机 %d", f.DevicePort, f.LocalPort)
}

// ReverseForwards 列出设备的 reverse 转发。
func (c *Client) ReverseForwards(serial string) ([]Forward, error) {
	out, err := c.Shell(serial, 12*time.Second, "reverse --list")
	if err != nil {
		return nil, err
	}
	return parseForwards(out), nil
}

func parseForwards(out string) []Forward {
	var list []Forward
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 {
			continue
		}
		// 带 -s 时输出可以是 "tcp:8081 tcp:8081"，也可以带序列号。
		if len(fields) >= 3 && !strings.Contains(fields[0], ":") {
			fields = fields[1:]
		}
		if len(fields) < 2 {
			continue
		}
		left, right := fields[0], fields[1]
		var f Forward
		switch {
		case strings.HasPrefix(left, "tcp:"):
			f.DevicePort, _ = strconv.Atoi(strings.TrimPrefix(left, "tcp:"))
		case strings.HasPrefix(left, "localabstract:"):
			f.DeviceName = strings.TrimPrefix(left, "localabstract:")
		case strings.HasPrefix(left, "localreserved:"), strings.HasPrefix(left, "localfilesystem:"):
			f.DeviceName = left
		}
		if strings.HasPrefix(right, "tcp:") {
			f.LocalPort, _ = strconv.Atoi(strings.TrimPrefix(right, "tcp:"))
		}
		if f.DevicePort == 0 && f.DeviceName == "" {
			continue
		}
		list = append(list, f)
	}
	return list
}

// AddReverse 建立一条转发：设备端口 → 电脑端口。
func (c *Client) AddReverse(serial string, devicePort, localPort int) error {
	if devicePort <= 0 || localPort <= 0 || devicePort > 65535 || localPort > 65535 {
		return fmt.Errorf("端口要在 1-65535 之间")
	}
	out, err := c.Run(20*time.Second, "-s", serial, "reverse",
		fmt.Sprintf("tcp:%d", devicePort), fmt.Sprintf("tcp:%d", localPort))
	if err != nil {
		return err
	}
	_ = out
	return nil
}

// RemoveReverse 删除设备端口上的转发。
func (c *Client) RemoveReverse(serial string, devicePort int) error {
	_, err := c.Run(12*time.Second, "-s", serial, "reverse", "--remove", fmt.Sprintf("tcp:%d", devicePort))
	return err
}

// RemoveAllReverse 删除全部转发。
func (c *Client) RemoveAllReverse(serial string) error {
	_, err := c.Run(12*time.Second, "-s", serial, "reverse", "--remove-all")
	return err
}

// Tcpip 让设备在指定端口打开 TCP/IP 调试。
func (c *Client) Tcpip(serial string, port int) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("端口要在 1-65535 之间")
	}
	_, err := c.Run(15*time.Second, "-s", serial, "tcpip", strconv.Itoa(port))
	return err
}

// Connect 连接一台无线设备（ip:port）。
func (c *Client) Connect(address string) error {
	address, err := normalizeAddress(address, 5555)
	if err != nil {
		return err
	}
	out, err := c.Run(15*time.Second, "connect", address)
	if err != nil {
		return err
	}
	lower := strings.ToLower(out)
	switch {
	case strings.Contains(lower, "connected to"), strings.Contains(lower, "already connected"):
		return nil
	case strings.Contains(lower, "failed"), strings.Contains(lower, "unable"):
		return fmt.Errorf("%s", strings.TrimSpace(out))
	default:
		return nil
	}
}

// Disconnect 断开一台无线设备。
func (c *Client) Disconnect(address string) error {
	address, err := normalizeAddress(address, 5555)
	if err != nil {
		return err
	}
	out, err := c.Run(12*time.Second, "disconnect", address)
	if err != nil && !strings.Contains(out, "disconnected") {
		return err
	}
	return nil
}

// Pair 用配对码配对设备，address 是配对服务的 ip:port。
func (c *Client) Pair(address, code string) error {
	address, err := normalizeAddress(address, 0)
	if err != nil {
		return err
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return fmt.Errorf("请输入设备上显示的配对码")
	}
	out, err := c.Run(40*time.Second, "pair", address, code)
	msg := strings.TrimSpace(out)
	if err != nil {
		msg = err.Error()
	}
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "successfully paired"):
		return nil
	case strings.Contains(lower, "protocol fault"), strings.Contains(lower, "couldn't read status"):
		return fmt.Errorf("配对码已失效或连接中断，请在设备上重新生成配对码")
	case strings.Contains(lower, "wrong password"), strings.Contains(lower, "incorrect"):
		return fmt.Errorf("配对码不正确，请核对后重试")
	case strings.Contains(lower, "connection refused"):
		return fmt.Errorf("连接被拒绝：确认设备已打开无线调试并处于配对模式")
	case strings.Contains(lower, "no route to host"), strings.Contains(lower, "network is unreachable"):
		return fmt.Errorf("无法访问设备：确认两台设备在同一网络")
	case strings.Contains(lower, "failed"), strings.Contains(lower, "error"):
		return fmt.Errorf("%s", msg)
	}
	if err != nil {
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func normalizeAddress(address string, defaultPort int) (string, error) {
	address = strings.TrimSpace(address)
	address = strings.TrimPrefix(address, "adb://")
	address = strings.TrimSuffix(address, "/")
	if address == "" {
		return "", fmt.Errorf("请输入设备地址")
	}
	if !strings.Contains(address, ":") {
		if defaultPort > 0 {
			address = fmt.Sprintf("%s:%d", address, defaultPort)
		}
	}
	return address, nil
}

// MDNSService 是 `adb mdns services` 发现的一条服务。
type MDNSService struct {
	Name string
	Type string // _adb-tls-connect._tcp / _adb-tls-pairing._tcp / _adb._tcp
	Host string
	Port int
}

// ConnectPort 报告这是不是可以用来连接的端口。
func (s MDNSService) ConnectPort() bool {
	return strings.Contains(s.Type, "connect") || strings.Contains(s.Type, "_adb._tcp")
}

// PairPort 报告这是不是配对端口。
func (s MDNSService) PairPort() bool {
	return strings.Contains(s.Type, "pairing")
}

// MDNSServices 用 adb 自带的 mDNS 发现无线调试的设备，返回原始服务列表。
func (c *Client) MDNSServices() ([]MDNSService, error) {
	return c.MDNSServicesTimeout(12 * time.Second)
}

// MDNSServicesTimeout 是带超时的 mDNS 扫描；启动时用较短超时，
// 避免网络里没有 Bonjour 时拖住自动连接。
func (c *Client) MDNSServicesTimeout(d time.Duration) ([]MDNSService, error) {
	out, err := c.Run(d, "mdns", "services")
	if err != nil {
		return nil, err
	}
	return parseMDNSServices(out), nil
}

// parseMDNSServices 解析 `adb mdns services` 的输出。
func parseMDNSServices(out string) []MDNSService {
	var list []MDNSService
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "List of") {
			continue
		}
		var name, typ, addr string
		// 正常输出是「名字<TAB>类型<TAB>ip:port」，但同一台手机出现
		// 重复服务时名字里会多出 " (2)"，按空白切会把类型切丢。
		if parts := strings.Split(line, "\t"); len(parts) >= 3 {
			name = strings.TrimSpace(parts[0])
			typ = strings.TrimSpace(parts[1])
			addr = strings.TrimSpace(parts[2])
		} else {
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			addr = fields[len(fields)-1]
			for _, f := range fields {
				if strings.HasPrefix(f, "_") {
					typ = f
					break
				}
			}
			if typ == "" {
				continue
			}
			name = strings.TrimSpace(strings.Join(fields[:len(fields)-2], " "))
		}
		typ = strings.TrimSuffix(typ, ".")
		host, portStr, ok := strings.Cut(addr, ":")
		if !ok {
			continue
		}
		port, err := strconv.Atoi(portStr)
		if err != nil {
			continue
		}
		list = append(list, MDNSService{Name: name, Type: typ, Host: host, Port: port})
	}
	return list
}
