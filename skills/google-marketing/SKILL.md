---
name: google-marketing
description: "Operate GA4, Search Console, Google Ads, Tag Manager (BigQuery, MCP, Consent Mode v2), and AI search/GEO audits."
---

# Google Marketing & Analytics

Operate **GA4**, **Search Console**, **Google Ads**, and **GTM** read-only first with spend safety, raw **BigQuery** exports, and **GDPR**/**CNIL** defaults.

Install relevant upstream `google/skills` project-scoped via [vendor-skills](../agent-harnesses/references/vendor-skills.md), and skip GUI scripting for **Looker Studio** (publish **BigQuery** SQL views) and **Google Business Profile** (update manually).

## Auth, MCP & export bounds

- **Project-scoped MCP**: Register official [google-analytics-mcp](https://github.com/googleanalytics/google-analytics-mcp) (`uvx --from analytics-mcp==<version> analytics-mcp`) and [google-ads-mcp](https://github.com/googleads/google-ads-mcp) (`fnox exec --non-interactive --only GOOGLE_ADS_DEVELOPER_TOKEN,GOOGLE_ADS_LOGIN_CUSTOMER_ID -- uvx --from google-ads-mcp==<version> google-ads-mcp`) project-scoped per [mcp-setup](../agent-harnesses/references/mcp-setup.md) and [fnox](../mise/references/fnox.md), never passing tokens on argv, in logs, or in Git.
- **Isolated credentials**: Request non-GCP OAuth scopes (`analytics.readonly`, `adwords`, `webmasters.readonly`) outside `~/.config/gcloud` (never hardcode `GOOGLE_APPLICATION_CREDENTIALS`).
- **BigQuery bounds**: Export daily **GA4** (`analytics_<property_id>.events_*`) and **GSC** (`searchdata_site_impression`) tables to a regional EU dataset to avoid sampling, pruning `_TABLE_SUFFIX`/`data_date` with dry runs and `--maximum_bytes_billed` per [bigquery](../gcloud/references/bigquery.md).

## GA4, Search Console & Consent Mode v2

- **GA4 APIs & IDs**: Distinguish Data API (reports/funnels) from Admin API (properties/conversions), pass numeric **Property ID** (never frontend `G-...` **Measurement ID**), and filter internal traffic and bots.
- **Search Console**: Prefer Search Console API, BigQuery Bulk Data Export, or official MCP over unvetted wrappers, comparing brand vs non-brand clicks, impressions, CTR, position, sitemaps, and **Core Web Vitals** ([web-frontend](../web-frontend/SKILL.md)) across identical windows.
- **GTM & EU/CNIL consent**: Skip **GTM** on simple static sites (deploy digest-pinned Server-Side GTM on Cloud Run behind LB/Cloud Armor only for first-party scrubbing), default `ad_storage`, `analytics_storage`, `ad_user_data`, and `ad_personalization` to `"denied"` before Google tags load, use **Basic** mode for strict zero-ping compliance (or **Advanced** only after legal review per [Consent Mode v2](https://developers.google.com/tag-platform/security/guides/consent)), strip PII from URLs/titles/`utm_*`/dataLayer, enforce nonce CSP, and require approval before publishing **GTM** containers.

## Google Ads & spend safety

- **Bounded GAQL & sandbox tests**: Start read-only with GAQL `search_stream` bounded by date range (`WHERE segments.date DURING LAST_30_DAYS`) and `LIMIT`, test writes in a sandbox with `validate_only = true`, create new campaigns `PAUSED`, and require explicit approval before enabling campaigns or changing budgets, bids, targeting, negative keywords, or assets.
- **Economics**: Divide `cost_micros` by `1_000_000` with explicit currency (never sum across billing currencies), align UTMs/Enhanced Conversions with Consent Mode v2, and verify ROAS/CAC/lift per [mlops/analytics](../mlops/references/analytics.md) and exact decimals per [finops](../estimate/references/finops.md).

## Gotchas

- **Export lag & retention**: GA4 daily and GSC bulk tables lag 1 to 2 days (exclude trailing incomplete days), confirm GDPR retention/consent before user-level BigQuery joins, and keep client exports outside Git.
- **Double-firing & silent Ads edits**: Verify GA4 does not double-fire from both hardcoded `gtag.js` and GTM, verify `customer_id`/`login_customer_id` (sandbox vs prod), and audit Google Ads auto-applied recommendations.

## Task guides

<!-- guides:start -->

- [ai-seo](references/ai-seo.md): Audit and improve AI search visibility (GEO/AEO), crawler access, extractable answer blocks, and fact consistency.

<!-- guides:end -->

## Documentation

- [gcloud/bigquery](../gcloud/references/bigquery.md)
- [gcloud](../gcloud/SKILL.md)
- [mlops/analytics](../mlops/references/analytics.md)
- [estimate/finops](../estimate/references/finops.md)
- [web-frontend](../web-frontend/SKILL.md)
