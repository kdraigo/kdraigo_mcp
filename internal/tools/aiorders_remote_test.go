package tools

import (
	"crypto/ed25519"
	"encoding/hex"
	"github.com/kdraigo/dev_sdk/orderplan"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kdraigo/kdraigo_mcp/internal/auth"
	"github.com/kdraigo/kdraigo_mcp/internal/client"
	"github.com/kdraigo/kdraigo_mcp/internal/orders"
)

const (
	orderPlans    = "/research/api/v1/dev/orders/plans"
	orderManagers = "/research/api/v1/dev/orders/managers"
)

// remoteBackend is the local server with executor: remote, kdraigo faked by
// routes. With no managers route, no manager reports (order_propose reads
// them for the same-direction warning).
func remoteBackend(t *testing.T, routes map[string]http.HandlerFunc) *server.MCPServer {
	t.Helper()
	if _, ok := routes[orderManagers]; !ok {
		routes[orderManagers] = jsonReply(map[string]any{"managers": []any{}})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, ok := routes[r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	_, priv, _ := ed25519.GenerateKey(nil)
	signer, err := auth.NewSigner("key-1", hex.EncodeToString(priv))
	require.NoError(t, err)
	h := client.NewHTTP(srv.URL, srv.URL, signer)
	s := server.NewMCPServer("test", "0")
	Register(s, Deps{HTTP: h, Orders: &AIOrders{Path: "/home/u/.kdraigo/orders.yaml", Remote: true, Manager: "om-bots-1", Server: orders.HTTPServer{HTTP: h}}})
	return s
}

// With executor: remote, order_propose asks the order manager through
// kdraigo and shows the order it built.
func TestOrders_RemoteProposes(t *testing.T) {
	var got map[string]any
	tk := paperTicket()
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: recordBody(&got, http.StatusOK, map[string]any{"id": "rq-1", "executor": "om-bots-1", "status": "proposed",
			"result":   map[string]any{"proposal": "p-1"},
			"proposal": map[string]any{"id": "p-1", "kind": "open", "status": "pending", "ticket": tk, "executor": "om-bots-1", "expires_at": "2026-11-28T15:05:00Z"}}),
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market", "venue": "binance_futures", "pair": "bchusdt", "risk": 1})
	require.False(t, isErr, out)
	assert.Equal(t, map[string]any{"venue": "binance_futures", "pair": "BCHUSDT", "drawing_id": "ai_1", "entry_type": "market", "risk": 1.0, "manager": "om-bots-1"}, got)
	assert.Contains(t, out, "LONG BTCUSDT on binance_futures")
	assert.Contains(t, out, "built by your order manager, waits for the user's yes")
	assert.Contains(t, out, "15:05 UTC")
	assert.Contains(t, out, "also while this computer is closed")
}

// F5: a proposal in the direction of what the manager already holds says so,
// with the total lost if every stop fills, and is not refused.
func TestOrders_RemoteProposeWarnsSameDirection(t *testing.T) {
	var got map[string]any
	tk := paperTicket() // BTCUSDT long, 99.66 USDT at its stop
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: recordBody(&got, http.StatusOK, map[string]any{"id": "rq-1", "executor": "om-bots-1", "status": "proposed",
			"result":   map[string]any{"proposal": "p-1"},
			"proposal": map[string]any{"id": "p-1", "kind": "open", "status": "pending", "ticket": tk, "executor": "om-bots-1", "expires_at": "2026-11-28T15:05:00Z"}}),
		orderManagers: jsonReply(map[string]any{"managers": []any{
			map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true},
		}}),
		orderManagers + "/om-bots-1": jsonReply(map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true,
			"state": map[string]any{"positions": []any{
				map[string]any{"symbol": "ETHUSDT", "side": "long", "qty": 0.5, "entry": 3000, "mark": 3010, "stop": 2980},
				map[string]any{"symbol": "XRPUSDT", "side": "short", "qty": 100, "entry": 0.9, "mark": 0.9, "stop": 0.95},
			}, "limits": map[string]any{"max_daily_loss": 15}}}),
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market"})
	require.False(t, isErr, out)
	assert.Contains(t, out, "Same direction (long) on this account already: ETHUSDT long 0.5 (open), 10.00 USDT to its stop.")
	assert.Contains(t, out, "With this order, 109.66 USDT is lost if every stop fills (before fees); the daily loss limit is 15.00 USDT, which that would reach.")
	assert.NotContains(t, out, "XRPUSDT", "the other direction is not counted")
	assert.Contains(t, out, "Proposal p-1, built by your order manager, waits for the user's yes")
}

