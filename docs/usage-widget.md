# Tokens, budgets and Alien capacity

The **Command Center → Tokens, budgets & Alien capacity** widget maps the active organization’s provider connections, API consumption, spending headroom and Alien sessions onto the main board.

## Show or hide the widget

Use **Show widget** in its header. The preference is saved in this browser, separately for each user and organization. It also updates other open tabs on the same origin. If browser storage is unavailable, a warning explains that the preference lasts only on this page.

Hiding the widget cancels its browser requests and stops its polling. It does not pause workers, revoke credentials, disable providers, change budgets or stop other dashboard polling. Those controls remain in **Alien Agents**, **Provider Vault** and **Costs**.

The four summary cards remain visible. Expand **Provider connections & usage** or **View worker capacity** for individual records. Recent heartbeat counts are observations, not a claim that those workers are executing.

## Understand the numbers

| Field | Meaning | Scope |
| --- | --- | --- |
| Recorded API tokens | Saved input and output token counts from model attempts | Active organization, rolling 30 days |
| Priced API cost | Saved usage priced with the recorded attempt rates | Active organization, rolling 30 days; estimate, not an invoice |
| Conservative estimate | Additional estimated cost for routes without verified rates | Separate from priced cost |
| Daily / monthly budget remaining | Configured spending cap minus recorded cost and active reservations; never below zero | Whole organization, UTC windows |
| No limit set | Rori has no configured cap for that window | Does not imply unlimited provider credits |
| Provider connections | Non-secret credential configuration and the last credential test | A dated test is not live connectivity or balance verification |
| Observed CLI tokens | Counts a signed-in runtime actually reported | Worker lifetime, possibly across multiple projects |
| Task admissions left | Worker maximum task admissions minus tasks already started | Worker execution policy; not token balance |
| Quota wait | A worker reported account backpressure | Reset timing is shown only if reported |
| Heartbeat stale | Last heartbeat is older than 90 seconds or invalid | Never presented as a live working agent |

API and Alien session tokens are shown separately and are never added together. Missing usage stays **Not reported**; unreported usage is not zero. Subscription costs and remaining ChatGPT, Claude or Gemini allowances are not inferred from a subscription name, model or task limit.

The project selector scopes the **Alien sessions** list through each agent’s assigned projects. Worker counters remain worker-wide. The API and budget cards remain explicitly organization-wide. Project-attributed API usage is still available in the separate project token table below the widget.

## Check provider allowance

For enabled APINex accounts, click **Check APINex allowance**. This uses the existing authenticated account endpoint through Rori’s server-side proxy, without exposing your API key to the browser. It does not run a model. The widget displays the provider’s reported wallet, free tokens remaining and subscription tokens remaining, with a check timestamp. Absent fields stay **Not reported**, including when other fields are available. A reported zero is displayed as zero.

The widget never enables APINex automatically and never purchases credits. Other providers’ account balances remain unreported here. Use the Provider Vault’s setup links to check their own account dashboards. Provider credits cannot be transferred or treated as one shared token pool.

## Freshness and errors

Saved usage and worker records refresh independently every 30 seconds while the tab is visible. **Refresh usage** requests both immediately. Hidden tabs skip periodic refreshes; disabling the widget stops its requests. Allowance checks happen only when clicked.

Each successful source has its own timestamp. Failed refreshes retain the last successful values with an explicit stale/unavailable warning; they do not turn into zero usage or a healthy status. API usage and worker availability can fail independently.

A task marked **running** is a saved task state. Only its report, tests and explicit review establish completion. A fresh heartbeat alone does not prove progress.

See [API usage guidance](/docs/api-selection-and-usage), [session workers](/docs/subscription-workers), [Alien Agents](/docs/alien-agents) and [APINex](/docs/apinex).
