package main

import (
	"context"
	"fmt"
	"os"
	"runtime/debug"
	"time"

	"github.com/mark3labs/mcp-go/server"

	"github.com/kdraigo/kdraigo_mcp/internal/client"
	"github.com/kdraigo/kdraigo_mcp/internal/config"
	"github.com/kdraigo/kdraigo_mcp/internal/tools"
)

// version may be stamped at build time via -ldflags "-X main.version=<tag>" (see
// Makefile). Left unset it resolves from the module version Go embeds in the
// binary, so `go install github.com/kdraigo/kdraigo_mcp/...@latest` reports the
// real release tag automatically — no hardcoded constant to drift (D7).
var version = ""

// resolveVersion prefers an explicit ldflags stamp, else the module version Go
// records at install time (e.g. "v1.0.4"), else a dev fallback.
func resolveVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "install-skill":
			if err := installSkill(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "install-skill:", err)
				os.Exit(1)
			}
			return
		case "serve":
			if err := serve(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "serve:", err)
				os.Exit(1)
			}
			return
		case "vault":
			if err := runVault(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "vault:", err)
				os.Exit(1)
			}
			return
		case "version", "-v", "--version":
			fmt.Println("kdraigo-mcp", resolveVersion())
			return
		case "help", "-h", "--help":
			printHelp()
			return
		}
	}

	// Without a usable key the server still starts, with only the docs
	// answering (nokey.go); the executor below never starts then.
	cfg, signer, noKey := loadKey()
	var httpClient *client.HTTP
	if noKey != "" {
		fmt.Fprintln(os.Stderr, "kdraigo-mcp: no usable key ("+noKey+"); only the documentation tools work")
		httpClient = client.NewHTTP(config.DefaultEndpoint, config.DefaultBacktesterEndpoint, nil)
	} else {
		httpClient = client.NewHTTP(cfg.Endpoint, cfg.BacktesterEndpoint, signer)
	}
	deps := tools.Deps{HTTP: httpClient, Version: resolveVersion()}
	// Orders from the user's AI: the executor runs while this process does,
	// when ~/.kdraigo/orders.yaml is complete. Its log goes to stderr: stdout
	// is the MCP protocol's.
	ordersCtx, stopOrders := context.WithCancel(context.Background())
	if noKey == "" {
		deps.Orders = tools.StartAIOrders(ordersCtx, httpClient,
			tools.Telemetry{URL: cfg.BacktesterEndpoint, KeyID: cfg.Auth.KeyID, PrivateKey: cfg.Auth.PrivateKey},
			func(format string, a ...any) { fmt.Fprintf(os.Stderr, format+"\n", a...) })
	}

	s := newLocalServer(deps, noKey)

	err := server.ServeStdio(s)
	// The executor hands over to another kdraigo-mcp on this computer, or
	// the AI orders' live-console session says it stopped: that report is
	// sent in the background, so give it a moment before the process ends.
	stopOrders()
	if deps.Orders.Wait(2 * time.Second) {
		time.Sleep(1500 * time.Millisecond)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "stdio:", err)
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Println(`kdraigo-mcp — MCP server for the kdraigo trading platform.

Usage:
  kdraigo-mcp                  Start the stdio MCP server (default; called by Claude Code).
  kdraigo-mcp install-skill [--project <dir>]
                               Install the skills into ~/.claude/skills/ (or <dir>/.claude/skills/).
  kdraigo-mcp serve --http     Run as the hosted remote MCP server (mcp.kdraigo.com): AI apps sign
                               the user in with OAuth. Configured by KDRAIGO_MCP_* (see serve.go).
  kdraigo-mcp vault pull|push|status
                               A research lab as a folder of markdown files Obsidian opens
                               (kdraigo-mcp vault help).
  kdraigo-mcp version          Print version.
  kdraigo-mcp help             Show this help.

Configuration:
  Reads ~/.kdraigo/config.yaml (override with KDRAIGO_CONFIG env var). Without
  it (or with a key that isn't valid) the server still starts, but only
  get_guide, get_sdk_docs and get_indicator_docs work; every other tool says
  how to set a key up. With a key:
    auth:
      key_id: <uuid>
      private_key: <ed25519-hex>
    endpoint: https://kdraigo.com              # optional; gateway for data/analytics
    backtester_endpoint: https://api.kdraigo.com  # optional; backtester_engine host

Environment:
  KDRAIGO_MCP_ENABLE_REPLAY=1  Also serve create_backtest_session and run_backtest_stream,
                               which replay candles without running strategy code.`)
}
