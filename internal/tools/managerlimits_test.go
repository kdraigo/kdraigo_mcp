package tools

import (
	"testing"
	"time"

	"github.com/kdraigo/dev_sdk/orderplan"

	"github.com/kdraigo/kdraigo_mcp/internal/orders"
	"github.com/stretchr/testify/assert"
)

// order_positions prints the manager's limits (agent feedback F7).
func TestManagerLimitsText(t *testing.T) {
	l := &orders.ManagerLimits{RiskPerTrade: 5, RiskPerMarket: map[string]float64{"XAUUSDT": 2, "BTCUSDT": 4}, MaxPositionValue: 400, Leverage: 5, MaxLeverage: 5,
		MaxOpenPositions: 3, MaxDailyLoss: 3, MaxEntryGap: 0.005, MaxLimitGap: 0.02, MinStopGap: 0.003, PriceDrift: 0.003, RiskSlack: 0.15,
		LimitRestHours: 24, ArmMaxDays: 7, TradFi: "open"}
	out := managerLimitsText(l, "binance_futures")
	for _, want := range []string{
		"read them before order_propose",
		"- risk: 5 USDT a trade if the stop fills (BTCUSDT 4, XAUUSDT 2); an order may ask less, never more\n",
		"- size: position value up to 400 USDT, opened at leverage 5 (most 5)\n",
		"up to 3 open positions; no new position once today's realized loss (UTC day) reaches 3 USDT (less than one trade's risk: one stopped trade ends the day's new positions)\n",
		"- entry at market: within 0.5% of the price now; at placing, after the user's yes, the price may have moved 0.3% and the risk grown 15% at most\n",
		"- limit entry: within 2% of the price now (an armed one: of its arm level); once placed it rests 24 hours at most, then is cancelled unfilled\n",
		"waits for its bar up to 7 days, and that long when the order gives no time\n", // v0.12.0: no default reported
		"- stop: at least 0.3% from the entry\n",
		"- every order waits for the user's yes\n",
		"- TradFi perpetuals (gold, oil, stocks, ETFs): open to this account\n",
	} {
		assert.Contains(t, out, want)
	}
	assert.NotContains(t, out, "markets:")
	assert.NotContains(t, out, "new positions a day")

	l.MaxDailyLoss, l.MaxOrdersPerDay, l.MinRewardToRisk, l.Markets, l.AutoAllowed, l.TradFi = 15, 4, 1.5, []string{"BTCUSDT", "XAUUSDT"}, true, "not_signed"
	out = managerLimitsText(l, "binance_futures")
	assert.Contains(t, out, "reaches 15 USDT; up to 4 new positions a day; the target must pay at least 1.5R\n")
	assert.NotContains(t, out, "one stopped trade")
	assert.Contains(t, out, "- markets: only BTCUSDT, XAUUSDT\n")
	assert.Contains(t, out, "- it may place without the user's yes (auto_allowed)\n")
	assert.Contains(t, out, "NOT open: the account has not signed Binance's TradFi-Perps agreement")

	l.TradFi = ""
	assert.Contains(t, managerLimitsText(l, "binance_futures"), "TradFi perpetuals (gold, oil, stocks, ETFs): not known yet")
	assert.NotContains(t, managerLimitsText(l, "bybit_futures"), "TradFi")

	l.ArmDefaultHours = 48
	assert.Contains(t, managerLimitsText(l, "binance_futures"), "- armed entry (arm on a bar's close): waits for its bar 48 hours unless the order gives its own time (up to 7 days)\n")
	assert.Equal(t, 24.0, restHours(nil))
	assert.Equal(t, 12.0, restHours(&orders.ManagerLimits{LimitRestHours: 12}))

	assert.Equal(t, "Its limits: not reported (an order manager before v0.12.0); an order outside them is refused with the reason.\n", managerLimitsText(nil, "binance_futures"))
}

// An armed proposal says the whole wait: its bar, its own end time, and the
// 24 hours its limit rests once placed (F1).
func TestTicketText_ArmedTimeline(t *testing.T) {
	at := time.Date(2026, 12, 20, 21, 0, 0, 0, time.UTC)
	tk := orderplan.Ticket{Venue: "binance_futures", Symbol: "AAVEUSDT", Side: orderplan.Long, EntryType: orderplan.AtLimit, Entry: 94.25, Qty: 2.5, Stop: 92.3, Target: 99.15,
		Leverage: 5, Conditions: []orderplan.Condition{
			{Kind: orderplan.CloseAbove, Timeframe: "4h", Price: 96.14, Applies: orderplan.OnArm},
			{Kind: orderplan.AtTime, At: at, Applies: orderplan.OnArm},
		}}
	out := ticketText(tk)
	assert.Contains(t, out, "The order manager will place the limit entry once a 4h bar closes above 96.14.\n"+
		"The order manager will stop waiting at 2026-12-20 21:00 UTC if no bar armed it (nothing placed).\n"+
		"Once a bar arms it, the limit rests 24 hours at most, then is cancelled unfilled.\n")
	tk.Conditions = nil
	assert.NotContains(t, ticketText(tk), "Once a bar arms it")
}