// F3: replaces goes to the order manager; the ticket it built says what it
// replaces, and the same-direction warning leaves that entry out. Not on a
// paper wallet, locally or hosted.
func TestOrders_RemoteReplaces(t *testing.T) {
	var got map[string]any
	tk := paperTicket()
	tk.Replaces = &orderplan.Replaced{ID: "771", Side: orderplan.Long, Qty: 0.15, Price: 63900}
	managers := jsonReply(map[string]any{"managers": []any{
		map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true},
	}})
	state := jsonReply(map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true,
		"state": map[string]any{"resting": []any{
			map[string]any{"id": "rq-9", "symbol": "BTCUSDT", "side": "long", "entry_id": "771", "qty": 0.15, "entry": 63900, "stop": 63000},
		}, "limits": map[string]any{"max_daily_loss": 15}}})
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: recordBody(&got, http.StatusOK, map[string]any{"id": "rq-1", "executor": "om-bots-1", "status": "proposed",
			"result":   map[string]any{"proposal": "p-1"},
			"proposal": map[string]any{"id": "p-1", "kind": "open", "status": "pending", "ticket": tk, "executor": "om-bots-1", "expires_at": "2026-11-28T15:05:00Z"}}),
		orderManagers:                managers,
		orderManagers + "/om-bots-1": state,
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "limit", "replaces": " 771 "})
	require.False(t, isErr, out)
	assert.Equal(t, "771", got["replaces"], "trimmed")
	assert.Contains(t, out, "It REPLACES the waiting long 0.15 entry at 63900 (771): the same yes cancels that one and places this one; if it filled meanwhile, nothing new is placed.")
	assert.NotContains(t, out, "Same direction", "the entry it replaces is not counted")

	out, isErr = call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "limit", "replaces": "771", "paper_wallet": "main"})
	assert.True(t, isErr)
	assert.Contains(t, out, "trail and replaces are placed and followed by the user's order manager")

	h := hostedManager(t, map[string]http.HandlerFunc{})
	out, isErr = call(t, h, "order_propose", map[string]any{"account": "paper", "drawing_id": "ai_1", "entry_type": "limit", "replaces": "771"})
	assert.True(t, isErr)
	assert.Contains(t, out, "trail and replaces are the order manager's")
}

// Take profit in parts: the partials go to the order manager, and the
// ticket it built shows each part.
func TestOrders_RemotePartials(t *testing.T) {
	var got map[string]any
	tk := paperTicket()
	tk.Targets = []orderplan.TargetLeg{{Price: 66000, Fraction: 0.5, Qty: 0.005}, {Price: 66500, Fraction: 0.25, Qty: 0.002}, {Price: tk.Target, Fraction: 0.25, Qty: 0.003}}
	tk.StopToEntry = true
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: recordBody(&got, http.StatusOK, map[string]any{"id": "rq-1", "executor": "om-bots-1", "status": "proposed",
			"result":   map[string]any{"proposal": "p-1"},
			"proposal": map[string]any{"id": "p-1", "kind": "open", "status": "pending", "ticket": tk, "executor": "om-bots-1", "expires_at": "2026-11-28T15:05:00Z"}}),
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market",
		"partials": []any{map[string]any{"price": 66000, "fraction": 0.5}, map[string]any{"price": 66500, "fraction": 0.25}}, "stop_to_entry": true})
	require.False(t, isErr, out)
	assert.Equal(t, []any{map[string]any{"price": 66000.0, "fraction": 0.5}, map[string]any{"price": 66500.0, "fraction": 0.25}}, got["partials"])
	assert.Equal(t, true, got["stop_to_entry"])
	assert.Contains(t, out, "targets 0.005 at 66000, 0.002 at 66500")
	assert.Contains(t, out, "moves the stop to the entry once the first part is taken")

	out, isErr = call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market", "partials": []any{map[string]any{"price": 66000, "fraction": 1}}})
	assert.True(t, isErr)
	assert.Contains(t, out, "partials[0]")
	out, isErr = call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market", "paper_wallet": "active", "partials": []any{map[string]any{"price": 66000, "fraction": 0.5}}})
	assert.True(t, isErr)
	assert.Contains(t, out, "not on a paper wallet")
}

