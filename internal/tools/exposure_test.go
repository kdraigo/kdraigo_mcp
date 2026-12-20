package tools

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kdraigo/dev_sdk/orderplan"
	"github.com/kdraigo/kdraigo_mcp/internal/orders"
)

func exposureState(t *testing.T, raw string) *orders.ManagerState {
	t.Helper()
	var s orders.ManagerState
	require.NoError(t, json.Unmarshal([]byte(raw), &s))
	return &s
}

// F5: a warning listing what is already in the new order's direction, with
// what all of it loses if every stop fills; the other direction is left out.
func TestExposureText(t *testing.T) {
	s := exposureState(t, `{
		"positions": [
			{"symbol":"NEARUSDT","side":"short","qty":-35,"entry":2.31,"mark":2.30,"stop":2.45},
			{"symbol":"SOLUSDT","side":"long","qty":1,"entry":180,"mark":181,"stop":175}
		],
		"resting": [{"symbol":"XLMUSDT","side":"short","entry_id":"236","qty":909,"entry":0.1185,"stop":0.124}],
		"armed": [{"id":"armed:27e6","symbol":"AAVEUSDT","side":"long","qty":2.5,"entry":94.25,"stop":92.3}],
		"limits": {"max_daily_loss": 15}
	}`)
	ticket := orderplan.Ticket{Side: orderplan.Short, Symbol: "LINKUSDT", Risk: 5}

	got := exposureText(ticket, s, "")
	assert.Contains(t, got, "Same direction (short) on this account already: NEARUSDT short 35 (open), 4.90 USDT to its stop; XLMUSDT short 909 (limit at 0.1185), 5.00 USDT to its stop.")
	assert.Contains(t, got, "With this order, 14.90 USDT is lost if every stop fills (before fees); the daily loss limit is 15.00 USDT.")
	s.Limits.MaxDailyLoss = 14
	assert.Contains(t, exposureText(ticket, s, ""), "the daily loss limit is 14.00 USDT, which that would reach.")
	s.Limits.MaxDailyLoss = 15
	assert.Contains(t, got, "nothing was refused")
	assert.NotContains(t, got, "AAVE", "the other direction is left out")
	assert.NotContains(t, got, "SOL")

	// The entry an order replaces is not counted (F3).
	assert.NotContains(t, exposureText(ticket, s, "236"), "XLMUSDT")

	long := orderplan.Ticket{Side: orderplan.Long, Symbol: "BTCUSDT", Risk: 5}
	got = exposureText(long, s, "")
	assert.Contains(t, got, "SOLUSDT long 1 (open), 5.00 USDT to its stop; AAVEUSDT long 2.5 (armed, limit at 94.25), 4.88 USDT to its stop.")
	assert.Contains(t, got, "14.88 USDT", "5 + 5 + 4.875")
	assert.NotContains(t, exposureText(long, s, "armed:27e6"), "AAVEUSDT", "an armed entry replaced is not counted")
}

func TestExposureText_StopsAndNothing(t *testing.T) {
	s := exposureState(t, `{
		"positions": [
			{"symbol":"NEARUSDT","side":"short","qty":-35,"entry":2.31,"mark":2.10,"stop":2.30},
			{"symbol":"OPUSDT","side":"short","qty":-10,"entry":1.5,"mark":1.5,"stop":0}
		]
	}`)
	got := exposureText(orderplan.Ticket{Side: orderplan.Short, Risk: 5}, s, "")
	assert.Contains(t, got, "NEARUSDT short 35 (open), its stop at or past break-even")
	assert.Contains(t, got, "OPUSDT short 10 (open), NO STOP")
	assert.Contains(t, got, "5.00 USDT is lost if every stop fills (before fees), and more: a position without a stop has no limit.")
	assert.NotContains(t, got, "daily loss", "no limits reported")

	assert.Empty(t, exposureText(orderplan.Ticket{Side: orderplan.Long, Risk: 5}, s, ""), "nothing long")
	assert.Empty(t, exposureText(orderplan.Ticket{Side: orderplan.Short, Risk: 5}, nil, ""), "no state")
}
