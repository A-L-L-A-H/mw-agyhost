//go:build !windows

package tray

import (
	"context"
	"fmt"

	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
)

type App struct {
	webAddr string
	radar   *discovery.Radar
}

func New(webAddr string, radar *discovery.Radar) *App {
	return &App{webAddr: webAddr, radar: radar}
}

func (a *App) Run(ctx context.Context) error {
	if a.radar != nil {
		a.radar.ScanOnce()
	}
	fmt.Println("AGY Host UI:", a.webAddr+"/chat")
	<-ctx.Done()
	return nil
}
