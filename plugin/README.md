# kdraigo plugin

Research, backtest and run trading strategies with your own AI. This plugin connects your agent to [kdraigo](https://kdraigo.com): research labs with notes and verdicts, Go strategies backtested on one-minute data with fees and funding, validation (Monte Carlo, walk-forward, overfitting report), your chart shared with the AI, chart scripts with Telegram alerts, and orders that wait for your confirmation.

## What it installs

| Component | What it is |
|---|---|
| MCP server `kdraigo` | The hosted kdraigo MCP server, `https://mcp.kdraigo.com/mcp` (streamable HTTP), with over 100 tools. |
| Skill `kdraigo-strategy` | How to develop, backtest, validate and judge a strategy with those tools, and read how live bots are doing. |
| Skill `kdraigo-indicators` | How to choose a technical indicator by intent and wire it in a strategy. |

Nothing runs on your machine: no scripts, hooks or binaries. The skills are text, and the server is a URL.

## Sign-in

The server needs a kdraigo account; a free plan is enough to start. On first use your agent opens the sign-in page on kdraigo.com (OAuth 2.1 with PKCE), and you allow the app there. No key goes into this plugin or your config. You can remove an app's access at any time on kdraigo.com under Account → AI apps.

## Network and data

- The plugin talks only to `mcp.kdraigo.com`, and sign-in uses `kdraigo.com`.
- The tools read and write your own kdraigo account: labs, strategies in your cloud workspace, backtests, boards and scripts.
- Orders are never placed by the AI. An order tool only proposes one; you confirm each on kdraigo.com or in Telegram first. Exchange keys never pass through the AI or kdraigo's servers.

Privacy policy: <https://kdraigo.com/privacy>. Plans and prices: <https://kdraigo.com/pricing>.

## More

- The full tool list: the [repository README](../README.md#tools) and the public server card at <https://mcp.kdraigo.com/.well-known/mcp/server-card.json>.
- A local server with the same tools, for running strategies on your own machine: see the [repository README](../README.md).
- Support: contact@kdraigo.com.

## License

MIT, as the rest of this repository ([LICENSE](../LICENSE)).
