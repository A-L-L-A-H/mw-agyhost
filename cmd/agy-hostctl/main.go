package main

import (
	"fmt"
	"os"

	"github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo"
	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "doctor" {
		if err := config.Migrate(); err != nil {
			fmt.Fprintln(os.Stderr, "doctor failed:", err)
			os.Exit(1)
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "config:", err)
			os.Exit(1)
		}
		fmt.Printf("doctor: OK version=%d safety_tier=%d kill_switch=%t\n", cfg.Version, cfg.Safety.DefaultTier, cfg.Safety.KillSwitch)
		return
	}
	fmt.Println("agy-hostctl", buildinfo.String())
	fmt.Println("usage: agy-hostctl doctor")
}
