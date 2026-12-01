// ADB Studio 的入口：一个用 mygo 原生 UI 写的跨平台 Android 设备管理器。
//
//	go run .
package main

import (
	"log"

	"adbstudio/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
