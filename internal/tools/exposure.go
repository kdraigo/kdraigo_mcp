package tools

import (
	"fmt"
	"math"
	"strings"

	"github.com/kdraigo/dev_sdk/orderplan"
	"github.com/kdraigo/kdraigo_mcp/internal/orders"
)

// exposure is one position or entry on the manager's account in a direction.
type exposure struct {
	what string  // "NEARUSDT short 35 (open)"
	loss float64 // what it loses if its stop fills, USDT; 0 for a stop at or past break-even
	stop bool    // false: it has no stop, so its loss has no bound
}

// sameDirection lists what the manager last reported in side's direction,
// each with what it realizes as a loss if its stop fills: from the entry to
// the stop, as the daily loss limit counts it (a stop moved past the entry
// closes in profit: 0). skip is an entry left out: the one an order replaces.
func sameDirection(s *orders.ManagerState, side orderplan.Side, skip string) []exposure {
	if s == nil {
		return nil
	}
	want := string(side)
	var out []exposure
	for _, p := range s.Positions {
		if !strings.EqualFold(p.Side, want) || p.Qty == 0 {
			continue
		}
		e := exposure{what: fmt.Sprintf("%s %s %s (open)", p.Symbol, want, num(math.Abs(p.Qty))), stop: p.Stop > 0}
		if e.stop {
			from := p.Entry
			if from <= 0 {
				from = p.Mark
			}
			e.loss = lossTo(side, from, p.Stop, math.Abs(p.Qty))
		}
		out = append(out, e)
	}
	for _, r := range s.Resting {
		if !strings.EqualFold(r.Side, want) || (skip != "" && r.EntryID == skip) {
			continue
		}
		e := exposure{what: fmt.Sprintf("%s %s %s (limit at %s)", r.Symbol, want, num(r.Qty), num(r.Entry)), stop: r.Stop > 0}
		if e.stop {
			e.loss = lossTo(side, r.Entry, r.Stop, r.Qty)
		}
		out = append(out, e)
	}
	for _, r := range s.Armed {
		if !strings.EqualFold(r.Side, want) || (skip != "" && r.ID == skip) {
			continue
		}
		e := exposure{what: fmt.Sprintf("%s %s %s (armed, limit at %s)", r.Symbol, want, num(r.Qty), num(r.Entry)), stop: r.Stop > 0}
		if e.stop {
			e.loss = lossTo(side, r.Entry, r.Stop, r.Qty)
		}
		out = append(out, e)
	}
	return out
}

// lossTo is what qty loses going from price to stop, never below 0.
func lossTo(side orderplan.Side, price, stop, qty float64) float64 {
	d := price - stop
	if side == orderplan.Short {
		d = stop - price
	}
	return math.Max(0, d*qty)
}

// exposureText (F5) warns, never refuses: what is already open, resting or
// armed in the new order's direction, and what all of it loses together if
// every stop fills, against the manager's daily loss limit. Empty when
// nothing else is in that direction.
func exposureText(t orderplan.Ticket, s *orders.ManagerState, skip string) string {
	list := sameDirection(s, t.Side, skip)
	if len(list) == 0 {
		return ""
	}
	total, unbounded := t.Risk, false
	parts := make([]string, len(list))
	for i, e := range list {
		switch {
		case !e.stop:
			unbounded = true
			parts[i] = e.what + ", NO STOP"
		case e.loss == 0:
			parts[i] = e.what + ", its stop at or past break-even"
		default:
			parts[i] = fmt.Sprintf("%s, %s USDT to its stop", e.what, usd(e.loss))
		}
		total += e.loss
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\nSame direction (%s) on this account already: %s.", t.Side, strings.Join(parts, "; "))
	fmt.Fprintf(&b, " With this order, %s USDT is lost if every stop fills (before fees)", usd(total))
	if unbounded {
		b.WriteString(", and more: a position without a stop has no limit")
	}
	if s.Limits != nil && s.Limits.MaxDailyLoss > 0 {
		fmt.Fprintf(&b, "; the daily loss limit is %s USDT", usd(s.Limits.MaxDailyLoss))
		if total >= s.Limits.MaxDailyLoss {
			b.WriteString(", which that would reach")
		}
	}
	b.WriteString(". Markets in one direction tend to move together: tell the user before they confirm. This is a warning; nothing was refused.")
	return b.String()
}

// usd is an amount to the cent, unsigned.
func usd(v float64) string { return fmt.Sprintf("%.2f", math.Round(v*100)/100) }
