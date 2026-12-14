package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kdraigo/kdraigo_mcp/internal/client"
	"github.com/kdraigo/kdraigo_mcp/internal/tools"
)

// Without a key every tool but the docs answers with the setup steps, and
// nothing reaches the platform.
func TestNoKeyGatesEveryToolButTheDocs(t *testing.T) {
	t.Setenv(tools.ReplayEnv, "1") // every tool there is
	var hits atomic.Int64
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "the platform must not be called without a key", http.StatusTeapot)
	}))
	defer platform.Close()

	s := newLocalServer(tools.Deps{HTTP: client.NewHTTP(platform.URL, platform.URL, nil), Version: "test"},
		"no config file at /nowhere/config.yaml")
	names := make([]string, 0)
	for name := range s.ListTools() {
		names = append(names, name)
	}
	sort.Strings(names)
	require.Greater(t, len(names), 100)

	ctx := context.Background()
	for i, name := range names {
		msg := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":{}}}`, i+1, name)
		raw, err := json.Marshal(s.HandleMessage(ctx, json.RawMessage(msg)))
		require.NoError(t, err, name)
		var resp struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
			Error *struct{ Message string } `json:"error"`
		}
		require.NoError(t, json.Unmarshal(raw, &resp), name)
		require.Nil(t, resp.Error, "%s: %s", name, raw)
		text := ""
		for _, c := range resp.Result.Content {
			text += c.Text
		}
		if docsTools[name] {
			assert.False(t, resp.Result.IsError, "%s should work without a key", name)
			assert.NotContains(t, text, "not set up on this computer", name)
			continue
		}
		assert.True(t, resp.Result.IsError, name)
		assert.Contains(t, text, "kdraigo is not set up on this computer: no config file at /nowhere/config.yaml", name)
		assert.Contains(t, text, "https://kdraigo.com/account/api-keys", name)
		assert.Contains(t, text, "https://mcp.kdraigo.com/mcp", name)
	}
	assert.Zero(t, hits.Load(), "a tool reached the platform without a key")
	for name := range docsTools {
		assert.NotNil(t, s.GetTool(name), "%s is registered", name)
	}
}

// Each reason names the file and never quotes the key or the file.
func TestLoadKeyReasons(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv("KDRAIGO_CONFIG", path)
	t.Setenv("KDRAIGO_KEY_ID", "")
	t.Setenv("KDRAIGO_PRIVATE_KEY", "")
	write := func(s string) { require.NoError(t, os.WriteFile(path, []byte(s), 0o600)) }
	_, priv, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	goodKey := hex.EncodeToString(priv)
	const keyID = "00000000-0000-0000-0000-000000000000"

	_, _, why := loadKey()
	assert.Equal(t, "no config file at "+path+" and no KDRAIGO_KEY_ID / KDRAIGO_PRIVATE_KEY in the environment", why)

	// No file: the key from the environment (a container's way).
	t.Setenv("KDRAIGO_KEY_ID", keyID)
	_, _, why = loadKey()
	assert.Equal(t, "both KDRAIGO_KEY_ID and KDRAIGO_PRIVATE_KEY are required; only one is set", why)
	t.Setenv("KDRAIGO_PRIVATE_KEY", "zz"+goodKey[2:])
	_, signer, why := loadKey()
	assert.Nil(t, signer)
	assert.Equal(t, "KDRAIGO_PRIVATE_KEY is not a valid Ed25519 key (it is the 128-character hex key shown once when the API key was created)", why)
	t.Setenv("KDRAIGO_PRIVATE_KEY", goodKey)
	cfg, signer, why := loadKey()
	assert.Empty(t, why)
	require.NotNil(t, signer)
	assert.Equal(t, "the KDRAIGO_KEY_ID and KDRAIGO_PRIVATE_KEY environment variables", cfg.Source)
	assert.Equal(t, "https://api.kdraigo.com", cfg.BacktesterEndpoint)

	// A file wins over the environment, even a broken one.

	write("auth: [\n")
	_, _, why = loadKey()
	assert.Equal(t, path+" is not valid YAML", why)

	write(`auth: "SECRET-IN-THE-WRONG-PLACE"` + "\n")
	_, _, why = loadKey()
	assert.Equal(t, path+" is not valid YAML", why)
	assert.NotContains(t, why, "SECRET")

	write("auth:\n  key_id: 00000000-0000-0000-0000-000000000000\n")
	_, _, why = loadKey()
	assert.Equal(t, path+": auth.key_id and auth.private_key are required", why)

	bad := "zz" + strings.Repeat("ab", 63)
	write("auth:\n  key_id: " + keyID + "\n  private_key: " + bad + "\n")
	_, signer, why = loadKey()
	assert.Nil(t, signer)
	assert.Equal(t, "the private_key in "+path+" is not a valid Ed25519 key (it is the 128-character hex key shown once when the API key was created)", why)
	assert.NotContains(t, why, bad)

	write("auth:\n  key_id: " + keyID + "\n  private_key: " + goodKey + "\n")
	cfg, signer, why = loadKey()
	assert.Empty(t, why)
	require.NotNil(t, signer)
	assert.Equal(t, path, cfg.Source)
	assert.Equal(t, "https://kdraigo.com", cfg.Endpoint)
}
