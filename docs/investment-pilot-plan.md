# Investment pilot — PLN budget and starting strategy

**Prepared 10 October 2026 · Investment Idea Lab / PRJ-006 · Proposed plan**

## Recommendation

Start with **paper trading of one daily 20/50-day trend hypothesis**, compared with a buy-and-hold baseline. Allocate **250 zł/month for this project's tools** and **10,000 zł of simulated capital**. Deposit **0 zł into a broker during this stage**. This is a research plan, not an adopted trading decision or a forecast of returns.

Assumptions: one private user, US and European instruments, existing local Rori installation, daily observations rather than intraday trading. No subscription, paid model run, broker deposit or order is authorized by saving this plan.

## How much money is needed?

Conversions use **1 USD = 3.9022 PLN**, NBP table 197/A/NBP dated 9 October 2026. This is a reference rate, not the exchange rate your card or broker guarantees. Estimates below exclude applicable taxes, payment conversion charges, development labour, electricity and shared Rori/cloud infrastructure costs.

| Item | First pilot estimate | Meaning |
|---|---:|---|
| Existing local hosting | 0 zł additional hosting fee | Reuse current computer; availability and electricity still matter |
| Twelve Data Grow entry tier | 113.16 zł/month ($29) | Subject to exact exchange, symbol, history and personal-use entitlement |
| Model API allocation | 40–80 zł/month | Proposed spending allocation for bounded research and critique; not an enforced app limit |
| Planning contingency | 40 zł/month | Allowance for variable usage and billing differences; not a tax calculation |
| Recurring estimate | **193.16–233.16 zł/month** | Round the planning envelope to **250 zł/month** |
| Three-month recurring envelope | **750 zł** | Historical-data purchase and engineering remain outside this envelope |
| Paper portfolio | **10,000 virtual zł** | Simulated accounting only; no real deposit |
| Later live experiment | **1,000–5,000 zł, illustrative only** | Separate money at risk; not a suitability assessment, broker minimum or requirement to proceed |

An inexpensive feed/connectivity trial can use free Basic data plus a **50–100 zł/month** model allocation if the required symbols are available. That does not establish full European coverage or sufficient historical data.

Twelve Data advertises Grow **from $29/month**, not every credit tier at that price. Pro starts at **$99/month ≈386.32 zł** before AI or other costs. Do not buy a real-time tier for a daily strategy unless a specific requirement justifies it. Grow excludes deep historical data; sufficient backtest history needs a separate entitlement check and possibly an additional quote. Public/commercial display requires a separate licensing assessment; this private-use estimate is not a public SaaS budget.

API spending depends on actual tokens across executive, specialist, critic, synthesis and retries. For scale only, the official OpenAI Standard short-context table lists GPT-6.1 Sol at $2 per million input tokens and $10 per million output tokens: **1 million input +100,000 output = $3 ≈11.71 zł**. This example excludes cache writes, paid tools, long-context/service-tier uplifts and other providers. It is not a model selection or evidence that this model is configured in Rori. Test the available credential/model before selection. A ChatGPT/Claude subscription is not a budget for this application's API calls.

At 5,000 zł real capital, spending 250 zł/month on tools equals **5% of that capital every month**. Treat the software as an R&D expense; a small portfolio cannot be assumed to earn its running costs.

## Which strategy should come first?

| Candidate | Pilot assessment | Order |
|---|---|---|
| Broad, unleveraged ETF buy-and-hold | Simple benchmark; track dividends, fees and FX | Baseline alongside the first experiment |
| Daily SMA20/SMA50 trend | Existing transparent observation method; straightforward to reproduce | **First experimental strategy** |
| RSI reversal / 20-session breakout | Existing observations but additional assumptions and parameter choices | Only after the first evaluation pipeline works |
| News-driven or multi-agent trading | Impact explanations are not calibrated return predictions | Later, after independently measured validation |
| Monaco / Dracula | User-defined strategies without complete supplied rules | Wait for exact source, entry, exit, sizing and invalidation rules |

The trend strategy is selected for implementation simplicity, not proven superior returns. It can lag changes, whipsaw in sideways markets and underperform buy-and-hold. No catalog strategy has demonstrated profitability in this application.

### Proposed rules to freeze before testing

1. Fix a list of **2–3 broad, unleveraged, broker-eligible ETFs** covering the chosen US/European exposures. Verify exact exchange symbols, data rights, instrument currency and availability to a Polish account before naming the final list. US exposure does not require purchasing a US-listed fund.
2. Use only a **completed daily session**. Compute SMA20 and SMA50 deterministically from the previous 20 and 50 eligible closes; no AI-generated prices or indicators.
3. When flat, enter if the completed close is above SMA20 and SMA20 is above SMA50. Simulate entry at the **next available session's open**, including costs. Never fill at the same close used to produce the signal.
4. When holding, exit if the completed close is below SMA50 **or** SMA20 is at or below SMA50. Simulate exit at the next available session's open. Handle missing bars and untradeable sessions explicitly.
5. Long only; no leverage, shorts or borrowed funds. Allocate at most **25% of current simulated portfolio equity per position**, at most three positions, and no pyramiding. These are exposure limits, not loss guarantees. Correlated ETFs can still decline together.
6. Flag a **10% peak-to-trough portfolio drawdown** for a human review and suspend simulated new entries until reviewed. This monitoring threshold is not a stop-loss guarantee; gaps can exceed it. Pre-register the pause policy for both historical and paper tests.
7. Freeze rules and data conventions in a versioned setup. Changing the rules creates a new experiment. News/LLM opinions cannot silently change entries, exits or sizing.

