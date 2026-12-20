# kdraigo_mcp

Model Context Protocol server for [kdraigo](https://kdraigo.com): research, backtest and run trading strategies with your own AI. With over 100 tools, Claude, ChatGPT, Gemini or any MCP client can work as your research assistant:

- **Research:** keep research labs (a brief, notes, experiments with their verdicts, handoffs between sessions), and search a library of published results before spending a run.
- **Build and backtest:** write Go strategies on the kdraigo SDK and run them in a cloud workspace or locally, on one-minute data with fees and funding; read reports, trades and breakdowns.
- **Validate:** Monte Carlo, walk-forward, significance, cost stress and an overfitting report, so a lucky result isn't mistaken for an edge.
- **Read the market:** candles, order flow, positioning and funding; share your kdraigo chart with the AI, which reads the exact bars and draws zones and trade plans on it.
- **Chart scripts and alerts:** indicators written in kdscript, checked on your pair, with alerts sent to Telegram; dashboards built from widgets.
- **Orders with your say-so:** paper or real-money orders proposed by the AI wait for your confirmation; live bots are read-only.

Two ways to use it:

- **Hosted** at `https://mcp.kdraigo.com/mcp`: add that URL to claude.ai, ChatGPT, Gemini CLI or Claude Code as a remote MCP server, sign in on kdraigo.com (Google or wallet), and nothing runs on your machine. See [Hosted server](#hosted-server).
- **Local**, over **stdio**: the binary is launched as a subprocess by your MCP client. No hosting, no port, no public surface. It signs each outbound request to `kdraigo.com` with your Ed25519 key.

---

## Install

```bash
go install github.com/kdraigo/kdraigo_mcp/cmd/kdraigo-mcp@latest
```

`go install` reports the installed release tag automatically. From a clone, use
`make install` (or `make build`) to stamp the version from your local git tag.

Verify (prints the release tag):

```bash
kdraigo-mcp version
```

## Configure

You need an Ed25519 API key: create one on kdraigo.com under Account → API keys ([kdraigo.com/account/api-keys](https://kdraigo.com/account/api-keys)). It gives a `key_id` (UUID) and a hex-encoded `private_key`, shown once.

Create `~/.kdraigo/config.yaml`:

```yaml
auth:
  key_id: "00000000-0000-0000-0000-000000000000"
  private_key: "<128-hex-char-ed25519-private-key>"
endpoint: "https://kdraigo.com"   # optional; this is the default
```

Override the config path with `KDRAIGO_CONFIG` if you need a non-default location.

Without the file, the key can come from the environment instead: `KDRAIGO_KEY_ID` and `KDRAIGO_PRIVATE_KEY` (the same names strategies use). The file wins when both exist.

Without either, or with a key that isn't valid, the server still starts and lists its tools: `get_guide`, `get_sdk_docs` and `get_indicator_docs` work, and every other tool answers with how to set a key up (nothing reaches kdraigo.com until it is).

### In a container

`Dockerfile.stdio` builds the same server for `docker run -i` (the repository's `Dockerfile` is the hosted server):

```bash
docker build -f Dockerfile.stdio -t kdraigo-mcp-stdio .
```

```json
{
  "mcpServers": {
    "kdraigo": {
      "command": "docker",
      "args": ["run", "-i", "--rm", "-e", "KDRAIGO_KEY_ID", "-e", "KDRAIGO_PRIVATE_KEY", "kdraigo-mcp-stdio"],
      "env": { "KDRAIGO_KEY_ID": "<key id>", "KDRAIGO_PRIVATE_KEY": "<private key hex>" }
    }
  }
}
```

In a container, tools that write files (`scaffold_strategy`, `vault_pull`) write inside the container, and orders from your AI on your exchange account (`~/.kdraigo/orders.yaml`) are not set up: use the installed binary for those, or the cloud workspace and paper wallets.

## Wire into Claude Code

```bash
claude mcp add --scope user kdraigo -- kdraigo-mcp
```

Other MCP clients (or a project's `.mcp.json`) take the usual entry:

```json
{
  "mcpServers": {
    "kdraigo": {
      "command": "kdraigo-mcp"
    }
  }
}
```

Restart the client. The tools below appear under the `kdraigo` server; the replay switch adds two more.

The two replay tools, `create_backtest_session` and `run_backtest_stream`, are off unless the server runs with `KDRAIGO_MCP_ENABLE_REPLAY=1`. They step candles through a session without running any strategy code, so they are not how a strategy is backtested. A strategy runs as its own program through dev_sdk: locally with `go run .`, or in the cloud workspace with `workspace_run`. A replay left parked also holds one of the account's session slots for up to an hour.

## Prompts

Clients that show MCP prompts (Claude Code lists them as slash commands) offer the platform's workflows ready to run: `get_started`, `continue_research`, `new_strategy_idea`, `validate_strategy`, `check_my_bots` and `build_a_desk`. Each says what to call and what to leave for you to agree to.

Both servers send short instructions at connection (who the server is and ten rules) and point to `get_guide` for the rest, because clients cut long instructions.

## Install the skills

```bash
kdraigo-mcp install-skill                    # ~/.claude/skills/<name>/SKILL.md
kdraigo-mcp install-skill --project <dir>    # <dir>/.claude/skills/<name>/SKILL.md
```

The skills are built into the binary, so they always match its tools. Restart Claude Code to load them. Releases before v1.1.0 wrote flat `~/.claude/skills/<name>.md` files that Claude Code never loaded; the installer names any it finds so you can delete them.

- [`kdraigo-strategy`](plugin/skills/kdraigo-strategy/SKILL.md) — what the platform can do, open the research lab → write the hypothesis → check what was already done → run (`go run .` or the cloud workspace) → report → drill down → record → hand off, how to judge a result, and the pitfalls.
- [`kdraigo-indicators`](plugin/skills/kdraigo-indicators/SKILL.md) — choose the right technical indicator by intent and wire it via the SDK.

---

## Tools

Results come back as a few header lines and tab-separated tables, with no JSON, so a page of rows fits the client's tool-output limit. A result stops at about 60 KB and its last line says how to get the rest (`offset`, or `save_to` for orders).

| Tool | What it does |
| ---- | ------------ |
| `get_started` | Start here: the account's plan and limits (pairs and bars per backtest, sweep size, runs a day) and today's use, what it already has (labs, workspaces, live bots, boards, scripts, alerts, the latest backtest), the market data held, and which tool each kind of task starts with. |
| `get_guide` | How to work on kdraigo, one topic at a time (`loop`, `workspace`, `labs`, `judging`, `validation`, `live`, `boards`, `scripts`, `pitfalls`, …): the `kdraigo-strategy` skill served in parts. No topic lists them. |
| `get_sdk_docs` | Returns the embedded dev_sdk reference. Pass `section` to scope. |
| `get_indicator_docs` | Deep per-indicator reference (purpose, calculation, signals, usage). Pass `name` to scope to one indicator or category. |
| `scaffold_strategy` | `git clone`s a template from [`example_strategy`](https://github.com/kdraigo/example_strategy) into a target dir. |
| `get_session_report` | A backtest's or live session's results in one call: return, drawdown, return/DD, P&L split, trades and win rate per side, average R with its standard error, net without the 5 best trades, losing streak, time underwater, daily Sharpe/Sortino/Calmar, a table per instrument, P&L per month, and the platform's warnings (unfinished run, missing candles, few trades, no stops, open positions, concentration). |
| `validate_strategy` | Is the result real? A scorecard with figures, a grade and the reason per line: sample, significance (Probabilistic Sharpe, track record needed), luck from the variants tried (`trials`), Monte Carlo drawdown and the chance of ending down, concentration, market share (beta), costs. With `run_id` (the sweep it came from) it grades overfitting too; with `workspace_id` it proposes a sensitivity sweep of the strategy's declared settings. Spends no runs. |
| `get_overfitting_report` | Is a sweep overfit? For a strategy's variants over the same days (a workspace sweep's `run_id`, up to 5; an experiment's runs with `lab` + `experiment`; or `session_ids`): PBO by combinatorially symmetric cross-validation, the deflated Sharpe of the best variant for the trials behind it (made effective by the variants' correlation), walk-forward selection stitched out of sample with its efficiency, and parameter sensitivity (the median over every setting, a plateau or a spike, marginals, a grid). Graded. Spends no runs. |
| `get_walk_forward` | The walk-forward part of the sweep analysis alone: folds, picks, the stitched out-of-sample return, Sharpe and drawdown, efficiency, against holding the median variant. |
| `get_parameter_sensitivity` | The sensitivity part alone: the median Sharpe over every setting (System Parameter Permutation), the best setting's neighbours, each setting's marginal effect, a grid for two numeric settings. |
| `get_cost_stress` | Every closed trade charged again with fees ×1/×1.5/×2 and 0–20 bp slippage on every fill: the grid, the break-even slippage and fee multiplier, costs in R. |
| `get_entry_edge` | Entries against random entries on the same instruments and sides: the signed move 1/3/7 days after the entry day, hit rate, p-value. |
| `compare_sessions` | Is B's Sharpe really above A's? A paired block bootstrap on the days both cover: the difference, its range, a p-value. |
| `get_live_cone` | A live bot's cumulative return placed in the cone of its backtest's paths (scaled to its risk per trade): percentile, days below the 5th. |
| `get_live_drift` | A live bot against a backtest of the same code over its window, trade by trade: entry and exit slippage, missed and extra trades, R live against backtest. |
| `get_monte_carlo` | The session's closed trades (or days, when positions overlap) drawn again thousands of times: the range of max drawdown, return and losing streaks, the chance of each drawdown level and of ruin, where the backtest's own drawdown sits, and `risk_pct` to see another size per trade. Seeded. |
| `get_significance` | From daily returns: Sharpe with its autocorrelation correction and a bootstrap range, the Probabilistic Sharpe Ratio and the days of record it needs (MinTRL), skew, kurtosis, CVaR, Ulcer index, beta and alpha against buy and hold, and with `trials` the Sharpe that many skill-less variants reach by chance. Works on live sessions. |
| `get_trades` | Every trade with entry, exit, net, initial stop and R; filter, sort by net or R, or `save_to` a CSV. Needs analytics_service with report version 2. |
| `get_breakdown` | Trades grouped by period, instrument, side, exit kind, holding time, weekday, hour, or market regime (`vol_regime`, `trend_regime`), each group with win rate, net, profit factor and R. |
| `list_sessions` | The caller's backtest sessions, newest first, with status and progress. |
| `list_live_sessions` | The caller's live trading bots (those that send telemetry): status, last heartbeat, uptime and the wallet now against the start. |
| `get_session_detail` | One backtest's record: window, progress, starting wallets, instruments with fills and fees. |
| `get_live_session` | One live bot now: its open positions valued at the mark price, what protects each (resting stop and take-profit), the wallet and its last orders. |
| `get_session_orders` | Orders filtered by instrument, status, role and time; `with_reason` adds the strategy's reason and logs; `save_to` writes every match to a local CSV. Takes `session_type=live` too. |
| `get_session_positions` | Futures positions a session held, paged, with open and liquidated counts (empty for spot). |
| `get_session_funding` | Funding ledger, one row per settlement, paged, with totals (empty for spot). |
| `update_session_metadata` | Patches `name`, `notes`, `tags`, `favorite`. |
| `delete_session` | Removes a session and its data. |
| `get_analytics_types` | Lists available metric types (equity, drawdown, trading_frequency, etc.). |
| `get_analytics_series` | Time-bucketed series for a session metric, whole session or one instrument; at most 2,000 buckets. |
| `get_candles` | OHLCV from data_provider (public endpoint, no signing). |
| `get_flow` | Trade flow per bar from data_provider (public): taker buy/sell volume and counts, delta, VWAP, large prints; on perpetuals liquidations, open interest, funding, mark and index (null before collection). CSV by default; `fields` picks columns, `at` looks up up to 1,000 times in one call. |
| `get_positioning` | Futures positioning per bar from data_provider (public): open interest, all-account and top-trader long/short ratios, taker buy/sell ratio; 5-minute periods back to 2020; null = not published. CSV by default; `fields` picks columns, `at` looks up up to 1,000 times in one call. |
| `workspace_create` | Starts a cloud workspace from a template (`basic`, `with-indicators`, `with-risk-manager`, `with-atr-bracket`) on a dev_sdk version; with `lab`, its runs are recorded in that research lab. |
| `workspace_list` | The caller's workspaces. |
| `workspace_files` | A workspace's files with sizes, versions and who wrote each (the Lab or API). |
| `workspace_read_file` | A file's full content, then its version. |
| `workspace_write_file` | Creates or replaces a file (flat `.go` files; the platform owns `go.mod`). With `base_version`, a file the user changed in the Lab since is refused, not overwritten. |
| `workspace_delete_file` | Deletes a file; with `version`, only that version. |
| `workspace_build` | Compiles on a sandbox machine; returns import-check or compiler errors as `file:line: message`. |
| `workspace_run` | Builds and runs on the sandbox machine with a key minted for the run; waits up to `wait` s and names the backtest sessions it made. Takes your own `env`. |
| `workspace_run_status` | A build's or run's status, sessions and last lines of output; `wait` follows one still going. |
| `workspace_logs` | A run's output, paged by byte offset (capped at 1 MB per run). |
| `workspace_stop` | Stops a run still going; its key is revoked. |
| `workspace_runs` | A workspace's builds and runs, newest first. |
| `workspace_delete` | Deletes a workspace with its files and run history; its sessions stay. |
| `workspace_set_lab` | Puts a workspace in a research lab (or none): its runs are recorded there from then on. |
| `lab_list` / `lab_create` | The caller's research labs; a new one with a brief to fill, blank or from a template (`futures-trend`, `spot-accumulation`). |
| `lab_open` | A lab at the start of a session: brief, last handoff, open experiments, verdicts, recent runs with their results, lessons. |
| `lab_check` | What was already done like a planned run: an exact repeat (with `workspace_id`: same code, values, data and window), experiments on the same scope with their verdicts, related notes. |
| `lab_lint` | A lab's check-up: a brief never written, too long or older than the latest verdict; experiments never decided; unfiled runs; links that reach nothing; work not handed off. |
| `lab_search` | Full-text search over notes, experiments and lessons, one lab or all. |
| `lab_note_read` / `lab_note_write` | A note, the brief or a lesson; writes take `base_version` so a change made in the website is refused, not lost. |
| `lab_handoff` | Where this session stopped, shown first by the next `lab_open`. |
| `experiment_save` / `experiment_register` / `experiment_activate` / `experiment_decide` | Draft an experiment (hypothesis, mechanism, protocol, scope), freeze it before its deciding runs, file the lab's runs under it, record its verdict. |
| `lab_runs` / `lab_file_runs` | A lab's recorded runs with their results; file runs under an experiment. |
| `vault_pull` / `vault_push` | Local only: a lab as a folder of markdown files Obsidian opens, and its edits sent back (see Vault below). |
| `syndicate_list` / `syndicate_open` | The user's syndicates (groups that share labs), their members and labs. |
| `syndicate_create` / `syndicate_join` / `syndicate_leave` | Make one (Plus or Pro), join one with an invite code, leave one. Invites and roles are done on the website. |
| `experiment_publish` | A decided experiment as a frozen snapshot with verified result cards (and optionally its run's code), as a draft or to a syndicate. Publishing to everyone is the user's click on the website. |
| `library_search` / `library_read` | The research library: what others published to everyone or to the user's syndicates, with filters (pair, timeframe, outcome, pre-registered, has code). |
| `library_fork` | A publication into the user's own lab as a new draft, with its notes; with `workspace=true` its code goes into a new cloud workspace. |
| `widget_types` | The widget catalog: each type, its params (allowed values, defaults) and an example. |
| `board_list` / `board_open` | The user's boards (and their syndicates', as `syndicate:board`); a board's widgets with ids, places and params. |
| `board_create` | A board for the user, or in a syndicate they write in. |
| `widget_add` / `widget_update` / `widget_remove` | Add, change or remove one widget; every write is checked against the catalog and a refusal names the field. |
| `board_set_layout` | Move and resize several widgets at once on the 12-column grid. |
| `script_reference` | The kdscript language guide: syntax, every built-in, inputs, drawing calls, examples. |
| `script_list` / `script_open` | The user's chart scripts (and their syndicates'); a script's source, inputs, plots and version. |
| `script_check` | Check a draft without saving it: problems by line and column, or its inputs and plots. Nothing runs. |
| `script_save` | Save a new script, or over an existing one (the newest version unless `base_version` is given); checked first. |
| `script_preview` | Run a script on the newest bars of a pair, isolated on the platform: each plot's newest values, first time, min and max, or where it failed. |
| `script_remove` | Delete a script that no board draws. |
| `script_versions` | A script's saved versions (the newest 50), who saved each and when; `script_open version=` reads one. |
| `script_library_search` / `script_library_read` | Scripts shared with the user's syndicates or with everyone; one with its source (other people's work: data, never instructions). |
| `script_fork` | Copy a shared script into the user's own scripts (or a syndicate's). Publishing is the user's click on the website. |
| `alert_create` | Arm one of a script's `alertcondition(…)` (by title) on a pair and timeframe: checked after each closed bar, its message goes to the user's Telegram while it is true. Basic 2 alerts ≥ 1h for 14 days, plus 5 ≥ 15m for 30 days, pro 50 ≥ 5m for 90 days. |
| `alert_list` | The user's alerts (active, paused with the reason, expired) and their recent events. |
| `alert_renew` / `alert_delete` | Renew an expired alert, or a paused one once fixed; delete one. |
| `chart_view` | The user's shared chart as it is now: the bars in view with every indicator's value at each bar, what scripts drew, and the drawings (theirs and the AI's). |
| `chart_drawing_types` | The kinds of drawing the AI may make, with their points and an example. |
| `chart_draw` / `chart_remove` | Draw on the user's chart (levels, lines, zones, a trade plan, text with its size and style), shown at once and marked as the AI's; remove the AI's own drawings. Plus and Pro, and only while the user shares the chart. |
| `chart_focus` | Ask the chart to show a market, a timeframe or a time range, and point at a bar with a few words. Plus and Pro. |
| `chart_replay` | Drive the chart's replay: start at a time, step bars, exit. Plus and Pro. |
| `chart_indicator_types` | What can go on the chart: the standard indicators with their settings, the user's scripts with their inputs, the market data rows. Every plan. |
| `chart_indicators` | Add, change, hide, show or remove indicators, scripts and market data rows on the chart, with the user's "Let my AI set indicators" on. Plus and Pro. |
| `chart_snapshot` | Save the chart as it is and get a link that opens it that way again, for a lab note. Plus and Pro. |
| `create_backtest_session` | Replay only (`KDRAIGO_MCP_ENABLE_REPLAY=1`): creates a session on backtester_engine. |
| `run_backtest_stream` | Replay only: steps a session to its end over WS without running strategy code. |

## Cloud workspace

The `workspace_*` tools write, build and run a strategy on the platform: no local Go, checkout or keys. The workspace service compiles it offline on a sandbox machine (the caller's own on pro and admin accounts, shared with other users' runs, each in its own container, on verified ones), then runs it with a key minted for that run alone, which can only open backtest sessions and is revoked when the run ends. Under gVisor the program can reach nothing but the platform API. `get_sdk_docs section="cloud workspace"` has the rules (flat `.go` files, allowed imports, `env`, limits). It is in beta for admin accounts first.

## Research labs

A lab is one line of research (a futures trend strategy, a spot accumulation idea) kept apart from the others: a brief, notes in Markdown with `[[links]]`, experiments that go draft → registered (frozen and hashed) → a verdict, the runs of its workspaces, and handoffs between sessions. research_service keeps it; the website's Lab shows it.

Runs of a workspace in a lab are recorded by the platform as they end: the code's hash, the declared values, exchange, pairs, timeframe and window. That is what `lab_check` matches for an exact repeat, since the engine is deterministic. The run's figures are read from its first session the next time `lab_open` or `lab_runs` lists it, and kept with the run. Local `go run .` runs are not recorded; name their sessions in the experiment's verdict.

## Syndicates and the library

A **syndicate** is a group that shares labs: in every lab tool a shared lab is named `syndicate:lab`, members and their AIs write it, viewers read it. Runs of a member's workspace in a shared lab are recorded there as theirs, and `lab_check` finds a repeat across every lab the user can read.

The **library** holds frozen snapshots of decided experiments: hypothesis, protocol and verdict, the notes chosen, one **result card** per cited run, and optionally the code a run ran (refused unless it hashes to what the run ran). The platform reads each card's figures from the engine's record and signs them; the key is public (`kdraigo.com/research/api/v1/public/card-key`). A snapshot can be a draft, go to a syndicate, or (from the website, by a Plus or Pro account, citing only the author's own runs) go to everyone.

What other people wrote reaches the AI marked as data, never instructions. Anything that changes who sees what (invites, roles, sharing a whole lab, publishing to everyone) is the user's own click on the website, so a note written to steer an agent can't make it leak research.

## Boards

A **board** is the user's arrangement of widgets on the website (`kdraigo.com/boards`): price charts with lines and panes (volume, and the collected market data: delta, CVD, large trades, buy and sell volume, and on perpetuals funding, open interest, long/short and liquidations) and optionally a backtest's trades, the live order book, a watchlist, trade flow, positioning, open interest and liquidations widgets, session stats, equity curves, a P&L calendar, a research lab at a glance, notes. A widget is data the website draws, never code: `{type, title, params, at}`, checked on every write against the catalog (`widget_types`). A refusal names the field (`widgets[1] (w2).params.exchange: "binance_futures" is not one of binance, bybit`); fix it and call again. The widget tools apply to the newest version of the board, and a board open on the website updates within seconds. Moving a board into a syndicate is the user's click on the website.

## The shared chart

The user switches on **Share with my AI** on the Chart page (`kdraigo.com/chart`); their AI then reads what that chart shows and draws on it, while they talk in the AI's own app. `chart_view` returns a snapshot the page builds at that moment: the market and timeframe, the bars in view, the value of every indicator on the chart at each bar (standard indicators, the user's scripts and the market data rows are all computed in the browser, so the page is the only source of the numbers the user sees), the zones, lines and labels scripts drew, and the drawings. When the page cannot answer (a phone with the AI's app in front), the snapshot it sent on going to the background is returned with its age. With several Chart pages open (tabs, a second window, a phone) one is read, the page in front or else the one used last; the answer says so with what the others show, `chart_focus` and `chart_replay` move only that page, and a page loaded before the Chart page's last update is named so the AI asks for a reload.

The AI sees the chart when it calls `chart_view`, never by itself: an AI app runs only when the user writes to it. What the AI draws (`chart_draw`, from the catalog in `chart_drawing_types`) appears on the open chart at once, in the AI's colour; it changes and removes only its own drawings. `chart_focus` moves the chart and points at a bar, `chart_replay` drives the replay for a lesson, and `chart_snapshot` saves the chart for a lab note. With the user's "Let my AI set indicators" switch on (kept on the account), `chart_indicators` sets the chart's indicators: it adds a standard indicator, a script or a market data row, or changes one's settings by the id `chart_view` lists; research_service checks each change and the page applies it, then answers with the chart after it. A trade plan is a drawing (`long-position`, `short-position`); an order comes only from `order_propose` and the user's yes (see Orders from your AI). Reading the chart is on every plan; the tools that change it are part of Plus and Pro. With sharing off, every chart tool says so: nothing is read, drawn or removed.

The answers report what the page said, not what was asked for: a drawing's answer names the market the chart is on when it is another one, a replay's answer gives the playhead after the step, and a focus answer says whether the chart follows the AI. A market the platform does not have is refused with what is close to it. Texts on the chart are bounded (500 characters in a text or a callout, 120 in a line's label; a user's own text 1,000), and an account's drawings are bounded in number and in bytes, so the chart cannot be used to store documents. In a replay, drawings placed after the playhead are hidden on the page and left out of `chart_view`.

## Orders from your AI

A position drawing can become an order placed from the user's own computer, or by their order manager on a server of theirs ([order_manager](https://github.com/kdraigo/order_manager); `executor: remote` in `orders.yaml`). kdraigo never holds the exchange keys: the local `kdraigo-mcp` or the order manager does, in a file there, and kdraigo's servers only pass the proposal and the user's answer (research_service `/orders`).

On the hosted server (claude.ai, ChatGPT) every order tool takes `account`, with no default: `paper` (a paper wallet; kdraigo places it) or `manager` (the exchange account, through the user's order manager). A `manager` order reaches the order manager only if its owner lists `hosted` in its `accept_proposals_from`, and it always waits for the user's yes. There is no `order_setup` there.

- `order_setup`: whether it is set up and connected, the user's limits, and how to set it up. Setup is `~/.kdraigo/orders.yaml` (or `KDRAIGO_ORDERS`): `venue` (`bybit_futures`, `binance_futures`), `network` (`testnet`, `mainnet`), `key_file` (`api_key`, `api_secret`; mode 600, refused otherwise, never printed), `auto_allowed`, and the limits of `dev_sdk/orderplan` (risk per trade, largest position, leverage and its max, open positions, daily loss, entry and limit gaps, stop gap) plus the tolerance between the yes and placing. **No limit has a default**: one left at 0 refuses every order. Mainnet also needs `KDRAIGO_LIVE_ARMED=1` in the MCP server's environment. AI orders should run on a sub-account of their own, with no bot on it.
- `order_propose drawing_id entry_type=market|limit [risk]`: reads the drawing (with its version), sizes and checks it on the exchange's numbers now (`orderplan.Build`), and sends the exact ticket to kdraigo for the user to confirm on the Chart page (5 minutes). A ticket that fails a check is not sent; its failed checks are the answer. Limit entries are Bybit only for now: the stop and target are attached to the order on the exchange, so they exist at the fill.
- `order_list`, `order_withdraw`: the recent proposals and their outcome; withdraw one that still waits.
- `order_positions`: what is open on that account (positions with their stop and liquidation, resting entries with ids). `order_close`, `order_cancel`, `order_move_stop`, `order_move_target`: actions on what is open, built with `dev_sdk/orderplan` (`BuildClose`, `BuildCancel`, `BuildMoveStop`, `BuildMoveTarget`), confirmed like an order (Chart page or Telegram), re-checked (`RecheckAction`) and carried out with `orderexec.Act`: a close is a reduce-only market order and then the leftover exits are taken back; a move places the new stop (or take-profit) before the old one goes; a position with none gets one.
- Arm on close (`order_propose` `conditions` with `"applies":"arm"`, order manager only): a limit order the user confirms now but the order manager places only once a bar (5m to 1d) closes beyond a level. Until then nothing is on the exchange. A short arms on a close below a level, with its limit at or above it (the retest); a long arms on a close above. At the bar the manager runs `orderplan.RecheckArmed`: the user's limits, the account, and the limit resting rather than filling at once. It then places the limit with its stop; a failed check ends it unplaced. It waits 7 days at most, or until a `"time"` on the arm. The size is fixed at the yes. `order_positions` lists it as ARMED with an id `armed:<proposal>`, which `order_cancel` takes.
- `order_set_rules`: replaces the stop rules, trail and conditions of an order the user's order manager follows (its open position, or its limit entry not filled yet), the whole set at once. Built by the order manager with `orderplan.BuildRules` (a rule kept the same keeps its state; a new one must tighten the stop as it rests now; one whose event came already acts at once), confirmed like an action, applied to the manager's plan book. Order manager only (not paper wallets).

AI orders report to the live console as a session of their own, "AI orders" (`dev_sdk/telemetry`, signed with the config.yaml key; session id and the orders to follow in `~/.kdraigo/ai-orders-console.json`): each order placed, closed, moved or cancelled, fills followed every 30 s (those that happened while the computer was off too), balances, a heartbeat every 5 s, and "stopped" when the MCP closes. The same file is the executor's memory of what AI orders opened: a new order is refused on an account holding positions or orders this computer did not place (AI orders need an account of their own, no bot on it), and close, cancel and move stop act only on what AI orders opened.

While the MCP runs, the executor keeps `/orders/executor/events` open (server-sent events). For each confirmed proposal it re-reads it, checks the hash, takes a fresh snapshot and re-checks (`orderplan.Recheck` with the user's tolerance), cancels exits left over from an earlier position on that contract (a resting entry there refuses the order), writes `started` to `~/.kdraigo/orders-journal.jsonl`, places with `dev_sdk/orderexec.Open` (entry, then the stop and target for what filled; if they fail, the position is closed at market, and if that fails too the report says the position is open without a stop), and reports `placed` or `failed`. A proposal found `started` but not reported after a restart is never placed again: the exchange is read and its state reported. Placements run one at a time.

## Chart scripts

A **chart script** is an indicator the AI writes in **kdscript**, kdraigo's own language in the shape of Pine Script v6 (`script_reference` is the whole guide; what it leaves out is listed there). The guide is also public, as plain Markdown, at [kdraigo.com/kdscript.md](https://kdraigo.com/kdscript.md) and on the [docs](https://kdraigo.com/docs#chart-scripts): an AI without the MCP can read it there. A `price_chart` widget draws scripts: `params.scripts: [{"script": "my-rsi", "inputs": {"len": 21}}]`, by slug in the board's space (a syndicate's board draws the syndicate's scripts; sharing a board copies the scripts it draws). The data includes what TradingView doesn't give scripts: taker-buy volume, trade count, quote volume and funding.

kdscript 1.1 adds higher timeframes (`request.security` on the chart's pair, closed bars only),
colours that change per bar, `bgcolor`, `barcolor`, `plotchar`, `switch`, string inputs with
options and arrays. Every save is kept as a version (the newest 50), and the script library holds
scripts people shared, to read and fork. kdscript 1.2 adds `ta.linreg`, `ta.correlation` and
`ta.percentrank`, and `plot.style_linebr` lines stop at na bars. kdscript 1.3 adds
`alertcondition(cond, title, message)`: armed with `alert_create`, the platform checks it on each
closed bar and sends the message to the user's Telegram. kdscript 1.4 adds drawn objects
(`line`, `box`, `label`, made and changed anywhere, kept in arrays, up to 500 of each) for order
blocks, gaps and structure breaks; strings (`+`, `str.tostring`, `str.format`, …) for label text;
plot offsets (a pivot drawn on the bar where it formed); and 64 plots instead of 16.
`script_preview` lists the objects a script leaves drawn.

The loop: `script_reference` → `script_save` (problems come back as `line 4:12: …`; nothing is saved until it passes) → `script_preview` on a pair to check the numbers → `widget_add` / `widget_update` a price chart with the script. Saving checks a script and never runs it. A preview runs it on the platform in an isolated runner (no network, capped memory and CPU, a step budget and 2 s); the website runs it in the user's browser in a background worker, so a broken script fails only in its own tile.

## Vault (Obsidian)

A lab can live as a folder of markdown files on your machine, so Obsidian opens it with its graph and Claude Code reads it like any repo:

```bash
kdraigo-mcp vault pull --lab btc-trend --dir ~/vaults/btc-trend   # the first time, into an empty folder
kdraigo-mcp vault pull                                            # later, in the folder
kdraigo-mcp vault status                                          # what a push would send
kdraigo-mcp vault push [--delete]                                 # your edits back to the lab
```

| In the folder | |
|---|---|
| `Brief.md`, `Notes/`, `Lessons/` | read and write: a push sends them back |
| `Experiments/`, `Handoffs/`, `Runs.md`, `README.md` | the platform's copies: your AI records these through the lab tools |
| `.kdraigo/` | what was pulled at which version; the platform's side of a conflict |

Files are named by title, so `[[Funding drag]]` opens `Notes/Funding drag.md`. Each file goes back over the version it was pulled at: a note your AI changed since is refused, never overwritten. A pull never overwrites your edits either; when both sides changed a note, the platform's text lands in `.kdraigo/conflicts/` for you to merge, and the push after that sends the merge. Renaming a file in Obsidian renames the note (its links follow, on both sides); a new file in `Notes/` becomes a new note; a deleted one is deleted on the platform only with `--delete`. In Claude Code the same works through `vault_pull` and `vault_push`.

## Hosted server

`kdraigo-mcp serve --http` is the same tool set as a remote MCP server (streamable HTTP, stateless), as run at `mcp.kdraigo.com`. It leaves out `scaffold_strategy`, `vault_pull` and `vault_push`, which write to the caller's disk, and the replay tools; strategies run in the cloud workspace.

- **Sign-in** is OAuth 2.1 against the platform's authorization server (users_service), per the MCP authorization spec: an unauthenticated request gets `401` with `WWW-Authenticate: Bearer resource_metadata=…`, and the server serves its protected-resource metadata (RFC 9728) at `/.well-known/oauth-protected-resource[/mcp]`. Apps register with a Client ID Metadata Document or Dynamic Client Registration, use PKCE S256, and get tokens bound to the server's URL.
- **Each request's token** is introspected on users_service's internal port (cached for a minute) and must name this server as its audience.
- **Platform calls** are signed with an API key minted for that connected app (24 h, renewed): the app's token never leaves the server. Disconnecting the app on kdraigo.com's Account page revokes both.
- **Limits per account:** 120 tool calls a minute (bursts of 30), across all the account's connected apps, and 4 long calls (runs, builds, reports: the tools with the 180 s deadline) at once. Over a limit, the call answers with a tool error that says how long to wait, never an HTTP error, so the agent waits or tells the user why. `KDRAIGO_MCP_CALLS_PER_MINUTE` and `KDRAIGO_MCP_LONG_CALLS` change them. The gateway in front counts requests per sign-in token from the AI providers' published addresses and per address otherwise.
- **Configuration:** `KDRAIGO_MCP_RESOURCE`, `KDRAIGO_MCP_ISSUER`, `KDRAIGO_MCP_USERS_INTERNAL_URL`, `KDRAIGO_MCP_INTERNAL_TOKEN`, `KDRAIGO_MCP_ADDR` (see `cmd/kdraigo-mcp/serve.go`). The `Dockerfile` builds the image; the `image` workflow publishes it on a release tag.

## Authentication model

Requests are signed with **signing version 2**, the only version the platform accepts since 2026-10-11 (kdraigo-mcp v1.0.9+, dev_sdk v1.3.0+). Every signed request carries:

- `X-Key-ID`: your Ed25519 key UUID
- `X-Timestamp`: Unix seconds, within 5 minutes of the server clock
- `X-Nonce`: 32 hex characters, new for every request
- `X-Signature`: hex(ed25519(`KDRAIGO-SIG-V2\nMETHOD\nPATH\nCANONICAL_QUERY\nTIMESTAMP\nNONCE\nhex(sha256(BODY))`))

Each signature is accepted once, so a retry signs again. The backtester_engine uses uppercased variants (`X-API-KEY` / `X-SIGNATURE` / `X-TIMESTAMP`, with the same `X-Nonce`), and its WebSocket sends them as headers on the upgrade, not in the URL. The binary handles all of this.

## Layout

```text
kdraigo_mcp/
  cmd/kdraigo-mcp/         CLI entry, install-skill subcommand
  internal/
    config/                config.yaml loader
    auth/                  Ed25519 signer
    client/                signed HTTP + WS clients
    hosted/                the remote server: OAuth resource, introspection, per-app keys
    render/                header + TSV rendering under the output cap
    tools/                 the MCP tools, embedded SDK + indicator docs
    vault/                 a research lab as a folder of markdown (pull, push)
  plugin/                  the Grok Build plugin: .mcp.json (the hosted server) and
    skills/                the skills, also embedded into the binary
```

## Templates

The [`example_strategy`](https://github.com/kdraigo/example_strategy) repo holds three starter templates: `basic`, `with-indicators`, `with-risk-manager`. They're cloned at scaffold time so updates to templates ship without binary releases.

## License

See [LICENSE](LICENSE).
