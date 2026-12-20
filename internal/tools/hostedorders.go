package tools

import (
	"context"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/kdraigo/kdraigo_mcp/internal/orders"
)

// The hosted server's order tools (wiki roadmap/order_manager_distribution.md,
// slice 4). An order goes where the user chose, said out loud with account:
//   - paper: one of their paper wallets; kdraigo places it (Phase 9 of the
//     paper exchange);
//   - manager: their exchange account, through their own order manager on a
//     server of theirs, which takes it only if its owner allows a browser AI
//     there (accept_proposals_from: hosted). kdraigo never holds the key.
// There is no default: a model that leaves account out proposes nothing,
// rather than real money (the user, 2026-11-30). Every order waits for the
// user's yes on kdraigo.com or in Telegram.

const accountDesc = `Where the order goes, as the user said: "paper" (one of their paper wallets, virtual money; kdraigo places it) or "manager" (their exchange account, real money, through their own order manager on a server of theirs). Never guess: ask the user if they did not say`

const accountMissing = `account: say where the order goes, "paper" (a paper wallet, virtual money) or "manager" (the user's exchange account, real money, through their order manager). Ask the user if they did not say: never guess. Nothing was proposed.`

const hostedManagerDesc = `With account "manager": the order manager's id (order_positions shows it); empty is the one connected`

