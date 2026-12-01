//go:build !windows

package app

// 非 Windows 平台暂不做单实例接管；同一时间运行多个实例时各自独立。
func stopPreviousInstance() {}
