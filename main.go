package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

func main() {
	var port int
	var open bool
	var dir string
	flag.IntVar(&port, "port", 17867, "仅使用本机 127.0.0.1")
	flag.BoolVar(&open, "open", false, "打开工作台")
	flag.StringVar(&dir, "data-dir", "", "SQLite 目录")
	hubPort := flag.Int("hub-port", 17870, "机器人中心本机端口")
	flag.Parse()
	if *hubPort < 1 || *hubPort > 65535 {
		fmt.Fprintln(os.Stderr, "机器人中心端口无效")
		os.Exit(2)
	}
	if dir == "" {
		dir = filepath.Join(".", "data")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		fmt.Fprintln(os.Stderr, "寻居端口被占用，请确认本机服务是否已启动。")
		os.Exit(1)
	}
	defer listener.Close()
	a, err := newHousing(dir, "http://127.0.0.1:"+strconv.Itoa(*hubPort))
	if err != nil {
		fmt.Fprintln(os.Stderr, "无法打开本机数据库，请检查目录权限。")
		os.Exit(1)
	}
	defer a.Close()
	addr := listener.Addr().String()
	server := &http.Server{Handler: a.Handler(addr), ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 90 * time.Second, WriteTimeout: 150 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	url := "http://" + addr
	fmt.Printf("  寻居 v%s\n  本机地址  %s\n  控制码  %s\n  仅在本机打开，请勿转发控制码。按 Ctrl+C 退出。\n", Version, url, a.auth.pin)
	if open && runtime.GOOS == "windows" {
		_ = exec.Command("explorer.exe", url).Start()
	} else if open && runtime.GOOS == "linux" && (os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "") {
		go func() { _ = exec.Command("xdg-open", url).Run() }()
	}
	select {
	case <-ctx.Done():
	case <-done:
	}
	a.publishMu.Lock()
	a.cancel()
	a.publishMu.Unlock()
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if server.Shutdown(shutdown) != nil {
		server.Close()
	}
	fmt.Println("  正在关闭订阅和本机服务…")
}
