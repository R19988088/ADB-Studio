package adb

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Screenshot 用 exec-out screencap -p 截一张 PNG。
func (c *Client) Screenshot(serial string) ([]byte, error) {
	data, err := c.ExecOut(serial, 20*time.Second, "screencap", "-p")
	if err != nil {
		return nil, err
	}
	if len(data) < 8 {
		return nil, fmt.Errorf("截屏失败：设备没有返回图像")
	}
	return data, nil
}

// KeyCode 是 Android 的按键码。
type KeyCode int

// 界面用到的按键。
const (
	KeyBack    KeyCode = 4
	KeyHome    KeyCode = 3
	KeyMenu    KeyCode = 82
	KeyEnter   KeyCode = 66
	KeyPower   KeyCode = 26
	KeyWakeUp  KeyCode = 224
	KeySleep   KeyCode = 223
	KeyVolumeU KeyCode = 24
	KeyVolumeD KeyCode = 25
	KeyApp     KeyCode = 187
	KeyDelete  KeyCode = 67
)

// InputKey 发送一个按键事件。
func (c *Client) InputKey(serial string, key KeyCode) error {
	_, err := c.Shell(serial, 10*time.Second, fmt.Sprintf("input keyevent %d", key))
	return err
}

// InputTap 点击屏幕上的一个点。
func (c *Client) InputTap(serial string, x, y int) error {
	_, err := c.Shell(serial, 10*time.Second, fmt.Sprintf("input tap %d %d", x, y))
	return err
}

// InputSwipe 在屏幕上滑动。
func (c *Client) InputSwipe(serial string, x1, y1, x2, y2 int, ms int) error {
	if ms < 30 {
		ms = 30
	}
	_, err := c.Shell(serial, 15*time.Second, fmt.Sprintf("input swipe %d %d %d %d %d", x1, y1, x2, y2, ms))
	return err
}

// InputText 把文字打进设备。
//
// `input text` 只稳定支持 ASCII；非 ASCII 的字符先试试 ADBKeyboard 的
// 广播（装了它的设备就能输入中文），不行再退回 input text。
// delay 是每个字符之间的等待，0 表示一次发完。
func (c *Client) InputText(serial, text string, delay time.Duration) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if !isASCII(text) {
		if c.sendViaADBKeyboard(serial, text) == nil {
			return nil
		}
	}
	if delay <= 0 {
		return c.inputTextChunk(serial, text)
	}
	runes := []rune(text)
	for i, r := range runes {
		if i > 0 {
			time.Sleep(delay)
		}
		if err := c.inputTextChunk(serial, string(r)); err != nil {
			return err
		}
	}
	return nil
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

// sendViaADBKeyboard 用 ADBKeyboard 的广播输入 Unicode（含表情）。
func (c *Client) sendViaADBKeyboard(serial, text string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	// ADBKeyboard 接受 ADB_INPUT_B64 的 base64 文本，避免引号与空格问题。
	cmd := fmt.Sprintf("am broadcast -a ADB_INPUT_B64 --es msg %s", encoded)
	out, err := c.Shell(serial, 15*time.Second, cmd)
	if err != nil {
		return err
	}
	if strings.Contains(out, "Broadcast completed") && !strings.Contains(out, "result=0") {
		return nil
	}
	return fmt.Errorf("ADBKeyboard 未安装")
}

func (c *Client) inputTextChunk(serial, text string) error {
	escaped := escapeInputText(text)
	_, err := c.Shell(serial, 10*time.Second, "input text "+escaped)
	return err
}

// escapeInputText 按 `input text` 的规则转义：空格写成 %s，shell 的
// 特殊字符加反斜杠。
func escapeInputText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case ' ':
			b.WriteString("%s")
		case '\n':
			b.WriteString("%s")
		case '\\', '\'', '"', '&', '<', '>', ';', '(', ')', '|', '$', '`', '*', '?', '[', ']', '{', '}', '~', '#', '!':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			if r == utf8.RuneError {
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Reboot 重启设备，mode 可以是 ""、"recovery"、"bootloader"、"fastboot"。
func (c *Client) Reboot(serial, mode string) error {
	args := []string{"reboot"}
	if mode != "" {
		args = append(args, mode)
	}
	// 重启时设备会断开，这不一定是错误。
	_, err := c.Run(20*time.Second, append([]string{"-s", serial}, args...)...)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "closed") {
		return nil
	}
	return err
}

// Shutdown 关机。
func (c *Client) Shutdown(serial string) error {
	_, err := c.Shell(serial, 10*time.Second, "reboot -p")
	return err
}