// Conditions go to the order manager as the AI wrote them, a time read as UTC.
func TestOrders_RemoteConditions(t *testing.T) {
	var got map[string]any
	tk := paperTicket()
	tk.Conditions = []orderplan.Condition{{Kind: orderplan.CloseBelow, Timeframe: "4h", Price: 64200, Applies: orderplan.OnPosition}}
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: recordBody(&got, http.StatusOK, map[string]any{"id": "rq-1", "executor": "om-bots-1", "status": "proposed",
			"result":   map[string]any{"proposal": "p-1"},
			"proposal": map[string]any{"id": "p-1", "kind": "open", "status": "pending", "ticket": tk, "executor": "om-bots-1", "expires_at": "2026-11-28T15:05:00Z"}}),
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "limit", "conditions": []any{
		map[string]any{"kind": "close_above", "timeframe": "4h", "price": 62615, "applies": "entry"},
		map[string]any{"kind": "time", "at": "2026-12-01 10:00", "applies": "entry"},
	}})
	require.False(t, isErr, out)
	assert.Equal(t, []any{
		map[string]any{"kind": "close_above", "timeframe": "4h", "price": 62615.0, "applies": "entry"},
		map[string]any{"kind": "time", "at": "2026-12-01T10:00:00Z", "applies": "entry"},
	}, got["conditions"])
	assert.Contains(t, out, "The order manager will close the position at market if a 4h bar closes below 64200.")

	for args, want := range map[string]map[string]any{
		`applies:`:           {"kind": "close_below", "timeframe": "1h", "price": 1, "applies": "both"},
		`needs "at"`:         {"kind": "time", "applies": "entry"},
		`needs "timeframe"`:  {"kind": "close_below", "price": 1, "applies": "entry"},
		`.kind: close_above`: {"kind": "touch", "applies": "entry"},
		`YYYY-MM-DD HH:MM`:   {"kind": "time", "at": "tomorrow", "applies": "entry"},
	} {
		out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "limit", "conditions": []any{want}})
		assert.True(t, isErr, args)
		assert.Contains(t, out, args)
	}
}

// Stop rules go to the order manager as the AI wrote them, and the ticket
// says them in words.
func TestOrders_RemoteStopRules(t *testing.T) {
	var got map[string]any
	tk := paperTicket()
	tk.StopRules = []orderplan.StopRule{{On: orderplan.OnPriceReach, R: 1, To: orderplan.ToEntryFees}}
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: recordBody(&got, http.StatusOK, map[string]any{"id": "rq-1", "executor": "om-bots-1", "status": "proposed",
			"result":   map[string]any{"proposal": "p-1"},
			"proposal": map[string]any{"id": "p-1", "kind": "open", "status": "pending", "ticket": tk, "executor": "om-bots-1", "expires_at": "2026-11-28T15:05:00Z"}}),
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market", "stop_rules": []any{
		map[string]any{"on": "target", "target": 1, "to": "entry"},
		map[string]any{"on": "price", "r": 1, "to": "entry_fees"},
		map[string]any{"on": "close", "timeframe": "1h", "kind": "close_above", "price": 66800, "to": "price", "to_price": 65500},
	}})
	require.False(t, isErr, out)
	assert.Equal(t, []any{
		map[string]any{"on": "target", "target": 1.0, "to": "entry"},
		map[string]any{"on": "price", "r": 1.0, "to": "entry_fees"},
		map[string]any{"on": "close", "timeframe": "1h", "kind": "close_above", "price": 66800.0, "to": "price", "to_price": 65500.0},
	}, got["stop_rules"])
	assert.Contains(t, out, "Stop rule: when the price reaches +1R: stop to the entry + fees.")

	for args, want := range map[string]map[string]any{
		`needs "target"`:    {"on": "target", "to": "entry"},
		`"price" or "r"`:    {"on": "price", "price": 66000, "r": 1, "to": "entry"},
		`needs "timeframe"`: {"on": "close", "price": 66000, "to": "entry"},
		`.on: "target"`:     {"on": "time", "to": "entry"},
		`needs "to_target"`: {"on": "price", "r": 1, "to": "target"},
		`.to: "entry"`:      {"on": "price", "r": 1, "to": "liquidation"},
	} {
		out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market", "stop_rules": []any{want}})
		assert.True(t, isErr, args)
		assert.Contains(t, out, args)
	}
	out, isErr = call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market", "paper_wallet": "active", "stop_rules": []any{map[string]any{"on": "price", "r": 1, "to": "entry"}}})
	assert.True(t, isErr)
	assert.Contains(t, out, "not on a paper wallet")
}

