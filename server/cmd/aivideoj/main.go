// 服务端入口：起 HTTP 服务，收到信号后优雅关闭。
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
