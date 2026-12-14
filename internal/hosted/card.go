package hosted

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// CardPath is where the server card is served, without sign-in.
const CardPath = "/.well-known/mcp/server-card.json"

// Description is the one-line summary in the server card; server.json says
// the same to the MCP Registry (at most 100 characters there).
const Description = "Research, backtest and run trading strategies with your own AI: labs, validation, charts, alerts."

// card is an MCP server card (SEP-1649, "MCP Server Cards"): what a server is,
// how to connect and sign in, and its tools, readable without a token.
type card struct {
	Schema           string         `json:"$schema"`
	Version          string         `json:"version"`
	ProtocolVersion  string         `json:"protocolVersion"`
	ServerInfo       cardServerInfo `json:"serverInfo"`
	Description      string         `json:"description"`
	IconURL          string         `json:"iconUrl"`
	DocumentationURL string         `json:"documentationUrl"`
	Transport        cardTransport  `json:"transport"`
	Capabilities     map[string]any `json:"capabilities"`
	Authentication   cardAuth       `json:"authentication"`
	Instructions     string         `json:"instructions,omitempty"`
	Tools            []mcp.Tool     `json:"tools"`
}

type cardServerInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Version string `json:"version"`
}

type cardTransport struct {
	Type     string `json:"type"`
	Endpoint string `json:"endpoint"`
}

type cardAuth struct {
	Required bool     `json:"required"`
	Schemes  []string `json:"schemes"`
}

// ServerCard is the hosted server's card: its name and version, the MCP
// endpoint behind OAuth, and every tool s registers with its input schema,
// as tools/list would list them.
//
// tools/list needs a token, so MCP directories that scan a server could not
// count or show the tools; the card lets them. It holds nothing an account
// owns: the tools are the same for every account, and their source is public.
func ServerCard(s *server.MCPServer, version, instructions string) ([]byte, error) {
	registered := s.ListTools()
	tools := make([]mcp.Tool, 0, len(registered))
	for _, t := range registered {
		tools = append(tools, t.Tool)
	}
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return json.Marshal(card{
		Schema:           "https://static.modelcontextprotocol.io/schemas/mcp-server-card/v1.json",
		Version:          "1.0",
		ProtocolVersion:  mcp.LATEST_PROTOCOL_VERSION,
		ServerInfo:       cardServerInfo{Name: "kdraigo", Title: "kdraigo", Version: version},
		Description:      Description,
		IconURL:          "https://kdraigo.com/icon-512.png",
		DocumentationURL: "https://kdraigo.com/docs#mcp",
		Transport:        cardTransport{Type: "streamable-http", Endpoint: "/mcp"},
		Capabilities:     map[string]any{"tools": map[string]any{}},
		Authentication:   cardAuth{Required: true, Schemes: []string{"oauth2"}},
		Instructions:     instructions,
		Tools:            tools,
	})
}

// serveCard answers with the card: public, cached for an hour, readable from
// any origin.
func serveCard(body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		_, _ = w.Write(body)
	}
}
