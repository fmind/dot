---
name: google-marketing
description: "Operate GA4, Search Console, Google Ads, and Tag Manager with BigQuery, MCP, and Consent Mode v2."
---

# Google Marketing & Analytics

Operate **GA4**, **Search Console**, **Google Ads**, and **GTM** with spend safety, raw **BigQuery** exports, and **GDPR**/**CNIL** defaults.

## Defaults & Boundaries

- Start read-only and bound every query by date window, row limit, and `maximum_bytes_billed` per [bigquery](../gcloud/references/bigquery.md).
- Require explicit approval before any **Google Ads** budget, bid, targeting, or campaign mutation, or any **GTM** container publish.
- Enforce **Consent Mode v2** and keep personal data out of URLs, page titles, and event parameters.
- Register official MCP servers strictly project-scoped per [mcp-setup](../agent-harnesses/references/mcp-setup.md), injecting secrets via `dot secret` instead of argv, logs, or Git.
- Request non-GCP OAuth scopes (`analytics.readonly`, `adwords`, `webmasters.readonly`) into isolated credentials outside `~/.config/gcloud`.
- Skip GUI scripting for **Looker Studio** and **Google Business Profile**: publish **BigQuery** SQL views for dashboards and update profiles manually.
- Upstream `google/skills` groups `ads` and `analytics` install project-scoped via [managed-mcp](../gcloud/references/managed-mcp.md#vendor-skills-catalog).

## Task guides

<!-- guides:start -->

- [ads](references/ads.md): Audit and run Google Ads via GAQL and official MCP with validate_only, sandbox tests, and spend approvals.
- [analytics-gsc](references/analytics-gsc.md): Query GA4 and Search Console via MCP, APIs, BigQuery exports, GTM, and Consent Mode v2.

<!-- guides:end -->

## Documentation

- [gcloud/bigquery](../gcloud/references/bigquery.md)
- [gcloud/managed-mcp](../gcloud/references/managed-mcp.md)
- [mlops/analytics](../mlops/references/analytics.md)
- [estimate/finops](../estimate/references/finops.md)
- [web-frontend](../web-frontend/SKILL.md)
