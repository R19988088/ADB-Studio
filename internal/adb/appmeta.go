package adb

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// AppMeta 是一个应用的安装信息：占用空间和安装/更新时间。
// 时间来自 dumpsys package --checkin，空间来自 du 对 codePath 目录的统计。
type AppMeta struct {
	SizeKB       int64
	FirstInstall time.Time
	LastUpdate   time.Time
}

// AppMetas 读取设备上所有应用的安装信息。
// 只依赖 pm list packages、dumpsys package --checkin 和 du，通常 2 秒内完成。
func (c *Client) AppMetas(serial string) (map[string]AppMeta, error) {
	dirs, err := c.appDirs(serial)
	if err != nil {
		return nil, err
	}

	metas := make(map[string]AppMeta, len(dirs))
	times := map[string]pkgTime{}
	if out, err := c.Shell(serial, 25*time.Second, "dumpsys package --checkin"); err == nil {
		times = parseCheckinTimes(out)
	}
	for pkg := range dirs {
		t := times[pkg]
		if t.first.IsZero() {
			t.first = t.last
		}
		metas[pkg] = AppMeta{
			FirstInstall: t.first,
			LastUpdate:   t.last,
		}
	}

	// 按目录去重后批量 du。系统应用常常共享目录，不能按包逐个算。
	seen := map[string]bool{}
	var unique []string
	for _, dir := range dirs {
		if dir != "" && !seen[dir] {
			seen[dir] = true
			unique = append(unique, dir)
		}
	}
	sizes := c.appDirSizes(serial, unique)
	for pkg, dir := range dirs {
		m := metas[pkg]
		m.SizeKB = sizes[dir]
		metas[pkg] = m
	}
	return metas, nil
}

// appDirs 用 pm list packages -f 得到每个包的 base.apk 所在目录。
func (c *Client) appDirs(serial string) (map[string]string, error) {
	out, err := c.ShellArgs(serial, 25*time.Second, "pm", "list", "packages", "-f", "--user", "0")
	if err != nil {
		return nil, err
	}
	return parsePackageDirs(out), nil
}

func parsePackageDirs(out string) map[string]string {
	dirs := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "package:") {
			continue
		}
		rest := strings.TrimPrefix(line, "package:")
		eq := strings.LastIndexByte(rest, '=')
		if eq <= 0 {
			continue
		}
		path, pkg := rest[:eq], strings.TrimSpace(rest[eq+1:])
		if pkg == "" {
			continue
		}
		if slash := strings.LastIndexByte(path, '/'); slash > 0 {
			path = path[:slash]
		}
		dirs[pkg] = path
	}
	return dirs
}

type pkgTime struct {
	first time.Time
	last  time.Time
}

// parseCheckinTimes 解析 dumpsys package --checkin。
// pkg 行第 5 个字段是 lastUpdateTime；紧随其后的 pkg-usr 行第 6 个字段
// 是 user 0 的 firstInstallTime。两者都是毫秒时间戳。
func parseCheckinTimes(out string) map[string]pkgTime {
	res := map[string]pkgTime{}
	cur := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "pkg,"):
			f := strings.Split(line, ",")
			if len(f) < 5 {
				continue
			}
			cur = f[1]
			m := res[cur]
			if n, err := strconv.ParseInt(f[4], 10, 64); err == nil && n > 0 {
				m.last = time.UnixMilli(n)
			}
			res[cur] = m
		case strings.HasPrefix(line, "pkg-usr,"):
			if cur == "" {
				continue
			}
			f := strings.Split(line, ",")
			if len(f) < 6 || f[1] != "0" {
				continue
			}
			n, err := strconv.ParseInt(f[5], 10, 64)
			if err != nil || n <= 0 {
				continue
			}
			m := res[cur]
			m.first = time.UnixMilli(n)
			res[cur] = m
		}
	}
	return res
}

func parseDuSizes(out string) map[string]int64 {
	sizes := map[string]int64{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		kb, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil || kb <= 0 {
			continue
		}
		sizes[f[1]] = kb
	}
	return sizes
}

const appMetaBatch = 90

func (c *Client) appDirSizes(serial string, dirs []string) map[string]int64 {
	sizes := map[string]int64{}
	for i := 0; i < len(dirs); i += appMetaBatch {
		end := i + appMetaBatch
		if end > len(dirs) {
			end = len(dirs)
		}
		chunk := dirs[i:end]
		// du 碰到无权限的 oat 目录会返回非 0，但正常目录的体积仍会写进 stdout。
		// 屏蔽 stderr 并强制成功，避免整批结果被丢弃。
		cmd := "du -sk " + strings.Join(chunk, " ") + " 2>/dev/null || true"
		out, _ := c.Shell(serial, 30*time.Second, cmd)
		for k, v := range parseDuSizes(out) {
			sizes[k] = v
		}
	}
	return sizes
}

// HumanSize 把 KB 转成适合列表显示的大小。
func HumanSize(kb int64) string {
	if kb <= 0 {
		return ""
	}
	mb := float64(kb) / 1024
	if mb >= 1024 {
		return fmt.Sprintf("%.1f GB", mb/1024)
	}
	if mb >= 100 {
		return fmt.Sprintf("%.0f MB", mb)
	}
	if mb >= 1 {
		return fmt.Sprintf("%.1f MB", mb)
	}
	return fmt.Sprintf("%d KB", kb)
}
