package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo"
	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/integrations"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "doctor":
			runDoctor()
			return
		case "mcp":
			runMCP(os.Args[2:])
			return
		case "help", "-h", "--help":
			usage()
			return
		}
	}
	fmt.Println("agy-hostctl", buildinfo.String())
	usage()
}

func usage() {
	fmt.Println("usage: agy-hostctl doctor")
	fmt.Println("       agy-hostctl mcp [list|capabilities|json]")
}

func runDoctor() {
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
}

// runMCP prints the read-only MCP capability view of the local adapters.
// It never mutates state and only probes loopback endpoints.
func runMCP(args []string) {
	mode := "list"
	if len(args) > 0 {
		switch args[0] {
		case "list", "capabilities", "json":
			mode = args[0]
		default:
			fmt.Fprintf(os.Stderr, "unknown mcp mode %q\n", args[0])
			usage()
			os.Exit(2)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	hub := integrations.NewMCPHub(integrations.NewAdapterRegistry())
	_ = hub.RefreshCapabilities(ctx)

	switch mode {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"adapters":     hub.Registry().ListAdapters(),
			"capabilities": hub.ListAllCapabilities(),
			"updated":      hub.LastUpdate(),
		})
	case "capabilities":
		caps := hub.ListAllCapabilities()
		names := make([]string, 0, len(caps))
		for name := range caps {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			cap := caps[name]
			fmt.Printf("%s: version=%s models=%v\n", cap.Name, cap.Version, cap.Models)
		}
	default:
		for _, name := range hub.Registry().ListAdapters() {
			fmt.Println(name)
		}
	}
}
