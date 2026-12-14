package main

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/kdraigo/kdraigo_mcp/internal/auth"
	"github.com/kdraigo/kdraigo_mcp/internal/config"
	"github.com/kdraigo/kdraigo_mcp/internal/tools"
)

// Without a usable kdraigo key the local server still starts: an MCP client
// shows its tools, and a directory that runs it to list them (Glama, Docker's
// catalog) can. Every tool but the documentation built into this binary then
// answers with how to set a key up, before its handler runs, so nothing
// reaches the platform or an exchange. With a key nothing changes.

// docsTools answer without a key: they read embedded documentation and never
// call the platform.
var docsTools = map[string]bool{"get_guide": true, "get_sdk_docs": true, "get_indicator_docs": true}

// loadKey reads the config and its key. noKey says why there is no usable
// key, in words fit for the user's AI: it names the file, never its contents.
func loadKey() (cfg *config.Config, signer *auth.Signer, noKey string) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err.Error()
	}
	signer, err = auth.NewSigner(cfg.Auth.KeyID, cfg.Auth.PrivateKey)
	if err != nil {
		// The signer's own error can quote a character of the key.
		where := "the private_key in " + cfg.Source
		if cfg.Source == config.EnvSource {
			where = "KDRAIGO_PRIVATE_KEY"
		}
		return nil, nil, where + " is not a valid Ed25519 key (it is the 128-character hex key shown once when the API key was created)"
	}
	return cfg, signer, ""
}

// setupMessage is what every tool but the documentation answers without a key.
func setupMessage(noKey string) string {
	return "kdraigo is not set up on this computer: " + noKey + ". " +
		"Create an API key at https://kdraigo.com/account/api-keys and put its key_id and private_key in ~/.kdraigo/config.yaml " +
		"(https://github.com/kdraigo/kdraigo_mcp#configure), or set KDRAIGO_KEY_ID and KDRAIGO_PRIVATE_KEY in this server's environment; then restart this MCP server. " +
		"Or connect the AI app to the hosted server https://mcp.kdraigo.com/mcp instead: it signs in on kdraigo.com and needs no key. " +
		"Until then only get_guide, get_sdk_docs and get_indicator_docs work."
}

// requireKey answers every call but the documentation's with the setup message.
func requireKey(noKey string) server.ToolHandlerMiddleware {
	msg := setupMessage(noKey)
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if docsTools[req.Params.Name] {
				return next(ctx, req)
			}
			return mcp.NewToolResultError(msg), nil
		}
	}
}

// newLocalServer is the stdio server with every tool; without a key (noKey
// set) behind requireKey, and its instructions say so first.
func newLocalServer(deps tools.Deps, noKey string) *server.MCPServer {
	instructions := tools.Instructions(false)
	opts := []server.ServerOption{serverIcons()}
	if noKey != "" {
		instructions = "This computer has no usable kdraigo key (" + noKey + "): every tool but get_guide, get_sdk_docs and get_indicator_docs " +
			"answers with how to set one up. Tell the user that once, with the steps it gives.\n\n" + instructions
		opts = append(opts, server.WithToolHandlerMiddleware(requireKey(noKey)))
	}
	s := server.NewMCPServer("kdraigo", resolveVersion(), append(opts, server.WithInstructions(instructions))...)
	tools.Register(s, deps)
	return s
}
