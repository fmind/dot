# Surface, Accessibility, Security, and Browser Baselines

Apply these floors to every web UI built with [web-frontend](../SKILL.md).

## Security, SEO, and Accessibility Floors

- **Security**: Block DOM XSS (`innerHTML`, `dangerouslySetInnerHTML`, `document.write`, `javascript:`), and ship nonce or hash `CSP`, `nosniff`, `frame-ancestors`, `Referrer-Policy`, `HttpOnly`, `Secure`, `SameSite` cookies, and `SRI`.
- **Public SEO**: Set `<title>`, `description`, `canonical`, `robots.txt`, and `sitemap.xml`, gating Lighthouse SEO `>= 95` on public routes only.
- **Private HTTP hygiene**: Send `noindex` plus `Cache-Control: private, no-store` on private routes, and never return soft-`200` errors.
- **A11y and forms**: Set `<meta name="color-scheme">`, honor `prefers-reduced-motion`, enforce `>= 24x24px` targets plus `:focus-visible` (`>= 44x44px` skip links), and preserve user input on error without leaking stack traces.

## Copy, Numbers, and Browser Baselines

- **Copy and numbers**: Use action verbs on buttons ("Save changes", not "Submit"), right-aligned `tabular-nums`, semantic delta colors, and dashes for missing values instead of `0`.
- **Baseline checks**: Check MDN before adopting newer features, using Baseline Widely available plus `@supports` as the safe fallback.
- **Feature status**: CSS nesting and Popover are Widely available, while Invoker Commands and `<dialog closedby>` are Newly available and need an Esc and close-button fallback for older browsers.
- **Tailwind v4 floor**: Target modern evergreen browsers supporting Tailwind v4 Baseline features.
