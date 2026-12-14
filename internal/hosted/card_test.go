package hosted

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kdraigo/kdraigo_mcp/internal/client"
	"github.com/kdraigo/kdraigo_mcp/internal/tools"
)

// The card is public and lists every hosted tool with its input schema,
// while tools/list itself still needs a token.
func TestServerCard(t *testing.T) {
	s := server.NewMCPServer("kdraigo", "v9.9.9")
	tools.RegisterHosted(s, tools.Deps{HTTP: client.NewHTTP("http://platform.invalid", "http://platform.invalid", nil)})
	body, err := ServerCard(s, "v9.9.9", tools.Instructions(true))
	require.NoError(t, err)
	t.Logf("card: %d tools, %d bytes", len(s.ListTools()), len(body))
	assert.Less(t, len(body), 1<<20, "the card should stay well under a megabyte")

	cfg := Config{Resource: testResource, Issuer: testIssuer, UsersInternalURL: "http://users.invalid", InternalToken: internalTok, Card: body}
	srv := httptest.NewServer(Handler(cfg, server.NewStreamableHTTPServer(s, server.WithStateLess(true)), NewIntrospector(cfg),
		NewKeyring(cfg), log.New(io.Discard, "", 0)))
	defer srv.Close()

	resp, err := http.Get(srv.URL + CardPath)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))
	assert.Equal(t, "*", resp.Header.Get("Access-Control-Allow-Origin"))

	var got struct {
		ServerInfo  struct{ Name, Version string }  `json:"serverInfo"`
		Description string                          `json:"description"`
		Transport   struct{ Type, Endpoint string } `json:"transport"`
		Auth        struct {
			Required bool     `json:"required"`
			Schemes  []string `json:"schemes"`
		} `json:"authentication"`
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Equal(t, "kdraigo", got.ServerInfo.Name)
	assert.Equal(t, "v9.9.9", got.ServerInfo.Version)
	assert.Equal(t, Description, got.Description)
	assert.LessOrEqual(t, len(Description), 100, "the MCP Registry allows 100 characters")
	assert.Equal(t, "streamable-http", got.Transport.Type)
	assert.Equal(t, "/mcp", got.Transport.Endpoint)
	assert.True(t, got.Auth.Required)
	assert.Equal(t, []string{"oauth2"}, got.Auth.Schemes)
	require.Len(t, got.Tools, len(s.ListTools()))
	for i, tl := range got.Tools {
		assert.NotNil(t, s.GetTool(tl.Name), tl.Name)
		assert.NotEmpty(t, tl.Description, tl.Name)
		assert.Equal(t, "object", tl.InputSchema["type"], tl.Name)
		if i > 0 {
			assert.Less(t, got.Tools[i-1].Name, tl.Name, "sorted by name")
		}
	}

	// tools/list still needs a token.
	r := rpc(t, srv.URL+"/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	assert.Equal(t, http.StatusUnauthorized, r.StatusCode)

	// Without a card, nothing is served there.
	cfg.Card = nil
	bare := httptest.NewServer(Handler(cfg, server.NewStreamableHTTPServer(s, server.WithStateLess(true)), NewIntrospector(cfg),
		NewKeyring(cfg), log.New(io.Discard, "", 0)))
	defer bare.Close()
	r2, err := http.Get(bare.URL + CardPath)
	require.NoError(t, err)
	r2.Body.Close()
	assert.Equal(t, http.StatusNotFound, r2.StatusCode)
}
