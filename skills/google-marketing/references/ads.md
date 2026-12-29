---
name: ads
description: "Audit and run Google Ads via GAQL and official MCP with validate_only, sandbox tests, and spend approvals."
---

# Google Ads

Audit paid acquisition, query **GAQL** reports, and prepare changes safely without risking accidental ad spend or credential leaks.

## Setup & Project-Scoped MCP

- Register `googleads/google-ads-mcp` project-scoped per [mcp-setup](../../agent-harnesses/references/mcp-setup.md), using local `stdio` with isolated `adwords` credentials outside `~/.config/gcloud`.
- Inject `GOOGLE_ADS_DEVELOPER_TOKEN` and `GOOGLE_ADS_LOGIN_CUSTOMER_ID` via `dot secret`, never on argv, in chat logs, or in Git.
- Start with read-only **GAQL** queries (`search_stream`) scoped to explicit date ranges and `LIMIT` bounds.

```json
{
  "mcpServers": {
    "google-ads": {
      "command": "dot",
      "args": [
        "secret",
        "exec",
        "GOOGLE_ADS_DEVELOPER_TOKEN",
        "GOOGLE_ADS_LOGIN_CUSTOMER_ID",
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

```sql
-- Top campaign spend and conversions (read-only GAQL, bounded date window):
SELECT
  campaign.id,
  campaign.name,
  campaign.status,
  metrics.impressions,
  metrics.clicks,
  metrics.cost_micros,
  metrics.conversions
FROM campaign
WHERE segments.date DURING LAST_30_DAYS
ORDER BY metrics.cost_micros DESC
LIMIT 25
```

## Safe Mutation Workflow

### 1. Validate offline or on sandbox accounts

- Run every write request against a test/sandbox account first and set `validate_only = true` before proposing a live change.
- Prepare a concise diff showing affected account ID, campaign ID, previous value, new value, and daily/monthly spend impact.

### 2. Gate every spend or targeting mutation

- Obtain explicit owner approval before creating or enabling campaigns, raising budgets, changing bidding strategies, modifying negative keywords, or uploading assets.
- Create new campaigns `PAUSED` by default until tracking, landing pages, and budgets pass verification.

## Measurement & Unit Economics

- Convert `cost_micros` by dividing by `1_000_000` and state currency explicitly.
- Enforce consistent UTM parameters (`utm_source`, `utm_medium`, `utm_campaign`) and pair **Enhanced Conversions** or offline CRM conversion imports with **Consent Mode v2** per [analytics-gsc](analytics-gsc.md#tag-manager--consent-mode-v2-eu--cnil).
- Judge ROAS, CAC, and experiment lift with confidence intervals and holdouts per [mlops/analytics](../../mlops/references/analytics.md) and exact decimal math per [finops](../../estimate/references/finops.md).

## Gotchas

- **Currency and micro-units**: Never mix `cost_micros` across accounts using different billing currencies.
- **Auto-applied recommendations**: Audit account settings to ensure automated recommendations cannot silently alter bids, keywords, or budgets.
- **Separate sandbox from production IDs**: Verify `customer_id` and `login_customer_id` before every query or mutation proposal.

## Documentation

- [google-ads-mcp](https://github.com/googleads/google-ads-mcp)
- [Google Ads API](https://developers.google.com/google-ads/api/docs/start)
- [analytics-gsc](analytics-gsc.md)
- [finops](../../estimate/references/finops.md)
