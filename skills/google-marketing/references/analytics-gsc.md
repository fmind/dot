---
name: analytics-gsc
description: "Query GA4 and Search Console via MCP, APIs, BigQuery exports, GTM, and Consent Mode v2."
---

# Google Analytics 4 & Search Console

Measure acquisition, conversions, and organic search using official read-only MCP access, bounded APIs, and unsampled **BigQuery** exports.

## Google Analytics 4 (GA4)

- Distinguish the **Data API** (reports, funnels, realtime) from the **Admin API** (properties, conversions, streams).
- Pass the numeric **Property ID** to APIs and MCP tools, never the `G-...` **Measurement ID** used in frontend tags, and bound queries and API quotas.
- Register [google-analytics-mcp](https://github.com/googleanalytics/google-analytics-mcp) project-scoped per [mcp-setup](../../agent-harnesses/references/mcp-setup.md) read-only (check its README and `--help` for invocation and any approved write flag).
- Use isolated ADC holding `analytics.readonly` outside `~/.config/gcloud` (never hardcode `GOOGLE_APPLICATION_CREDENTIALS`), and filter internal traffic and bots.

```json
{
  "mcpServers": {
    "google-analytics": {
      "command": "uvx",
      "args": ["--from", "analytics-mcp==<version>", "analytics-mcp"]
    }
  }
}
```

## Google Search Console & BigQuery Exports

- Prefer the Search Console API, **BigQuery** Bulk Data Export, or an official Google MCP server (verify availability live) over unvetted third-party wrappers.
- Track clicks, impressions, CTR, position, sitemaps, and **Core Web Vitals** per [web-frontend](../../web-frontend/SKILL.md) across identical brand vs non-brand windows.
- Export daily **GA4** (`analytics_<property_id>.events_*`) and **GSC** (`searchdata_site_impression`) tables to a regional EU **BigQuery** dataset to avoid sampling.
- Dry-run first, prune `_TABLE_SUFFIX` or `data_date`, cap `--maximum_bytes_billed` per [bigquery](../../gcloud/references/bigquery.md), and publish curated SQL views for **Looker Studio**.

## Tag Manager & Consent Mode v2 (EU / CNIL)

- Skip **GTM** on simple static sites. Deploy digest-pinned **Server-Side GTM** on **Cloud Run** behind Load Balancer and Cloud Armor only for first-party scrubbing.
- Default `ad_storage`, `analytics_storage`, `ad_user_data`, and `ad_personalization` to `"denied"` before loading Google tags.
- Use **Basic** mode for strict zero-ping compliance or **Advanced** mode only after legal review ([Consent Mode v2](https://developers.google.com/tag-platform/security/guides/consent)).
- Strip PII from URLs, page titles, `utm_*`, and dataLayer events, enforce nonce **CSP** per [web-frontend](../../web-frontend/SKILL.md), and require approval before publishing **GTM** containers.

## Gotchas

- **Client exports out of Git**: Store CSV, JSON, and report snapshots in approved customer workspaces or scratch paths outside public repos.
- **No silent double-firing**: Confirm **GA4** page views are not emitted both by hardcoded `gtag.js` and by **GTM**.
- **Account for export lag**: **GA4** daily tables and **GSC** bulk exports lag by 1 to 2 days, so exclude incomplete trailing days from trends.
- **Honor GDPR deletion requests**: Confirm retention windows and consent signals before building user-level joins in **BigQuery**.