// A trail goes to the order manager as the AI wrote it, and the ticket says
// it in words.
func TestOrders_RemoteTrail(t *testing.T) {
	var got map[string]any
	tk := paperTicket()
	tk.Trail = &orderplan.Trail{Start: orderplan.TrailAtPrice, StartR: 1, Timeframe: "1h", By: orderplan.ByPercent, Percent: 1.5}
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: recordBody(&got, http.StatusOK, map[string]any{"id": "rq-1", "executor": "om-bots-1", "status": "proposed",
			"result":   map[string]any{"proposal": "p-1"},
			"proposal": map[string]any{"id": "p-1", "kind": "open", "status": "pending", "ticket": tk, "executor": "om-bots-1", "expires_at": "2026-11-28T15:05:00Z"}}),
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market",
		"trail": map[string]any{"start": "price", "start_r": 1, "timeframe": "1h", "by": "percent", "percent": 1.5}})
	require.False(t, isErr, out)
	assert.Equal(t, map[string]any{"start": "price", "start_r": 1.0, "timeframe": "1h", "by": "percent", "percent": 1.5}, got["trail"])
	assert.Contains(t, out, "Trail from +1R on 1h bars: 1.5% under the high.")

	for args, want := range map[string]map[string]any{
		`needs "start_target"`:       {"start": "target", "timeframe": "15m", "by": "bars", "bars": 2},
		`"start_price" or "start_r"`: {"start": "price", "timeframe": "15m", "by": "bars", "bars": 2},
		`trail.start: "now"`:         {"start": "bar", "timeframe": "15m", "by": "bars", "bars": 2},
		`"timeframe"`:                {"start": "now", "by": "bars", "bars": 2},
		`needs "atr_mult"`:           {"start": "now", "timeframe": "15m", "by": "atr"},
		`trail.by: "distance"`:       {"start": "now", "timeframe": "15m", "by": "sar"},
		`"by":"distance" needs`:      {"start": "now", "timeframe": "15m", "by": "distance"},
	} {
		out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market", "trail": want})
		assert.True(t, isErr, args)
		assert.Contains(t, out, args)
	}
	out, isErr = call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market", "paper_wallet": "active",
		"trail": map[string]any{"start": "now", "timeframe": "5m", "by": "bars", "bars": 2}})
	assert.True(t, isErr)
	assert.Contains(t, out, "not on a paper wallet")
}

func TestOrders_RemoteRefused(t *testing.T) {
	tk := paperTicket()
	tk.OK = false
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: jsonReply(map[string]any{"id": "rq-1", "status": "refused",
			"result": map[string]any{"error": "the order did not pass its checks, so nothing was proposed:\nreward to risk (1.20R, at least 1.50R)", "ticket": tk}}),
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market"})
	assert.True(t, isErr)
	assert.Contains(t, out, "Your order manager refused it")
	assert.Contains(t, out, "reward to risk")
	assert.Contains(t, out, "LONG BTCUSDT", "with the ticket it built")
}

