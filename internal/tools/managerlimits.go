package tools

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kdraigo/kdraigo_mcp/internal/orders"
)

// managerLimitsText is an order manager's limits for order_positions, so the
// AI reads them before order_propose instead of learning one from a refused
// order (agent feedback F7, 2026-12-18). venue is the manager's exchange.
func managerLimitsText(l *orders.ManagerLimits, venue string) string {
	var b strings.Builder
	if l == nil {
		b.WriteString("Its limits: not reported (an order manager before v0.12.0); an order outside them is refused with the reason.\n")
		return b.String()
	}
	b.WriteString("Its limits (its orders file, on its server; read them before order_propose: an order outside them is refused):\n")
	risk := fmt.Sprintf("- risk: %s USDT a trade if the stop fills", num(l.RiskPerTrade))
	if len(l.RiskPerMarket) > 0 {
		keys := make([]string, 0, len(l.RiskPerMarket))
		for k := range l.RiskPerMarket {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + " " + num(l.RiskPerMarket[k])
		}
		risk += " (" + strings.Join(parts, ", ") + ")"
	}
	b.WriteString(risk + "; an order may ask less, never more\n")
	fmt.Fprintf(&b, "- size: position value up to %s USDT, opened at leverage %s (most %s)\n", num(l.MaxPositionValue), num(l.Leverage), num(l.MaxLeverage))
	day := fmt.Sprintf("- up to %d open positions; no new position once today's realized loss (UTC day) reaches %s USDT", l.MaxOpenPositions, num(l.MaxDailyLoss))
	if l.MaxDailyLoss > 0 && l.MaxDailyLoss < l.RiskPerTrade {
		day += " (less than one trade's risk: one stopped trade ends the day's new positions)"
	}
	if l.MaxOrdersPerDay > 0 {
		day += fmt.Sprintf("; up to %d new positions a day", l.MaxOrdersPerDay)
	}
	if l.MinRewardToRisk > 0 {
		day += fmt.Sprintf("; the target must pay at least %sR", num(l.MinRewardToRisk))
	}
	b.WriteString(day + "\n")
	fmt.Fprintf(&b, "- entry at market: within %s of the price now; at placing, after the user's yes, the price may have moved %s and the risk grown %s at most\n",
		pct(l.MaxEntryGap), pct(l.PriceDrift), pct(l.RiskSlack))
	fmt.Fprintf(&b, "- limit entry: within %s of the price now (an armed one: of its arm level); once placed it rests %s hours at most, then is cancelled unfilled\n",
		pct(l.MaxLimitGap), num(l.LimitRestHours))
	if l.ArmDefaultHours > 0 {
		fmt.Fprintf(&b, "- armed entry (arm on a bar's close): waits for its bar %s hours unless the order gives its own time (up to %s days)\n", num(l.ArmDefaultHours), num(l.ArmMaxDays))
	} else {
		fmt.Fprintf(&b, "- armed entry (arm on a bar's close): waits for its bar up to %s days, and that long when the order gives no time\n", num(l.ArmMaxDays))
	}
	fmt.Fprintf(&b, "- stop: at least %s from the entry\n", pct(l.MinStopGap))
	if len(l.Markets) > 0 {
		fmt.Fprintf(&b, "- markets: only %s\n", strings.Join(l.Markets, ", "))
	}
	if l.AutoAllowed {
		b.WriteString("- it may place without the user's yes (auto_allowed)\n")
	} else {
		b.WriteString("- every order waits for the user's yes\n")
	}
	const tradFi = "- TradFi perpetuals (gold, oil, stocks, ETFs): "
	switch l.TradFi {
	case "open":
		b.WriteString(tradFi + "open to this account\n")
	case "not_signed":
		b.WriteString(tradFi + "NOT open: the account has not signed Binance's TradFi-Perps agreement (its owner signs it; orders on them are refused until then)\n")
	case "none":
		b.WriteString(tradFi + "none listed on its network\n")
	case "":
		if venue == "binance_futures" {
			b.WriteString(tradFi + "not known yet (the manager checks it as it starts, then every hour)\n")
		}
	default:
		b.WriteString(tradFi + l.TradFi + "\n")
	}
	return b.String()
}

// restHours is how long a placed limit entry rests: the manager's own word,
// or 24 hours (every order manager so far).
func restHours(l *orders.ManagerLimits) float64 {
	if l != nil && l.LimitRestHours > 0 {
		return l.LimitRestHours
	}
	return 24
}
