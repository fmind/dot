---
name: ads
description: "Audit and run Google Ads via GAQL and official MCP with validate_only, sandbox tests, and spend approvals."
---

# Google Ads

Audit paid acquisition, query **GAQL** reports, and prepare changes safely without accidental ad spend or credential leaks.

## Setup & Project-Scoped MCP

- Register [google-ads-mcp](https://github.com/googleads/google-ads-mcp) project-scoped per [mcp-setup](../../agent-harnesses/references/mcp-setup.md) using local `stdio` and isolated `adwords` credentials outside `~/.config/gcloud`.
- Inject `GOOGLE_ADS_DEVELOPER_TOKEN` and `GOOGLE_ADS_LOGIN_CUSTOMER_ID` via `fnox exec --only` ([fnox](../../mise/references/fnox.md)), never on argv, in chat logs, or in Git.
- Start with read-only **GAQL** `search_stream` queries bounded by explicit date range (for example `WHERE segments.date DURING LAST_30_DAYS`) and `LIMIT`.

```json
{
  "mcpServers": {
    "google-ads": {
      "command": "fnox",
      "args": [
        "exec",
        "--non-interactive",
        "--only",
        "GOOGLE_ADS_DEVELOPER_TOKEN,GOOGLE_ADS_LOGIN_CUSTOMER_ID",
        "--",
        "uvx",
        "--from",
        "google-ads-mcp==<version>",
        "google-ads-mcp"
      ]
    }
  }
}
```

## Safe Mutation & Economics

- Test writes in a sandbox with `validate_only = true` first, presenting account ID, campaign ID, old/new values, and spend impact.
- Obtain owner approval before enabling campaigns, raising budgets, changing bids or negative keywords, or uploading assets, creating new campaigns `PAUSED` by default.
- Divide `cost_micros` by `1_000_000` with explicit currency, align UTMs and **Enhanced Conversions** with **Consent Mode v2** per [analytics-gsc](analytics-gsc.md#tag-manager--consent-mode-v2-eu--cnil).
- Evaluate ROAS, CAC, and lift per [mlops/analytics](../../mlops/references/analytics.md) and exact decimals per [finops](../../estimate/references/finops.md).

## Gotchas

- **Multi-currency `cost_micros`**: Never sum `cost_micros` across accounts using different billing currencies.
- **Auto-applied recommendations**: Audit account settings so automated recommendations cannot silently alter bids, keywords, or budgets.
- **Sandbox vs production IDs**: Verify `customer_id` and `login_customer_id` before every query or mutation proposal.