// RegisterHostedOrders adds the hosted server's order tools: on a paper
// wallet or, through the user's order manager, on their exchange account.
func RegisterHostedOrders(s *server.MCPServer, d Deps) {
	srv := orders.HTTPServer{HTTP: d.HTTP}
	a := &AIOrders{Remote: true, Server: srv, hosted: true}
	addPaperWallets(s, srv)

	add(s, mcp.NewTool("order_propose",
		mcp.WithDescription(`Propose a long-position or short-position drawing on the user's chart as an order, on the account the user chose: "paper", one of their paper wallets (kdraigo sizes it from the wallet's limits and places it), or "manager", their exchange account through their own order manager (it sizes the order from the limits on its server and places it). `+
			"Either way the exact order waits for the user's yes on kdraigo.com/chart or in Telegram (5 minutes): you never confirm it, and an order from here is never placed without asking. "+
			"A manager order reaches the order manager only if its owner allows orders from a browser AI on it (accept_proposals_from: hosted, on that server); if not, it says so, and the paper wallet works meanwhile. "+
			"Only when the user asked for an order; ask them market or limit, and paper or their order manager, if they did not say. chart_view lists the drawings and their ids. "+
			`With account "manager", read its limits in order_positions first and propose within them. `+
			"When that account already holds positions or entries in the same direction, the answer adds a warning with what is lost if every stop fills: tell the user before they confirm."),
		mcp.WithString("account", mcp.Required(), mcp.Enum("paper", "manager"), mcp.Description(accountDesc)),
		mcp.WithString("drawing_id", mcp.Required(), mcp.Description("The position drawing's id, from chart_view")),
		mcp.WithString("entry_type", mcp.Required(), mcp.Enum("market", "limit"), mcp.Description("How the user chose to enter: at market now, or a limit at the drawing's entry")),
		mcp.WithString("paper_wallet", mcp.Description(`With account "paper": `+paperWalletDesc+"; empty is the active one")),
		mcp.WithString("manager", mcp.Description(hostedManagerDesc)),
		mcp.WithString("venue", mcp.Description("The drawing's chart venue; empty is the shared chart's")),
		mcp.WithString("pair", mcp.Description("The drawing's pair, e.g. BTCUSDT; empty is the shared chart's")),
		mcp.WithNumber("risk", mcp.Description("USDT the user wants to risk on this one, below their limit; empty uses the limit")),
		mcp.WithArray("partials", mcp.Description(`With account "manager" only. Take profit in parts, only when the user asked for it: up to 3 parts taken before the drawing's target, nearest first, each a price and the part of the position it takes; the drawing's target takes the rest. E.g. [{"price":0.9385,"fraction":0.5},{"price":0.945,"fraction":0.25}]`)),
		mcp.WithBoolean("stop_to_entry", mcp.Description(`With account "manager" and partials: the order manager moves the stop to the entry once the first part is taken. Only when the user asked for it`)),
		mcp.WithArray("conditions", mcp.Description(`With account "manager" only. `+conditionsHelp)),
		mcp.WithArray("stop_rules", mcp.Description(`With account "manager" only. `+stopRulesHelp)),
		mcp.WithObject("trail", mcp.Description(`With account "manager" only. `+trailHelp)),
		mcp.WithString("replaces", mcp.Description(`With account "manager" only. `+replacesHelp)),
		additive(false),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		switch req.GetString("account", "") {
		case "paper":
			if managerOnly(req) {
				return mcp.NewToolResultError(`partials, stop_to_entry, conditions, stop_rules, trail and replaces are the order manager's: with account "paper", propose without them (to change a waiting paper order, cancel it, then propose). Nothing was proposed.`), nil
			}
			return paperPropose(ctx, srv, req, orders.KindOpen), nil
		case "manager":
			return a.forRequest(req).proposeRemote(ctx, req), nil
		}
		return mcp.NewToolResultError(accountMissing), nil
	})

	action := func(kind, name, desc string) {
		opts := []mcp.ToolOption{
			mcp.WithDescription(desc + ` On account "paper" kdraigo carries it out after the user's yes; on account "manager" the user's order manager builds and carries it out after their yes (only if its owner allows a browser AI on it).`),
			mcp.WithString("account", mcp.Required(), mcp.Enum("paper", "manager"), mcp.Description(accountDesc)),
			mcp.WithString("paper_wallet", mcp.Description(`With account "paper": `+paperWalletDesc+"; empty is the active one")),
			mcp.WithString("manager", mcp.Description(hostedManagerDesc)),
			mcp.WithString("pair", mcp.Description("The contract, e.g. BTCUSDT; empty is the shared chart's")),
		}
		switch kind {
		case orders.KindCancel:
			opts = append(opts, mcp.WithString("order_id", mcp.Description(`The resting entry's id, or an armed order's "armed:…" id (order_positions); empty when only one rests`)))
		case orders.KindMoveStop:
			opts = append(opts, mcp.WithNumber("stop", mcp.Required(), mcp.Description("The new stop's price")))
		case orders.KindMoveTarget:
			opts = append(opts, mcp.WithNumber("target", mcp.Required(), mcp.Description("The new take-profit's price")))
		}
		opts = append(opts, additive(false))
		add(s, mcp.NewTool(name, opts...), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			switch req.GetString("account", "") {
			case "paper":
				return paperPropose(ctx, srv, req, kind), nil
			case "manager":
				return a.forRequest(req).actRemote(ctx, kind, req), nil
			}
			return mcp.NewToolResultError(accountMissing), nil
		})
	}
	action(orders.KindClose, "order_close", "Propose closing the position on a contract, all of it, at market; its stop and target are taken back. The user confirms it on kdraigo.com/chart or in Telegram. Only when the user asks to close.")
	action(orders.KindCancel, "order_cancel", "Propose cancelling a resting limit entry that has not filled, with its stop and target. The user confirms it on kdraigo.com/chart or in Telegram. order_positions lists the resting entries and their ids.")
	action(orders.KindMoveTarget, "order_move_target", "Propose setting an open position's take-profit, or moving the one it has, to a new price: above the price now for a long (below for a short), at least the minimum gap from it. The user confirms it on kdraigo.com/chart or in Telegram.")
	action(orders.KindMoveStop, "order_move_stop", "Propose moving an open position's stop to a new price: below the price now for a long (above for a short), at least the minimum gap from it, before the liquidation. The new stop is placed before the old one goes. The user confirms it on kdraigo.com/chart or in Telegram.")

	add(s, mcp.NewTool("order_set_rules",
		mcp.WithDescription(rulesSetHelp+` With account "manager" only: the user's order manager builds it and applies it after their yes (only if its owner allows a browser AI on it).`),
		mcp.WithString("account", mcp.Required(), mcp.Enum("manager"), mcp.Description(`"manager": the user's exchange account through their order manager (paper wallets have no rules)`)),
		mcp.WithString("manager", mcp.Description(hostedManagerDesc)),
		mcp.WithString("pair", mcp.Description("The contract, e.g. BTCUSDT; empty is the shared chart's")),
		mcp.WithArray("stop_rules", mcp.Description("The order's stop rules, the whole set. "+stopRulesHelp)),
		mcp.WithObject("trail", mcp.Description("The order's trailing stop; leave it out to have none. "+trailHelp)),
		mcp.WithArray("conditions", mcp.Description(rulesConditionsHelp)),
		additive(false),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if req.GetString("account", "") != "manager" {
			return mcp.NewToolResultError(`account: "manager" (paper wallets have no stop rules, trails or conditions). Nothing was proposed.`), nil
		}
		set, err := readRulesSet(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error() + ". Nothing was proposed."), nil
		}
		return a.forRequest(req).actRemote(ctx, orders.KindRules, req, set), nil
	})

	add(s, mcp.NewTool("order_positions",
		mcp.WithDescription(`What is open on the account: "paper" (a paper wallet) or "manager" (the user's exchange account, as their order manager last reported it, and whether it takes orders from a browser AI). Each position (side, size, entry, the price now, P&L, its stop and target, the liquidation) and the resting entries with their ids; for "manager", also its limits (risk, size, entry and stop gaps, how long a limit rests, TradFi access). Read it before order_propose, order_close, order_cancel or order_move_stop. Reads only.`),
		mcp.WithString("account", mcp.Required(), mcp.Enum("paper", "manager"), mcp.Description(`Which account to read: "paper" or "manager"; read both when the user did not say`)),
		mcp.WithString("paper_wallet", mcp.Description(`With account "paper": `+paperWalletDesc+"; empty is the active one")),
		mcp.WithString("manager", mcp.Description(hostedManagerDesc)),
		mcp.WithString("pair", mcp.Description(`With account "manager": one contract, e.g. BTCUSDT; empty reads every open position`)),
		readOnly(),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		switch req.GetString("account", "") {
		case "paper":
			return paperPositions(ctx, srv, req.GetString("paper_wallet", "")), nil
		case "manager":
			return a.forRequest(req).positionsRemote(ctx, strings.ToUpper(req.GetString("pair", ""))), nil
		}
		return mcp.NewToolResultError(`account: "paper" or "manager". Nothing was read.`), nil
	})
	addOrderListWith(s, srv, false)
	addOrderWithdrawWith(s, srv, false)
}

// forRequest is the shared hosted AIOrders with this call's manager: one
// copy per call, since the hosted server serves every user at once.
func (a *AIOrders) forRequest(req mcp.CallToolRequest) *AIOrders {
	c := *a
	c.Manager = req.GetString("manager", "")
	return &c
}

// managerOnly: the call names something only an order manager does.
func managerOnly(req mcp.CallToolRequest) bool {
	args := req.GetArguments()
	for _, k := range []string{"partials", "conditions", "stop_rules", "trail"} {
		if v, ok := args[k]; ok && v != nil {
			if l, isList := v.([]any); isList && len(l) == 0 {
				continue
			}
			return true
		}
	}
	return req.GetBool("stop_to_entry", false) || replacesOf(req) != ""
}
