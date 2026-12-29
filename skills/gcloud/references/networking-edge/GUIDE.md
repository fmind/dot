---
name: networking-edge
description: "Front private Cloud Run with Global External Load Balancer, managed TLS, Cloud Armor WAF, IAP, Cloud DNS, and VPC egress."
---

# GCP Networking, Edge & Cloud Armor

Expose Cloud Run safely behind a Global External Application Load Balancer with managed TLS, **Cloud Armor** WAF rules, strict ingress isolation, and **Direct VPC Egress**.

Pair with [edge-lb.tf](templates/edge-lb.tf), [cloud-run](../cloud-run/GUIDE.md), [web-security](../../../engineering/references/web-security.md), and [threat-model](../../../code-security/references/threat-model.md).

## Workflow

### 1. Restrict Cloud Run ingress to the load balancer

- Set Cloud Run ingress to `internal-and-cloud-load-balancing` when fronted by a Global External Application Load Balancer (`EXTERNAL_MANAGED`) and Serverless NEG.
- Note that LB-only ingress blocks direct `*.run.app` candidate probes from public CI runners (`404`), so probe via the LB or internal network instead of [probe-candidate.sh](../cloud-run/templates/probe-candidate.sh).
- Never leave direct `*.run.app` public ingress open beside **Cloud Armor**, because attackers can bypass WAF and rate limits by hitting the default hostname.

### 2. Terminate managed TLS and redirect HTTP

- Provision a static global IP (`google_compute_global_address`), a Google-managed TLS certificate (`google_compute_managed_ssl_certificate`), and an SSL policy enforcing `TLS_1_2` minimum (`MODERN` profile).
- Add an HTTP-to-HTTPS redirect URL map so plaintext requests upgrade immediately with `301`.
- Point DNS `A` records via **Cloud DNS** or **Cloudflare** per [cf](../../../cloud-ops/references/cf.md).

### 3. Attach Cloud Armor WAF and rate limits

- Attach `google_compute_security_policy` to the backend service with OWASP preconfigured WAF rules (`sqli`, `xss`) and per-IP rate limiting (`throttle` or `rate_based_ban`).
- Enable backend request logging (`log_config { enable = true }`) and alert on sustained 403/429 spikes before loosening rules.

### 4. Apply Zero-Trust, IAP, CDN, and VPC egress

- Enable **IAP** (`enable_iap = true`) for internal browser apps, granting `roles/iap.httpsResourceAccessor` narrowly.
- Otherwise, grant `roles/run.invoker` to `allUsers` only behind Cloud Armor and `internal-and-cloud-load-balancing`.
- Enable **Cloud CDN** strictly for public cacheable static assets, never for authenticated or personalized responses.
- Connect Cloud Run to private databases and internal APIs via **Direct VPC Egress** (`--vpc-egress=private-ranges-only` or `all-traffic`).
- Add **VPC Service Controls** perimeters and **Binary Authorization** admission checks on regulated client projects.

## Gotchas

- **Certificate provisioning delay**: Google-managed SSL certificates remain pending until public DNS resolves cleanly to the global IP.
- **Avoid unnecessary NAT gateways**: Route private Google APIs through Private Google Access instead of paying idle NAT egress charges.
- **Preview WAF rules first**: Roll out strict **Cloud Armor** rules in `preview = true` mode to catch false positives before blocking traffic.

## Documentation

- [edge-lb.tf](templates/edge-lb.tf)
- [Cloud Run with external LB](https://docs.cloud.google.com/load-balancing/docs/https/setting-up-https-serverless)
- [Cloud Armor WAF rules](https://docs.cloud.google.com/armor/docs/waf-rules)
- [Direct VPC Egress](https://docs.cloud.google.com/run/docs/configuring/vpc-direct-vpc)
