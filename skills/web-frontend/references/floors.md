# Surface, Accessibility, Security, and Browser Baselines

Apply these floors to every web UI built with [web-frontend](../SKILL.md).

## Design Tokens and Modern Web Guidance

- **Export tokens**: Lint `~/.agents/DESIGN.md` or export CSS tokens before building custom themes.
- **Pin guidance tool**: Pin `modern-web-guidance` instead of `@latest` and upgrade all three commands together.

```bash
npx --yes @google/design.md@<version> lint ~/.agents/DESIGN.md
npx --yes @google/design.md@<version> export --format css-vars ~/.agents/DESIGN.md
DISABLE_TELEMETRY=1 npx --yes modern-web-guidance@<version> search "<topic>"
DISABLE_TELEMETRY=1 npx --yes modern-web-guidance@<version> retrieve "<id>[,<id>]"
DISABLE_TELEMETRY=1 npx --yes modern-web-guidance@<version> legacy-scan "<path>"
```

## Security, SEO, and Accessibility Floors

- **Security**: Block DOM XSS (`innerHTML`, `dangerouslySetInnerHTML`, `document.write`, `javascript:`).
- Ship nonce or hash `CSP`, `nosniff`, `frame-ancestors`, `Referrer-Policy`, `HttpOnly`, `Secure`, `SameSite` cookies, and `SRI`.
- **Public SEO**: Set `<title>`, `description`, `canonical`, `robots.txt`, and `sitemap.xml`, gating Lighthouse SEO `>= 95` on public routes only.
- **Structured data (JSON-LD)**: Emit `<script type="application/ld+json">` (`Person`, `Organization`, `Article`, or `FAQPage`) matching visible page copy on public routes.
- Attach the per-request CSP nonce when strict script policies apply.
- **Private HTTP hygiene**: Send `noindex` plus `Cache-Control: private, no-store` on private routes, and never return soft-`200` errors.
- **A11y and forms**: Set `<meta name="color-scheme">`, honor `prefers-reduced-motion`, and enforce `>= 24x24px` targets plus `:focus-visible` (`>= 44x44px` skip links).
- Preserve user input on error without leaking stack traces.

## Copy, Numbers, and Browser Baselines

- **Copy and numbers**: Use action verbs on buttons ("Save changes", not "Submit"), right-aligned `tabular-nums`, semantic delta colors, and dashes for missing values instead of `0`.
- **Baseline checks**: Check MDN before adopting newer features, using Baseline Widely available plus `@supports` as the safe fallback.
- **Feature status**: CSS nesting and Popover are Widely available, while Invoker Commands and `<dialog closedby>` are Newly available and need an Esc and close-button fallback for older browsers.
- **Tailwind v4 floor**: Target modern evergreen browsers supporting Tailwind v4 Baseline features.
