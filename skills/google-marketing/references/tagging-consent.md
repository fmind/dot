---
name: tagging-consent
description: "Configure Google Tag Manager, Server-Side GTM on Cloud Run, Consent Mode v2, and CNIL/GDPR PII hygiene."
---

# Tag Manager, Server-Side GTM & Consent Mode v2

Keep tracking minimal, auditable, and compliant with **GDPR** and **CNIL** rules across client sites and **Cloud Run** deployments.

## Choose the Lightest Stack

- **Simple static site**: Skip **Google Tag Manager** when **Search Console** plus minimal privacy-friendly analytics cover the need.
- **Multi-channel acquisition**: Adopt **GTM** when coordinating **GA4**, **Google Ads** conversions, and a Consent Management Platform (**CMP**).
- **Server-side tagging**: Deploy **Server-Side GTM** on **Cloud Run** only when first-party control, strict payload scrubbing, or reduced client-side JS justifies running containers per [cloud-run](../../gcloud/references/cloud-run/GUIDE.md).

## Consent Mode v2 (EU / CNIL Baseline)

- Initialize default consent state as `denied` before loading any **Google** tag: `ad_storage`, `analytics_storage`, `ad_user_data`, and `ad_personalization`.
- Choose **Basic** mode (tags stay blocked until consent) when strict zero-ping-before-consent compliance is required.
- Use **Advanced** mode (cookieless pings before consent) only after legal review confirms alignment with client **CNIL**/**GDPR** policy.
- Verify consent transitions (`default` -> `update`) in browser devtools and **Tag Assistant** before approving container publication.

## PII Firewall & Change Safety

- Strip emails, names, phone numbers, postal addresses, and raw customer IDs from URL query strings, page titles, custom dimensions, and dataLayer events.
- Enforce strict **CSP** directives alongside nonce-based scripts per [web-frontend/floors](../../web-frontend/references/floors.md).
- Keep **GTM** changes in draft workspaces, review trigger scope and tag diff, record version notes, and require explicit owner approval before publishing.

## Server-Side GTM on Cloud Run

- Run tagging and preview servers from official **GTM** container images pinned by digest, behind a **Load Balancer** with custom first-party subdomain and **Cloud Armor** per [networking-edge](../../gcloud/references/networking-edge/GUIDE.md).
- Keep `minScale` sized to traffic SLOs (start at `0` for low-volume tests, raise if cold starts drop events) and cap `maxScale` and billing budgets per [finops](../../proposal/references/finops.md).

## Gotchas

- **No silent double-firing**: Confirm **GA4** page views are not emitted both by a hardcoded `gtag.js` snippet and by a **GTM** tag.
- **Preserve attribution safely**: Never append PII to `utm_*` parameters or redirect URLs.
- **Separate staging and prod containers**: Never test experimental triggers directly inside a live client container workspace.

## Documentation

- [Consent Mode v2](https://developers.google.com/tag-platform/security/guides/consent)
- [Google Tag Manager](https://developers.google.com/tag-platform/tag-manager)
- [cloud-run](../../gcloud/references/cloud-run/GUIDE.md)
- [networking-edge](../../gcloud/references/networking-edge/GUIDE.md)
