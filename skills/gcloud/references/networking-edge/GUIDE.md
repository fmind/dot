---
name: networking-edge
description: "Front private Cloud Run with Global External Load Balancer, managed TLS, Cloud Armor WAF, IAP, Cloud DNS, and VPC egress."
---

# GCP Networking, Edge & Cloud Armor

Front Cloud Run with a Global External Application Load Balancer using [edge-lb.tf](templates/edge-lb.tf) plus [cloud-run](../cloud-run/GUIDE.md), [web-security](../../../engineering/references/web-security.md), and [threat-model](../../../code-security/references/threat-model.md).

## Operational Rules

- **LB-only ingress**: Set `internal-and-cloud-load-balancing` when fronted by `edge-lb.tf`.
- Direct `*.run.app` probes return `404` from public CI runners, so probe over the LB or an internal runner instead.
- **Close WAF bypasses**: Never leave direct `*.run.app` public ingress open beside **Cloud Armor**, because attackers bypass WAF and rate limits on the default hostname.
- **DNS records**: Point `A` records to the global IP via **Cloud DNS** or **Cloudflare** per [cloudflare](../../../cloud-ops/references/cloud-data.md#cloudflare).
- **IAP vs public behind WAF**: Enable **IAP** (`enable_iap = true`) for internal browser apps (`roles/iap.httpsResourceAccessor`).
- Grant `roles/run.invoker` to `allUsers` only behind Cloud Armor and LB-only ingress.
- **CDN and private egress**: Limit **Cloud CDN** to public static assets, and use Direct VPC Egress for private DBs and APIs.
- **Regulated perimeters**: Add VPC Service Controls and Binary Authorization on regulated client projects.
- **Alert on WAF spikes**: Review `log_config` 403/429 spikes before loosening Cloud Armor rules.

## Gotchas

- **Certificate provisioning delay**: Google-managed SSL certificates stay pending until public DNS resolves cleanly to the global IP.
- **Skip idle NAT gateways**: Route private Google APIs through Private Google Access instead of paying idle NAT egress charges.
- **Preview WAF rules first**: Roll out strict **Cloud Armor** rules with `preview = true` to catch false positives before blocking traffic.
