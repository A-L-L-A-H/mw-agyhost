package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/A-L-L-A-H/mw-agyhost/internal/approvals"
	"github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo"
	"github.com/A-L-L-A-H/mw-agyhost/internal/chat"
	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
	"github.com/A-L-L-A-H/mw-agyhost/internal/tray"
	"github.com/A-L-L-A-H/mw-agyhost/internal/webhost"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	_ = config.Migrate()
	dataDir, _ := config.BaseDir()

	radar := discovery.NewRadar(dataDir)
	_ = radar.Load()
	radar.ScanOnce()

	chatClient := chat.NewClient()
	taskosClient := taskos.NewClient("")

	ui := webhost.New(chatClient, radar, taskosClient, approvals.NewManager(), dataDir)
	if err := ui.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "webhost:", err)
		os.Exit(1)
	}
	defer ui.Stop()

	fmt.Println("agy-host", buildinfo.String(), "UI:", ui.Addr())
	app := tray.New(ui.Addr(), radar)
	if err := app.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "tray:", err)
		os.Exit(1)
	}
	_ = cfg
}
