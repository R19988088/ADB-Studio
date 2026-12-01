# ADB Studio（Go 版）

用 Go 重写的 Android 设备管理器，界面用 [mygo](https://github.com/egoist/mygo) 原生绘制：GPU 渲染、无网页、无 cgo，Windows / macOS / Linux 一套代码。设计参考 MyGo 云音乐：左侧设备栏 + 右侧内容区、圆角卡片、克制的浅色 / 深色主题。

原项目：[Zaphkiel-Ivanovna/adb-studio](https://github.com/Zaphkiel-Ivanovna/adb-studio)，一个 SwiftUI 的 macOS 应用；这个版本把功能完整搬到了 Go，并把平台限制去掉了。

## 下载

正式版 **0.8.2** 见 [Releases](https://github.com/R19988088/ADB-Studio/releases/tag/v0.8.2)：Windows、macOS、Linux 二进制与源码包。更新内容见 [CHANGELOG.md](CHANGELOG.md)。

![概览](docs/shots/01-overview-light.png)

## 功能

- **设备管理**：USB / 无线设备列表，`adb devices -l` 自动刷新；同一台设备的 USB 与无线连接会按 `ro.serialno` 合并成一条记录，自定义名称、上次 IP 都会保存。
- **托盘与单实例**：关闭主窗口后收进通知区，托盘菜单可以重新打开或退出；Windows 上再次启动会自动结束旧实例。
- **设备信息**：型号、品牌、Android 版本、SDK、序列号、ABI、连接方式；屏幕分辨率 / 密度 / dp 尺寸；电量、温度、电压；存储与内存占用。
- **工具**：截图（写剪贴板或另存为）、返回 / 主页 / 多任务 / 回车 / 电源 / 音量等快捷按键、向设备输入文字（可调逐字间隔）、一键开启 `adb tcpip` 无线调试。
- **应用管理**：安装 APK（拖进窗口或选择文件，支持批量、进度与取消）；已安装应用列表，按全部 / 用户 / 系统 / 已停用筛选、搜索、启动、停止、停用 / 启用、卸载、打开应用设置、查看版本；支持按标题、安装时间、占用空间排序，并可切换升降序；列表右侧显示每个应用的占用空间和安装日期（首装时间），进入页面后异步补齐，不阻塞列表显示。

![应用](docs/shots/04-apps.png)

- **端口转发**：`adb reverse` 列表、添加、删除、全部删除；可把常用端口组合存成预设，连接设备时自动应用。
- **无线连接**：mDNS 扫描（`adb mdns services`）、IP:端口直连、Android 11+ 配对码配对。
- **电源**：重启系统 / Recovery / Bootloader / Fastboot、关机、息屏、唤醒、锁屏。
- **屏幕镜像**：在独立窗口里看手机画面，点击 = tap、拖动 = swipe；顶部有返回 / 主页 / 多任务 / 电源，底部可以把文字发到手机当前输入框。

## 运行

需要 Go 1.27+（与本机 `go.mod` 一致；低版本可以把 `go.mod` 里的 `go` 行下调到 1.24 再试）。

```bash
go run .
```

打包：

```bash
# Windows（GUI 子系统，不弹 cmd 窗口；-s -w 去掉调试符号）
go build -trimpath -buildvcs=false -ldflags "-s -w -H=windowsgui" -o dist/ADB-Studio.exe .

# macOS（Apple Silicon）
GOOS=darwin GOARCH=arm64 go build -ldflags "-s -w" -o dist/ADB-Studio .

# Linux
GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o dist/ADB-Studio .
```

`-H=windowsgui` 会把 PE 子系统设为 GUI，双击 exe 不会再出现命令行窗口；`-s -w` 去掉符号表和 DWARF 调试信息。

程序本身不依赖 cgo，交叉编译可以直接出目标平台的可执行文件；macOS 想做成 `.app` 只需把二进制放进 `ADB-Studio.app/Contents/MacOS/` 并补一个 `Info.plist`。

### 演示模式

没有设备也想看界面：

```powershell
$env:ADBSTUDIO_DEMO="1"; go run .
```

会载入三台假设备（Pixel 8 Pro / 小米 14 / Redmi Note 12），带完整信息、应用列表和端口转发，不会调用真实 adb。

## ADB

优先级：设置里指定的路径 → 环境变量 `ADB` → 程序同目录的 `adb(.exe)` / `platform-tools/adb` → `PATH` → `ANDROID_HOME` / `ANDROID_SDK_ROOT` / 常见 SDK 安装位置。

没有装 platform-tools 时，在「设置 → ADB」里点“浏览…”选中 `adb.exe` 即可，旁边有“检测”确认能不能跑。

## 设置与数据

配置写在系统配置目录：`os.UserConfigDir()/ADBStudioGo/`

- `settings.json`：ADB 路径、刷新间隔、启动时自动连接、截图目录、镜像帧率与长边上限、TCP/IP 端口、卸载前确认。
- `devices.json`：设备自定义名称、上次 IP / 端口、端口预设。写入用临时文件 + rename，避免写一半断电留下坏文件。

## 屏幕镜像的取舍

镜像没有用 scrcpy 的 H.264 串流，而是 `adb exec-out screencap -p` 轮询 + GPU 纹理上传：

- 优点：任何 Android 版本、任何设备都能用，手机端不用装 server，不挑连接方式。
- 代价：帧率受截图速度限制（默认 8 fps，可调到 20），不适合打高帧率游戏。要玩游戏请用 scrcpy；这个窗口负责看消息、点按钮、演示和截屏。

点击 / 滑动通过 `input tap` / `input swipe` 注入，画面坐标会按等比留边换算成设备像素。

![镜像](docs/shots/10-mirror.png)

## 中文输入

`adb shell input text` 只稳定支持 ASCII。输入中文或表情时，程序会先尝试 ADBKeyboard 的广播（`ADB_INPUT_B64`）；装了 [ADBKeyboard](https://github.com/senzhk/ADBKeyBoard) 并设为默认输入法就能用，没装则回落到 `input text`，界面上有说明。

## 快捷键

| 快捷键 | 动作 |
| --- | --- |
| `Ctrl/Cmd + R` | 刷新设备 |
| `Ctrl/Cmd + K` | 连接无线设备 |
| `Ctrl/Cmd + ,` | 设置 |
| `Ctrl/Cmd + F` | 搜索设备 |
| `Esc` | 关闭弹层 / 取消重命名 |

## 代码结构

```
main.go                 入口
internal/adb/           adb 命令封装：设备、属性、截图、输入、应用、端口、配对、网络
internal/store/         设置与设备记录的 JSON 持久化
internal/app/           mygo 界面
  app.go                窗口、菜单、刷新循环
  state.go              应用状态、设备合并、演示数据
  theme.go              配色、卡片、按钮等设计 token
  icons.go              内置 SVG 图标
  ui_main.go            侧边栏、设备页、页签
  ui_pages.go           概览、工具、电源
  ui_apps.go            APK 安装、应用列表
  ui_ports.go           端口转发与预设
  ui_connect.go         无线连接、配对弹层
  ui_settings.go        设置窗口
  mirror.go             镜像窗口与轮询
  actions.go            各个操作的副作用
docs/shots/             离屏渲染出的界面截图（go test 生成）
```

界面截图由 `internal/app/shot_test.go` 用 `ui.Tester` 离屏渲染，`go test ./internal/app -run TestShots` 重新生成到 `docs/shots/`。

## 已知限制

- 没有在真机上做完整回归：开发环境里 `adb devices` 为空，功能路径是按 adb 输出格式与 Swift 原实现对齐的；接上设备后如果某个解析不对，改 `internal/adb` 里对应的解析函数即可。
- 无线配对依赖 `adb pair`，要求 platform-tools 30+ 与 Android 11+。
- 镜像帧率见上；深色 / 浅色跟随系统，暂没有手动切换开关。
