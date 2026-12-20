# Surface, Accessibility, Security, and Browser Baselines

Apply these floors to every web UI built with [web-frontend](../SKILL.md).

## Security, SEO, and Accessibility Floors

- **Security**: Block DOM XSS (`innerHTML`, `dangerouslySetInnerHTML`, `document.write`, `javascript:`), and ship nonce or hash `CSP`, `nosniff`, `frame-ancestors`, `Referrer-Policy`, `HttpOnly`/`Secure`/`SameSite` cookies, and `SRI`.
- **SEO and HTTP**: Public pages set `<title>`, `description`, `canonical`, `robots.txt`, and `sitemap.xml`. Private routes send `noindex` plus `Cache-Control: private, no-store` (gate Lighthouse SEO `>= 95` on public routes only), and never return soft-`200` errors.
- **A11y and forms**: Set `<meta name="color-scheme">`, honor `prefers-reduced-motion`, enforce `>= 24x24px` targets plus `:focus-visible` (`>= 44x44px` skip links), and preserve user input on error without leaking stack traces.

## Copy, Numbers, and Browser Baselines

- **Copy and numbers**: Use action verbs on buttons ("Save changes", not "Submit"), right-aligned `tabular-nums`, semantic delta colors, and dashes for missing values instead of `0`.
- **Browser baselines**: Check MDN (else Baseline Widely available plus `@supports`). CSS nesting and Popover are Widely available, Invoker Commands and `<dialog closedby>` (Safari 27.3+) are Baseline Newly available (keep an Esc and close-button fallback when targeting Widely available browsers or older Safari), and Tailwind v4 requires Chrome >= 111, Safari >= 16.4, and Firefox >= 128.
- **Pin `modern-web-guidance`**: Replace `@latest` in retrieved docs and upgrade all three commands together.
