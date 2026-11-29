//go:build !cshared

// 桌面 / 服务端入口。嵌入式（Android 的 c-shared 库）走同目录的 cshared.go，
// 两个入口共用 internal/app 里的 Start。
package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"aivideoj/server/internal/app"
)

func main() {
	srv, err := app.Start(app.DefaultConfig())
	if err != nil {
		log.Fatalf("%v", err)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig

	if err := srv.Close(); err != nil {
		log.Printf("关闭时出错: %v", err)
	}
}
