package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdraigo/kdraigo_mcp/internal/hosted"
)

// server.json (the MCP Registry entry) and the server card describe the
// server in the same words.
func TestServerJSONDescriptionMatchesCard(t *testing.T) {
	raw, err := os.ReadFile("../../server.json")
	require.NoError(t, err)
	var sj struct {
		Description string `json:"description"`
	}
	require.NoError(t, json.Unmarshal(raw, &sj))
	require.Equal(t, hosted.Description, sj.Description)
}