func TestOrders_RemoteOffline(t *testing.T) {
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"the kdraigo tool on your computer is not connected: no order manager of yours is connected"}`))
		},
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "market"})
	assert.True(t, isErr)
	assert.Contains(t, out, "no order manager of yours is connected")
}

func TestOrders_RemoteSetupAndActions(t *testing.T) {
	var got map[string]any
	s := remoteBackend(t, map[string]http.HandlerFunc{
		"/research/api/v1/dev/orders/actions": recordBody(&got, http.StatusOK, map[string]any{"id": "rq-2", "status": "refused",
			"result": map[string]any{"error": "no position is open on binance_futures BCHUSDT: nothing to close"}}),
		"/research/api/v1/dev/chart/view": jsonReply(map[string]any{"view": map[string]any{"venue": "binance_futures", "pair": "BCHUSDT"}}),
		"/research/api/v1/dev/orders/managers": jsonReply(map[string]any{"managers": []any{
			map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true},
		}}),
		"/research/api/v1/dev/orders/managers/om-bots-1": jsonReply(map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true,
			"state_at": "2026-11-28T14:21:30Z",
			"state": map[string]any{"available": 293.76, "equity": 296.78, "positions": []any{
				map[string]any{"symbol": "XRPUSDT", "side": "long", "qty": 6.4, "entry": 0.9368, "mark": 0.9371, "unrealized": 0.002, "liquidation": 0.47, "stop": 0.923, "target": 0.965},
				map[string]any{"symbol": "ADAUSDT", "side": "long", "qty": 20, "entry": 0.41, "mark": 0.42, "unrealized": 0.2, "liquidation": 0.21, "stop": 0.41, "target": 0.43,
					"targets": []any{map[string]any{"price": 0.43, "qty": 5}, map[string]any{"price": 0.44, "qty": 5}}, "followed": true, "targets_done": 1, "targets_total": 3, "stop_to_entry": true, "stop_moved": true},
				map[string]any{"symbol": "DOGEUSDT", "side": "long", "qty": 30, "entry": 0.2, "mark": 0.21, "unrealized": 0.3, "liquidation": 0.1, "stop": 0.2, "target": 0.215,
					"targets": []any{map[string]any{"price": 0.215, "qty": 15}, map[string]any{"price": 0.22, "qty": 15}}, "followed": true, "targets_done": 1, "targets_total": 3, "stop_to_entry": true, "stop_moved": true,
					"stop_rules":       []any{map[string]any{"on": "target", "target": 1, "to": "entry"}, map[string]any{"on": "target", "target": 2, "to": "target", "to_target": 1}},
					"stop_rules_state": []any{"done", ""},
					"trail":            map[string]any{"start": "target", "start_target": 1, "timeframe": "15m", "by": "atr", "atr_period": 14, "atr_mult": 2},
					"trail_started":    "2026-11-28T14:00:00Z", "trail_best": 0.212, "trail_level": 0.205},
			}, "open_orders": []any{
				map[string]any{"id": "algo:1", "symbol": "XRPUSDT", "side": "SELL", "type": "STOP_LOSS", "qty": 6.4, "stop_price": 0.923, "reduce_only": true},
			}, "resting": []any{
				map[string]any{"id": "rq-9", "symbol": "BCHUSDT", "side": "short", "entry_id": "771", "qty": 0.02, "entry": 312.5, "stop": 318, "target": 300, "expires": "2026-11-29T14:00:00Z",
					"trail": map[string]any{"start": "now", "timeframe": "5m", "by": "bars", "bars": 2}},
			}}}),
	})
	out, isErr := call(t, s, "order_setup", nil)
	require.False(t, isErr, out)
	assert.Contains(t, out, "go to your order manager (om-bots-1)")
	assert.Contains(t, out, "This computer holds no exchange key")
	assert.Contains(t, out, "order_close, order_cancel, order_move_stop, order_move_target and order_set_rules")
	assert.Contains(t, out, "order_positions reads what it last reported")
	assert.Contains(t, out, "places the target when it fills")

	out, isErr = call(t, s, "order_close", map[string]any{"pair": "bchusdt"})
	assert.True(t, isErr)
	assert.Contains(t, out, "nothing to close")
	assert.Equal(t, "close", got["kind"])
	assert.Equal(t, "BCHUSDT", got["pair"])
	assert.Equal(t, "binance_futures", got["venue"], "the shared chart's venue")
	assert.Equal(t, "om-bots-1", got["manager"])

	out, isErr = call(t, s, "order_positions", nil)
	require.False(t, isErr, out)
	assert.Contains(t, out, `Your order manager "bots-1" on binance_futures mainnet, as it reported at 14:21:30 UTC.`)
	assert.Contains(t, out, "LONG 6.4 XRPUSDT from 0.9368")
	assert.Contains(t, out, "stop 0.923, target 0.965")
	assert.Contains(t, out, "targets 5 at 0.43, 5 at 0.44; liquidation 0.21. The order manager follows it: 1 of 3 targets taken, the stop moved to the entry.")
	assert.Contains(t, out, "The order manager follows it: 1 of 3 targets taken. Stop rules: after target 1: stop to the entry (done); after target 2: stop to target 1 (waiting).", "stop rules say it once")
	assert.Contains(t, out, " Trail after target 1 on 15m bars: 2 × ATR(14) under the high (started 11-28 14:00 UTC; the best price 0.212; its stop 0.205).")
	assert.Contains(t, out, "Once filled: trail from the fill on 5m bars: over the high of the last 2 bars.")
	assert.Contains(t, out, "resting exit XRPUSDT SELL stop_loss 6.4, trigger 0.923 (id algo:1)")
	assert.Contains(t, out, "limit entry SHORT 0.02 BCHUSDT at 312.5 (id 771), its stop 318 on the exchange already; the manager places the target 300 when it fills; cancelled at 2026-11-29 14:00 UTC if unfilled.")
}

func TestConfig_Remote(t *testing.T) {
	c := &orders.Config{Executor: "remote"}
	assert.Empty(t, c.Problems(), "no key and no limits here: they are the order manager's")
	assert.True(t, c.Remote())
	c.Executor = "cloud"
	assert.Contains(t, c.Problems()[0], `executor "cloud"`)
}

// hostedManager is the hosted server, kdraigo faked by routes.
func hostedManager(t *testing.T, routes map[string]http.HandlerFunc) *server.MCPServer {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, ok := routes[r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	_, priv, _ := ed25519.GenerateKey(nil)
	signer, err := auth.NewSigner("key-1", hex.EncodeToString(priv))
	require.NoError(t, err)
	s := server.NewMCPServer("test", "0")
	RegisterHosted(s, Deps{HTTP: client.NewHTTP(srv.URL, srv.URL, signer)})
	return s
}

// From a browser AI, account "manager" asks the user's order manager through
// kdraigo, as the local remote mode does, and the answer says where it acts.
func TestOrders_HostedManager(t *testing.T) {
	var plan, act map[string]any
	tk := paperTicket()
	managers := map[string]any{"managers": []any{
		map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true, "checks_origin": true, "accepts_from": []any{"local", "hosted"}},
	}}
	s := hostedManager(t, map[string]http.HandlerFunc{
		orderPlans: recordBody(&plan, http.StatusOK, map[string]any{"id": "rq-1", "executor": "om-bots-1", "status": "proposed", "origin": "hosted",
			"result":   map[string]any{"proposal": "p-1"},
			"proposal": map[string]any{"id": "p-1", "kind": "open", "status": "pending", "ticket": tk, "executor": "om-bots-1", "origin": "hosted", "expires_at": "2026-11-30T15:05:00Z"}}),
		"/research/api/v1/dev/orders/actions": recordBody(&act, http.StatusOK, map[string]any{"id": "rq-2", "status": "refused",
			"result": map[string]any{"error": "this order manager takes no proposals from a browser AI (claude.ai, ChatGPT): it takes them from local (accept_proposals_from in its orders.yaml, on its own server; only its owner can change it)"}}),
		"/research/api/v1/dev/orders/managers": jsonReply(managers),
		"/research/api/v1/dev/orders/managers/om-bots-1": jsonReply(map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true,
			"checks_origin": true, "accepts_from": []any{"local", "hosted"}, "state_at": "2026-11-30T14:21:30Z",
			"state": map[string]any{"available": 293.76, "equity": 296.78, "positions": []any{},
				"limits": map[string]any{"risk_per_trade": 5, "max_position_value": 400, "leverage": 5, "max_leverage": 5, "max_open_positions": 3, "max_daily_loss": 3,
					"max_entry_gap": 0.005, "max_limit_gap": 0.02, "min_stop_gap": 0.003, "price_drift": 0.003, "risk_slack": 0.15, "limit_rest_hours": 24, "arm_max_days": 7,
					"auto_allowed": false, "tradfi": "open"}}}),
	})

	out, isErr := call(t, s, "order_propose", map[string]any{"account": "manager", "drawing_id": "ai_1", "entry_type": "market", "pair": "xrpusdt",
		"partials": []any{map[string]any{"price": 0.95, "fraction": 0.5}}})
	require.False(t, isErr, out)
	assert.Equal(t, "ai_1", plan["drawing_id"])
	assert.Equal(t, "XRPUSDT", plan["pair"])
	assert.NotContains(t, plan, "manager", "the one connected")
	assert.NotNil(t, plan["partials"], "the manager's own options go through")
	assert.Contains(t, out, "built by your order manager, waits for the user's yes")
	assert.Contains(t, out, "on its own server, also once this chat is closed")
	assert.NotContains(t, out, "this computer")

	out, isErr = call(t, s, "order_close", map[string]any{"account": "manager", "manager": "om-bots-1", "pair": "xrpusdt"})
	assert.True(t, isErr)
	assert.Contains(t, out, "takes no proposals from a browser AI")
	assert.Equal(t, "binance_futures", act["venue"], "the manager's own exchange, not a chart's")
	assert.Equal(t, "om-bots-1", act["manager"])

	out, isErr = call(t, s, "order_positions", map[string]any{"account": "manager"})
	require.False(t, isErr, out)
	assert.Contains(t, out, `Your order manager "bots-1" on binance_futures mainnet`)
	assert.Contains(t, out, "Takes proposals from: local, hosted. Orders from a browser AI (claude.ai, ChatGPT): yes.")
	assert.Contains(t, out, "Wallet: equity 296.78 USDT, 293.76 free.\nIts limits (its orders file, on its server; read them before order_propose")
	assert.Contains(t, out, "- limit entry: within 2% of the price now (an armed one: of its arm level); once placed it rests 24 hours at most")
	assert.Contains(t, out, "- TradFi perpetuals (gold, oil, stocks, ETFs): open to this account\n")
}

// order_set_rules: the whole set goes to the order manager as a rules
// action; its answer says what the order has now and what it gets.
func TestOrders_RemoteSetRules(t *testing.T) {
	var got map[string]any
	rule := orderplan.StopRule{On: orderplan.OnTargetFill, Target: 1, To: orderplan.ToEntry}
	plan := orderplan.RulesPlan{ID: "plan-r7", Side: orderplan.Short, Open: true, Qty: 1.1, Entry: 92.8, InitStop: 97.2, Stop: 97.2,
		Targets: []orderplan.TargetLeg{{Price: 85, Fraction: 0.55}, {Price: 82.95, Fraction: 0.45}}}
	built := orderplan.BuildRules("binance_futures", "AAVEUSDT", plan, orderplan.RulesChange{StopRules: []orderplan.StopRule{rule}},
		orderplan.Market{TickSize: 0.01, StepSize: 0.1, MinQty: 0.1, MinNotional: 5, MaxLeverage: 20, Mark: 89.5}, orderplan.Limits{MinStopGap: 0.003})
	require.True(t, built.OK, "%v", built.Checks)
	s := remoteBackend(t, map[string]http.HandlerFunc{
		"/research/api/v1/dev/orders/actions": recordBody(&got, http.StatusOK, map[string]any{"id": "rq-3", "executor": "om-bots-1", "status": "proposed",
			"result":   map[string]any{"proposal": "p-3", "action": built},
			"proposal": map[string]any{"id": "p-3", "kind": "rules", "status": "pending", "ticket": built, "executor": "om-bots-1", "expires_at": "2026-12-13T15:05:00Z"}}),
		"/research/api/v1/dev/chart/view": jsonReply(map[string]any{"view": map[string]any{"venue": "binance_futures", "pair": "AAVEUSDT"}}),
	})
	out, isErr := call(t, s, "order_set_rules", map[string]any{"pair": "aaveusdt",
		"stop_rules": []any{map[string]any{"on": "target", "target": 1, "to": "entry"}}})
	require.False(t, isErr, out)
	assert.Equal(t, "rules", got["kind"])
	assert.Equal(t, "AAVEUSDT", got["pair"])
	assert.Equal(t, []any{map[string]any{"on": "target", "target": 1.0, "to": "entry"}}, got["stop_rules"])
	assert.Nil(t, got["trail"])
	assert.Contains(t, out, "CHANGE THE RULES of the SHORT AAVEUSDT position on binance_futures")
	assert.Contains(t, out, "now: none")
	assert.Contains(t, out, "after: "+rule.Text())
	assert.Contains(t, out, "built by your order manager, waits for the user's yes")

	// A malformed set is refused here; nothing goes out.
	got = nil
	out, isErr = call(t, s, "order_set_rules", map[string]any{"pair": "AAVEUSDT", "stop_rules": []any{"after target 1"}})
	assert.True(t, isErr, out)
	assert.Contains(t, out, "Nothing was proposed")
	assert.Nil(t, got)
}

// Arm on close: the arm goes to the order manager as the AI wrote it, and
// order_positions lists the armed order, nothing on the exchange, with the id
// order_cancel takes.
func TestOrders_RemoteArmed(t *testing.T) {
	var got, cancel map[string]any
	tk := paperTicket()
	tk.Conditions = []orderplan.Condition{{Kind: orderplan.CloseBelow, Timeframe: "1d", Price: 660, Applies: orderplan.OnArm}}
	s := remoteBackend(t, map[string]http.HandlerFunc{
		orderPlans: recordBody(&got, http.StatusOK, map[string]any{"id": "rq-1", "executor": "om-bots-1", "status": "proposed",
			"result":   map[string]any{"proposal": "p-1"},
			"proposal": map[string]any{"id": "p-1", "kind": "open", "status": "pending", "ticket": tk, "executor": "om-bots-1", "expires_at": "2026-12-14T15:05:00Z"}}),
		"/research/api/v1/dev/orders/actions": recordBody(&cancel, http.StatusOK, map[string]any{"id": "rq-2", "status": "proposed",
			"result": map[string]any{"proposal": "p-2"}}),
		"/research/api/v1/dev/chart/view": jsonReply(map[string]any{"view": map[string]any{"venue": "binance_futures", "pair": "ZECUSDT"}}),
		"/research/api/v1/dev/orders/managers": jsonReply(map[string]any{"managers": []any{
			map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true},
		}}),
		"/research/api/v1/dev/orders/managers/om-bots-1": jsonReply(map[string]any{"id": "om-bots-1", "name": "bots-1", "venue": "binance_futures", "network": "mainnet", "online": true,
			"state_at": "2026-12-14T16:00:00Z",
			"state": map[string]any{"available": 257.88, "equity": 305.6, "positions": []any{}, "open_orders": []any{}, "armed": []any{
				map[string]any{"id": "armed:p-1", "plan": "p-1", "symbol": "ZECUSDT", "side": "short", "qty": 0.1, "entry": 665, "stop": 715, "target": 570,
					"arm":        map[string]any{"kind": "close_below", "timeframe": "1d", "price": 660, "applies": "arm"},
					"until":      "2026-12-21T00:00:00Z",
					"conditions": []any{map[string]any{"kind": "close_above", "timeframe": "4h", "price": 690, "applies": "entry"}}},
			}}}),
	})
	out, isErr := call(t, s, "order_propose", map[string]any{"drawing_id": "ai_1", "entry_type": "limit", "conditions": []any{
		map[string]any{"kind": "close_below", "timeframe": "1d", "price": 660, "applies": "arm"},
		map[string]any{"kind": "time", "at": "2026-12-21 00:00", "applies": "arm"},
	}})
	require.False(t, isErr, out)
	assert.Equal(t, []any{
		map[string]any{"kind": "close_below", "timeframe": "1d", "price": 660.0, "applies": "arm"},
		map[string]any{"kind": "time", "at": "2026-12-21T00:00:00Z", "applies": "arm"},
	}, got["conditions"])
	assert.Contains(t, out, "place the limit entry once a 1d bar closes below 660")

	out, isErr = call(t, s, "order_positions", nil)
	require.False(t, isErr, out)
	assert.Contains(t, out, "- ARMED limit entry SHORT 0.1 ZECUSDT at 665, stop 715, target 570 (id armed:p-1): nothing on the exchange yet; "+
		"it will place the limit entry once a 1d bar closes below 660 (waits until 2026-12-21 00:00 UTC); once placed, the limit rests 24 hours at most, then is cancelled unfilled. Once placed, it will cancel the entry if a 4h bar closes above 690.")

	out, isErr = call(t, s, "order_cancel", map[string]any{"pair": "ZECUSDT", "order_id": "armed:p-1"})
	require.False(t, isErr, out)
	assert.Equal(t, "cancel", cancel["kind"])
	assert.Equal(t, "armed:p-1", cancel["order_id"])
}
