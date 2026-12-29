---
name: google-marketing
description: "Operate GA4, Search Console, Google Ads, and Tag Manager with BigQuery, MCP, and Consent Mode v2."
---

# Google Marketing & Analytics

Operate **Google Analytics 4**, **Google Search Console**, **Google Ads**, and **Google Tag Manager** for freelance sites and client audits.

Enforce strict spend safety, **BigQuery** raw exports, and **GDPR**/**CNIL** privacy defaults.

## Defaults & Boundaries

- Start read-only and bound every query by date window, row limit, and `maximum_bytes_billed` per [bigquery](../gcloud/references/bigquery.md).
- Require explicit owner approval before any **Google Ads** budget, bid, targeting, or campaign mutation, or any **GTM** container publish.
- Enforce **Consent Mode v2** and keep personal data out of URLs, page titles, and event parameters.
- Register official **GA4** and **Google Ads** MCP servers strictly project-scoped per [mcp-setup](../agent-harnesses/references/mcp-setup.md), keeping secrets in `dot secret` and never in argv, logs, or Git.
- Request non-GCP OAuth scopes (`analytics.readonly`, `adwords`, `webmasters.readonly`) into isolated credentials outside `~/.config/gcloud` so `dot login gcp` stays clean.
- Skip GUI scripting for **Looker Studio** and **Google Business Profile**: publish versioned **BigQuery** SQL views for dashboards and handle rare profile updates manually.
- Pair with [mlops/analytics](../mlops/references/analytics.md) for causal rigor and [bigquery](../gcloud/references/bigquery.md) for **Google Trends** and billing-bounded SQL.

## Task guides

<!-- guides:start -->

- [ads](references/ads.md): Audit and run Google Ads via GAQL and official MCP with validate_only, sandbox tests, and spend approvals.
- [analytics-gsc](references/analytics-gsc.md): Query GA4 and Search Console via MCP, APIs, BigQuery exports, GTM, and Consent Mode v2.

<!-- guides:end -->

## Official Skills & MCP

- Upstream `google/skills` groups `ads` and `analytics` install project-scoped via [google-developer](../gcloud/references/google-developer.md).
- Official MCP servers: [google-analytics-mcp](https://github.com/googleanalytics/google-analytics-mcp) and [google-ads-mcp](https://github.com/googleads/google-ads-mcp).

## Documentation

- [Google Analytics Data API](https://developers.google.com/analytics/devguides/reporting/data/v1)
- [Google Search Console API](https://developers.google.com/webmaster-tools)
- [Google Ads API](https://developers.google.com/google-ads/api/docs/start)
- [Consent Mode v2](https://developers.google.com/tag-platform/security/guides/consent)
