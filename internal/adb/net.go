package adb

import (
	"strings"
	"time"
)

// DeviceIP 返回设备在 Wi-Fi 上的 IPv4 地址。
func (c *Client) DeviceIP(serial string) string {
	out, err := c.Shell(serial, 8*time.Second, "ip -f inet addr show wlan0")
	if err == nil {
		if ip := inetAddress(out); ip != "" {
			return ip
		}
	}
	out, err = c.Shell(serial, 8*time.Second, "ip route get 1.1.1.1")
	if err == nil {
		fields := strings.Fields(out)
		for i, f := range fields {
			if f == "src" && i+1 < len(fields) {
				return fields[i+1]
			}
		}
	}
	return ""
}

// inetAddress 从 `inet 192.168.1.5/24` 里取出地址。
func inetAddress(out string) string {
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		for i, f := range fields {
			if f == "inet" && i+1 < len(fields) {
				addr, _, _ := strings.Cut(fields[i+1], "/")
				if strings.Count(addr, ".") == 3 {
					return addr
				}
			}
		}
	}
	return ""
}
