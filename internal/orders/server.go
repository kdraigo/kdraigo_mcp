package orders

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kdraigo/dev_sdk/orderplan"

	"github.com/kdraigo/kdraigo_mcp/internal/client"
)

// Proposal is research_service's order proposal.
type Proposal struct {
	ID string `json:"id"`
	// Kind is open (Ticket is an orderplan.Ticket) or an action on what is
	// open: close, cancel, move_stop (Ticket is an orderplan.Action).
	Kind           string          `json:"kind"`
	Venue          string          `json:"venue"`
	Pair           string          `json:"pair"`
	DrawingID      string          `json:"drawing_id"`
	DrawingVersion int64           `json:"drawing_version"`
	Side           string          `json:"side"`
	EntryType      string          `json:"entry_type"`
	Ticket         json.RawMessage `json:"ticket"`
	Hash           string          `json:"hash"`
	Status         string          `json:"status"`
	Mode           string          `json:"mode"`
	Executor       string          `json:"executor"`
	CreatedAt      time.Time       `json:"created_at"`
	ExpiresAt      time.Time       `json:"expires_at"`
	DecidedAt      *time.Time      `json:"decided_at,omitempty"`
	DecidedVia     *string         `json:"decided_via,omitempty"`
	Result         json.RawMessage `json:"result,omitempty"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
	// PaperAccount and PaperName: an order on a paper wallet, which
	// kdraigo places itself (no executor); nil for the exchange account.
	PaperAccount *string `json:"paper_account,omitempty"`
	PaperName    *string `json:"paper_name,omitempty"`
}

// IsAction: a close, cancel, move_stop or move_target.
func (p *Proposal) IsAction() bool {
	switch p.Kind {
	case KindClose, KindCancel, KindMoveStop, KindMoveTarget, KindRules:
		return true
	}
	return false
}

// OpenTicket is an open's ticket.
func (p *Proposal) OpenTicket() (orderplan.Ticket, error) {
	var t orderplan.Ticket
	if p.IsAction() {
		return t, fmt.Errorf("proposal %s is a %s, not an open", p.ID, p.Kind)
	}
	return t, json.Unmarshal(p.Ticket, &t)
}

// Action is an action's.
func (p *Proposal) Action() (orderplan.Action, error) {
	var a orderplan.Action
	if !p.IsAction() {
		return a, fmt.Errorf("proposal %s is an open, not an action", p.ID)
	}
	return a, json.Unmarshal(p.Ticket, &a)
}

// Proposal kinds (research_service db.Kind*).
const (
	KindOpen       = "open"
	KindClose      = "close"
	KindCancel     = "cancel"
	KindMoveStop   = "move_stop"
	KindMoveTarget = "move_target"
	// KindRules replaces the stop rules, trail and conditions of an order the
	// user's order manager follows.
	KindRules = "rules"
)

// Proposal states (research_service db.Proposal*).
const (
	StatusPending   = "pending"
	StatusConfirmed = "confirmed"
	StatusPlaced    = "placed"
	StatusFailed    = "failed"
)

// ProposalInput is POST /orders/proposals: an open from a drawing (Ticket),
// or an action (Kind and Action).
type ProposalInput struct {
	Venue          string            `json:"venue"`
	Pair           string            `json:"pair"`
	DrawingID      string            `json:"drawing_id,omitempty"`
	DrawingVersion int64             `json:"drawing_version,omitempty"`
	Ticket         *orderplan.Ticket `json:"ticket,omitempty"`
	Kind           string            `json:"kind,omitempty"`
	Action         *orderplan.Action `json:"action,omitempty"`
	Executor       string            `json:"executor"`
	AutoAllowed    bool              `json:"auto_allowed"`
}

// Drawing is a stored chart drawing with its version.
type Drawing struct {
	ID      string          `json:"id"`
	Author  string          `json:"author"`
	Body    json.RawMessage `json:"body"`
	Version int64           `json:"version"`
}

// Server is what the executor asks kdraigo: an interface, so tests use a fake.
type Server interface {
	ChartMarket(ctx context.Context) (venue, pair string, err error)
	Drawings(ctx context.Context, venue, pair string) ([]Drawing, error)
	Propose(ctx context.Context, in ProposalInput) (*Proposal, error)
	Proposal(ctx context.Context, id string) (*Proposal, error)
	Proposals(ctx context.Context, limit int) ([]Proposal, error)
	Withdraw(ctx context.Context, id string) (*Proposal, error)
	Report(ctx context.Context, id, executor, status string, result any) (*Proposal, error)
	Events(ctx context.Context, executor string) (io.ReadCloser, error)
}

// HTTPServer is Server over the MCP's signed client (research_service).
type HTTPServer struct{ HTTP *client.HTTP }

const api = "/api/v1/dev"

// APIError is a refusal from kdraigo, with its status and words.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return e.Message }

func (s HTTPServer) do(ctx context.Context, method, path string, q url.Values, body, out any) error {
	raw, status, err := s.HTTP.Do(ctx, true, client.HeaderStyleStandard, method, client.Research, api+path, q, body)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		msg := strings.TrimSpace(string(raw))
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			msg = e.Error
		}
		return &APIError{Status: status, Message: msg}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s %s: decode: %w", method, path, err)
	}
	return nil
}

// ChartMarket is the market of the user's shared chart now.
func (s HTTPServer) ChartMarket(ctx context.Context) (string, string, error) {
	var r struct {
		Reason string `json:"reason"`
		View   *struct {
			Venue string `json:"venue"`
			Pair  string `json:"pair"`
		} `json:"view"`
	}
	if err := s.do(ctx, http.MethodGet, "/chart/view", nil, nil, &r); err != nil {
		return "", "", err
	}
	if r.View == nil {
		reason := r.Reason
		if reason == "" {
			reason = "there is no shared chart"
		}
		return "", "", fmt.Errorf("no chart to read: %s", reason)
	}
	return r.View.Venue, r.View.Pair, nil
}

func (s HTTPServer) Drawings(ctx context.Context, venue, pair string) ([]Drawing, error) {
	var r struct {
		Drawings []Drawing `json:"drawings"`
	}
	err := s.do(ctx, http.MethodGet, "/charts/"+url.PathEscape(venue)+"/"+url.PathEscape(pair)+"/drawings", nil, nil, &r)
	return r.Drawings, err
}

func (s HTTPServer) Propose(ctx context.Context, in ProposalInput) (*Proposal, error) {
	var p Proposal
	return &p, s.do(ctx, http.MethodPost, "/orders/proposals", nil, in, &p)
}

func (s HTTPServer) Proposal(ctx context.Context, id string) (*Proposal, error) {
	var p Proposal
	return &p, s.do(ctx, http.MethodGet, "/orders/proposals/"+url.PathEscape(id), nil, nil, &p)
}

func (s HTTPServer) Proposals(ctx context.Context, limit int) ([]Proposal, error) {
	var r struct {
		Proposals []Proposal `json:"proposals"`
	}
	err := s.do(ctx, http.MethodGet, "/orders/proposals", url.Values{"limit": {strconv.Itoa(limit)}}, nil, &r)
	return r.Proposals, err
}

func (s HTTPServer) Withdraw(ctx context.Context, id string) (*Proposal, error) {
	var p Proposal
	return &p, s.do(ctx, http.MethodPost, "/orders/proposals/"+url.PathEscape(id)+"/reject", nil, struct{}{}, &p)
}

func (s HTTPServer) Report(ctx context.Context, id, executor, status string, result any) (*Proposal, error) {
	var p Proposal
	body := map[string]any{"executor": executor, "status": status, "result": result}
	return &p, s.do(ctx, http.MethodPost, "/orders/proposals/"+url.PathEscape(id)+"/result", nil, body, &p)
}

func (s HTTPServer) Events(ctx context.Context, executor string) (io.ReadCloser, error) {
	resp, err := s.HTTP.Stream(ctx, client.Research, api+"/orders/executor/events", url.Values{"executor": {executor}})
	if err != nil {
		var se *client.StatusError
		if ok := asStatus(err, &se); ok {
			var e struct {
				Error string `json:"error"`
			}
			msg := se.Body
			if json.Unmarshal([]byte(se.Body), &e) == nil && e.Error != "" {
				msg = e.Error
			}
			return nil, &APIError{Status: se.Status, Message: msg}
		}
		return nil, err
	}
	return resp.Body, nil
}

// PlanInput is POST /orders/plans: ask the user's order manager to build and
// propose a position drawing's order (executor: remote).
type PlanInput struct {
	Venue     string  `json:"venue"`
	Pair      string  `json:"pair"`
	DrawingID string  `json:"drawing_id"`
	EntryType string  `json:"entry_type"`
	Risk      float64 `json:"risk,omitempty"`
	Manager   string  `json:"manager,omitempty"`
	// Partials take parts of the position before the drawing's target,
	// which takes the rest; StopToEntry moves the stop to the entry after the
	// first.
	Partials    []Partial `json:"partials,omitempty"`
	StopToEntry bool      `json:"stop_to_entry,omitempty"`
	// Conditions cancel the resting entry or close the position on a bar's
	// close, or cancel the entry at a time; the order manager checks them.
	Conditions []orderplan.Condition `json:"conditions,omitempty"`
	// StopRules move the stop on events (a target, a price, a bar's close);
	// the order manager checks them (v0.7.0 on).
	StopRules []orderplan.StopRule `json:"stop_rules,omitempty"`
	// Trail moves the stop after each closed bar once it started; the order
	// manager checks it (v0.8.0 on).
	Trail *orderplan.Trail `json:"trail,omitempty"`
	// Replaces is an entry still waiting on the same pair that this order
	// takes the place of: one yes cancels it and places this one (order
	// manager v0.14.0 on).
	Replaces string `json:"replaces,omitempty"`
}

// Partial is a part of the position taken at a price before the drawing's
// target.
type Partial struct {
	Price    float64 `json:"price"`
	Fraction float64 `json:"fraction"`
}

// Request is an order manager's request as research_service keeps it:
// pending, proposed (with the proposal it made), refused, failed, expired.
type Request struct {
	ID        string          `json:"id"`
	Executor  string          `json:"executor"`
	Status    string          `json:"status"`
	Result    json.RawMessage `json:"result,omitempty"`
	Proposal  *Proposal       `json:"proposal,omitempty"`
	ExpiresAt time.Time       `json:"expires_at"`
}

// Request states (research_service db.Request*).
const (
	RequestPending  = "pending"
	RequestProposed = "proposed"
	RequestRefused  = "refused"
	RequestFailed   = "failed"
	RequestExpired  = "expired"
)

// ProposePlan sends the plan to the order manager and returns its answer, or
// the request still pending after kdraigo's wait.
func (s HTTPServer) ProposePlan(ctx context.Context, in PlanInput) (*Request, error) {
	var r Request
	return &r, s.do(ctx, http.MethodPost, "/orders/plans", nil, in, &r)
}

// Request reads one request again.
func (s HTTPServer) Request(ctx context.Context, id string) (*Request, error) {
	var r Request
	return &r, s.do(ctx, http.MethodGet, "/orders/requests/"+url.PathEscape(id), nil, nil, &r)
}

// ActionPlanInput is POST /orders/actions: ask the order manager to build and
// propose an action on what it holds (executor: remote).
type ActionPlanInput struct {
	Kind    string  `json:"kind"`
	Venue   string  `json:"venue"`
	Pair    string  `json:"pair"`
	OrderID string  `json:"order_id,omitempty"`
	Stop    float64 `json:"stop,omitempty"`
	Target  float64 `json:"target,omitempty"`
	// rules: the followed order's new stop rules, trail and conditions (the
	// whole set).
	StopRules  []orderplan.StopRule  `json:"stop_rules,omitempty"`
	Trail      *orderplan.Trail      `json:"trail,omitempty"`
	Conditions []orderplan.Condition `json:"conditions,omitempty"`
	Manager    string                `json:"manager,omitempty"`
}

// ProposeActionPlan sends the action to the order manager and returns its
// answer.
func (s HTTPServer) ProposeActionPlan(ctx context.Context, in ActionPlanInput) (*Request, error) {
	var r Request
	return &r, s.do(ctx, http.MethodPost, "/orders/actions", nil, in, &r)
}

// ManagerView is one of the user's order managers as research_service lists
// it, with its last state when read alone.
type ManagerView struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Venue   string        `json:"venue"`
	Network string        `json:"network"`
	Online  bool          `json:"online"`
	Active  bool          `json:"active"`
	StateAt *time.Time    `json:"state_at,omitempty"`
	State   *ManagerState `json:"state,omitempty"`
	// ChecksOrigin: the manager checks where a proposal came from;
	// AcceptsFrom is what it takes (local, hosted).
	ChecksOrigin bool     `json:"checks_origin"`
	AcceptsFrom  []string `json:"accepts_from,omitempty"`
}

// ManagerState is what an order manager last reported it holds.
type ManagerState struct {
	Available float64 `json:"available"`
	Equity    float64 `json:"equity"`
	Positions []struct {
		Symbol      string  `json:"symbol"`
		Side        string  `json:"side"`
		Qty         float64 `json:"qty"`
		Entry       float64 `json:"entry"`
		Mark        float64 `json:"mark"`
		Unrealized  float64 `json:"unrealized"`
		Liquidation float64 `json:"liquidation"`
		Stop        float64 `json:"stop"`
		Target      float64 `json:"target"`
		// Several targets, nearest first, and the manager's following of
		// them (v0.4.0 on).
		Targets []struct {
			Price float64 `json:"price"`
			Qty   float64 `json:"qty"`
		} `json:"targets"`
		Followed     bool                  `json:"followed"`
		TargetsDone  int                   `json:"targets_done"`
		TargetsTotal int                   `json:"targets_total"`
		StopToEntry  bool                  `json:"stop_to_entry"`
		StopMoved    bool                  `json:"stop_moved"`
		Conditions   []orderplan.Condition `json:"conditions"`
		// StopRules and each one's state ("" waiting, due, done, skipped),
		// v0.7.0 on; StopToEntry is the first of them then.
		StopRules      []orderplan.StopRule `json:"stop_rules"`
		StopRulesState []string             `json:"stop_rules_state"`
		// Trail, v0.8.0 on: when it started (zero: not yet), the best price
		// since, and where it last put (or wants) the stop.
		Trail        *orderplan.Trail `json:"trail"`
		TrailStarted time.Time        `json:"trail_started"`
		TrailBest    float64          `json:"trail_best"`
		TrailLevel   float64          `json:"trail_level"`
	} `json:"positions"`
	OpenOrders []struct {
		ID         string  `json:"id"`
		Symbol     string  `json:"symbol"`
		Side       string  `json:"side"`
		Type       string  `json:"type"`
		Qty        float64 `json:"qty"`
		Price      float64 `json:"price"`
		StopPrice  float64 `json:"stop_price"`
		ReduceOnly bool    `json:"reduce_only"`
	} `json:"open_orders"`
	// Resting is the limit entries the manager follows (v0.3.0 on): each
	// rests beside its stop, and its target is placed at the fill.
	Resting []struct {
		Symbol  string  `json:"symbol"`
		Side    string  `json:"side"`
		EntryID string  `json:"entry_id"`
		Qty     float64 `json:"qty"`
		Entry   float64 `json:"entry"`
		Stop    float64 `json:"stop"`
		Target  float64 `json:"target"`
		Targets []struct {
			Price    float64 `json:"price"`
			Fraction float64 `json:"fraction"`
		} `json:"targets"`
		Conditions []orderplan.Condition `json:"conditions"`
		StopRules  []orderplan.StopRule  `json:"stop_rules"`
		Trail      *orderplan.Trail      `json:"trail"`
		Expires    time.Time             `json:"expires"`
	} `json:"resting"`
	// Armed is the limit entries kept until a bar closes beyond a level
	// (arm on close, order_manager v0.11.0 on): nothing of them is on the
	// exchange yet. ID is what order_cancel names ("armed:<proposal>").
	Armed []struct {
		ID         string                `json:"id"`
		Symbol     string                `json:"symbol"`
		Side       string                `json:"side"`
		Qty        float64               `json:"qty"`
		Entry      float64               `json:"entry"`
		Stop       float64               `json:"stop"`
		Target     float64               `json:"target"`
		Targets    []orderplan.TargetLeg `json:"targets"`
		Arm        orderplan.Condition   `json:"arm"`
		Until      time.Time             `json:"until"`
		Conditions []orderplan.Condition `json:"conditions"`
		StopRules  []orderplan.StopRule  `json:"stop_rules"`
		Trail      *orderplan.Trail      `json:"trail"`
		Triggered  string                `json:"triggered"`
	} `json:"armed"`
	// Limits is what the manager allows, from its orders file (dev_sdk
	// ordermanager.ManagerLimits, order_manager v0.12.0 on; nil before).
	Limits *ManagerLimits `json:"limits"`
}

// ManagerLimits is an order manager's limits as it reports them: amounts in
// USDT, gaps as fractions (0.005 = 0.5%).
type ManagerLimits struct {
	RiskPerTrade     float64            `json:"risk_per_trade"`
	RiskPerMarket    map[string]float64 `json:"risk_per_market"`
	MaxPositionValue float64            `json:"max_position_value"`
	Leverage         float64            `json:"leverage"`
	MaxLeverage      float64            `json:"max_leverage"`
	MaxOpenPositions int                `json:"max_open_positions"`
	MaxDailyLoss     float64            `json:"max_daily_loss"`
	MaxOrdersPerDay  int                `json:"max_orders_per_day"`
	MinRewardToRisk  float64            `json:"min_reward_to_risk"`
	MaxEntryGap      float64            `json:"max_entry_gap"`
	MaxLimitGap      float64            `json:"max_limit_gap"`
	MinStopGap       float64            `json:"min_stop_gap"`
	Markets          []string           `json:"markets"`
	PriceDrift       float64            `json:"price_drift"`
	RiskSlack        float64            `json:"risk_slack"`
	LimitRestHours   float64            `json:"limit_rest_hours"`
	ArmMaxDays       float64            `json:"arm_max_days"`
	ArmDefaultHours  float64            `json:"arm_default_hours"` // v0.13.0 on; 0: the 7-day maximum
	AutoAllowed      bool               `json:"auto_allowed"`
	// TradFi: open, not_signed, none (none listed on its network), or empty
	// (not checked yet).
	TradFi string `json:"tradfi"`
}

// Managers lists the user's order managers.
func (s HTTPServer) Managers(ctx context.Context) ([]ManagerView, error) {
	var r struct {
		Managers []ManagerView `json:"managers"`
	}
	return r.Managers, s.do(ctx, http.MethodGet, "/orders/managers", nil, nil, &r)
}

// Manager reads one, with its last state.
func (s HTTPServer) Manager(ctx context.Context, id string) (*ManagerView, error) {
	var m ManagerView
	return &m, s.do(ctx, http.MethodGet, "/orders/managers/"+url.PathEscape(id), nil, nil, &m)
}
