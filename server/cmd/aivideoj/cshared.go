//go:build cshared

// 嵌入式入口：把整个后端编成动态库（libaivideoj.so），由宿主进程加载。
//
//	GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC=aarch64-linux-android21-clang \
//	  go build -tags cshared -buildmode=c-shared -o libaivideoj.so .
//
// 用 build tag 而不是 GOOS 判断，是因为同一份代码也要能在 linux/amd64 上
// 编出来做加载验证——Android 上没有便宜的调试手段，本地先把链路跑通再上真机。
package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"aivideoj/server/internal/app"
)

var (
	embedMu   sync.Mutex
	embedApp  *app.App
	embedAddr string
)

// AIVideojStart 在宿主进程里起后端。dataDir 是宿主给的可写目录（Android 上是
// filesDir），数据库、资源、日志都落在那；addr 可为空，默认 127.0.0.1:18080。
//
// 返回值：0 成功，1 已在运行，-1 dataDir 为空，-2 建目录/日志失败，-3 启动失败。
//
//export AIVideojStart
func AIVideojStart(dataDir *C.char, addr *C.char) (code C.int) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("AIVideojStart panic: %v", r)
			code = -4
		}
	}()

	if dataDir == nil {
		return -1
	}
	dir := C.GoString(dataDir)
	if dir == "" {
		return -1
	}

	embedMu.Lock()
	defer embedMu.Unlock()
	if embedApp != nil {
		return 1
	}

	listen := "127.0.0.1:18080"
	if addr != nil {
		if s := C.GoString(addr); s != "" {
			listen = s
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return -2
	}

	// 嵌入式没有终端，stdout/stderr 在 Android 上等于黑洞，必须落文件。
	// 日志分卷交给预置的轮转脚本或用户手动清，不在这里做。
	if f, err := os.OpenFile(filepath.Join(dir, "server.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		log.SetOutput(io.MultiWriter(os.Stdout, f))
	} else {
		return -2
	}

	backend, err := app.Start(app.Config{
		Addr:        listen,
		DBPath:      filepath.Join(dir, "aivideoj.db"),
		ResourceDir: filepath.Join(dir, "resources"),
		// 嵌入式不托管前端：dist 在 APK 里由 WebView 加载，Go 只提供 /api。
		DistDirs: nil,
	})
	if err != nil {
		log.Printf("嵌入式启动失败: %v", err)
		return -3
	}

	embedApp = backend
	embedAddr = backend.Addr()
	return 0
}

// AIVideojAddr 返回实际监听地址（C 字符串，调用方负责 free）。
// 用固定端口时可以不调它；传空 addr 让它自己挑端口时才需要。
//
//export AIVideojAddr
func AIVideojAddr() *C.char {
	embedMu.Lock()
	defer embedMu.Unlock()
	return C.CString(embedAddr)
}

// AIVideojFree 释放 AIVideojAddr 返回的字符串。
//
//export AIVideojFree
func AIVideojFree(p *C.char) {
	C.free(unsafe.Pointer(p))
}

// AIVideojSetToolDir 指定外部工具（ffmpeg / ffprobe）所在目录。
// Android 上这两个是塞进 jniLibs 的静态二进制，名字必须是 lib*.so 才能被
// 解压到可执行的原生库目录；media 包读的是环境变量，这里直接写进去。
//
//	dir/libffmpeg.so   → AIVIDEOJ_FFMPEG
//	dir/libffprobe.so  → AIVIDEOJ_FFPROBE
//
//export AIVideojSetToolDir
func AIVideojSetToolDir(dir *C.char) {
	if dir == nil {
		return
	}
	d := C.GoString(dir)
	if d == "" {
		return
	}
	os.Setenv("AIVIDEOJ_FFMPEG", filepath.Join(d, "libffmpeg.so"))
	os.Setenv("AIVIDEOJ_FFPROBE", filepath.Join(d, "libffprobe.so"))
}

// AIVideojStop 停服务。宿主进程退出前调用；不调也不会漏数据（SQLite WAL 会落盘）。
//
//export AIVideojStop
func AIVideojStop() {
	embedMu.Lock()
	backend := embedApp
	embedApp = nil
	embedAddr = ""
	embedMu.Unlock()
	if backend != nil {
		if err := backend.Close(); err != nil {
			log.Printf("关闭时出错: %v", err)
		}
	}
}

// c-shared 要求 package main 必须有 main，且它不会被调用。
func main() {}