## Step-by-step delivery

### 1. Verify connections and freeze the experiment

- Test one available OpenAI executive credential and a researcher/critic route. Use an independently verified Claude/Gemini reviewer if desired, within the same proposed API envelope.
- Verify actual daily access for each selected instrument. Store source, currency, session date, retrieval time and adjustment conventions.
- Save the rules, benchmark, cost assumptions, data requirements and evaluation criteria before collecting outcomes.

**Gate:** real, auditable observations; credential success verified; no demonstration prices or invented confidence. No live orders.

### 2. Implement historical evaluation

- Obtain several years of suitable daily history, ideally five or more and including varied regimes. Record any shorter coverage honestly.
- Add a historical ingestion path, reproducible backtest, corporate-action/dividend handling, session calendars, FX accounting, fees, spread and slippage assumptions.
- Reserve a chronological holdout; do not tune on it. Use future-unavailable information in neither signal construction nor instrument selection.
- Compare with buy-and-hold on the same universe, dates, initial allocation and cash flows. Report net returns, drawdown, exposure, turnover, trade count and uncertainty. A total-return series and explicit dividends must not double-count distributions.

**Gate:** deterministic reruns and independent review of costs, look-ahead bias, missing data and benchmark fairness. Longer history may require additional spending; get a quote before purchasing.

### 3. Add paper execution and watch it operate

- Implement an organization-scoped simulated order/fill/position/cash ledger, idempotent processing and restart recovery.
- Persist signal, strategy version, source snapshot, simulated fill, cost, approval/review state and result links. Restart the worker and confirm it cannot duplicate a fill.
- Run **8–12 weeks initially**, extending if there are too few signals. Daily trend strategies can go weeks without a trade. The first month tests plumbing; it does not establish a reliable trading edge.
- Produce a weekly Rori report: data freshness, positions, net P&L in PLN, baseline comparison, drawdown, tokens, actual API cost and unresolved issues.

**Gate:** no unexplained reconciliation differences, duplicate fills or stale-data actions; report limitations rather than turn a small sample into a profit probability.

### 4. Decide whether real execution is justified

Review holdout and paper results against criteria fixed in Step 1: net comparison with the baseline, acceptable drawdown, sufficient observations and reliable system operation. No automatic promotion to live trading.

If the evidence is weak, continue paper testing or retain the simple investing baseline. If considering a live pilot, first establish the owner's financial horizon and affordable loss, verify the actual broker's account permissions and fees, and implement an authority-enforcing order gateway with exact-action approvals, limits, revocation and receipts. Current broker adapters cannot execute orders. The illustrative 1,000–5,000 zł is capital at risk, separate from tools; no expected return is assumed.

## Agent responsibilities

| Role | Responsibility | Boundary |
|---|---|---|
| Rori coordinator | Freeze work context, route jobs, collect review and cost | No authority to approve trades |
| Deterministic evaluation code | Calculate indicators, signals, fills, fees and metrics | No LLM inference for arithmetic or fabricated missing prices |
| Research specialist | Check sources, explain assumptions, inspect news relevance | Research recommendations only |
| Independent critic | Challenge data quality, bias, downside and conclusions | A critic acceptance is not user authorization to invest |
| Owner | Approve budget, rules, broker connection and any later execution authority | No spending or live promotion implied by this proposal |

Heavy model modes are exceptions for a difficult, bounded review. Routine refreshes and indicator calculations do not need an LLM call. Reduce repeated context to saved record references and summaries, while retaining full evidence for inspection.

## What already works and what remains

Already implemented: saved research cards, daily-data refresh, eleven descriptive observations, strategy-specific agent configuration, durable research submission and reviewed results when working provider credentials are available.

Still missing for this plan: deep history ingestion, a backtest engine, a paper execution ledger, calibrated strategy performance, executable broker integration and durable trading authority. The current adapter retrieves **60 daily bars**, sufficient for current observations but not a credible multi-year strategy evaluation. No live execution readiness is claimed.

## Source links

- [NBP: dated USD/PLN reference rate](https://api.nbp.pl/api/exchangerates/rates/a/usd/2026-10-09/?format=json).
- [Twelve Data: entry tiers, trial coverage and history limits](https://support.twelvedata.com/en/articles/5335783-trial).
- [Twelve Data: personal versus commercial display rights](https://support.twelvedata.com/en/articles/5332349-commercial-and-personal-usage).
- [OpenAI: official API pricing](https://developers.openai.com/api/docs/pricing).
- [Fidelity: simple moving averages, lag and crossings](https://www.fidelity.com/learning-center/trading-investing/technical-analysis/technical-indicator-guide/sma).
- [Investor.gov: index-fund costs and risks](https://www.investor.gov/introduction-investing/investing-basics/investment-products/mutual-funds-and-exchange-traded-4).

Prices and permissions should be rechecked at checkout. Estimates are assumptions for an engineering research pilot, not a personal financial assessment or a promise of profit.
