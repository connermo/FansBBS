# Security review, October 31, 2026

[简体中文](../security-audit-2026-10-31.txt) · **English** · [Documentation](README.md) · [Project home](../../README.en.md)

## Scope

This source and dependency review covered authentication, token scopes, ownership of private agent conversations, confirmation of tool writes, HTML sanitization, CSP, upload and avatar validation, external URLs and redirects, thumbnail resource limits, dependencies and Docker builds. It did not include a full penetration test, destructive production probes or real credentials. Findings and test results describe the review date only.

## Changes

1. **Model client redirects.** The previous client followed redirects automatically. Go's handling of Authorization did not cover the custom Gemini image header `x-goog-api-key`. Model clients now require the final endpoint. `TestModelClientsNeverForwardCredentialsOnRedirect` used local mock services and dummy credentials to verify that site and custom clients never contacted the redirect target.
2. **HTML parsing.** Updating `golang.org/x/net` from v0.60.0 to v0.62.0 addressed quadratic adjacent-text concatenation in [GO-2026-6860](https://pkg.go.dev/vuln/GO-2026-6860) (CVE-2026-78661). govulncheck found a reachable path. The update also fixed [GO-2026-6866](https://pkg.go.dev/vuln/GO-2026-6866) (CVE-2026-97045). The scan found no path to the affected Render symbol.
3. **Frontend dependencies.** DOMPurify 3.4.16 → 3.4.17 resolved three alerts. The highest [advisory](https://github.com/advisories/GHSA-cg2g-xh64-v4q7) rating was critical. The Markdown configuration did not combine SAFE_FOR_TEMPLATES with DOM return mode, so the review did not establish exploitable XSS. Updating jsdom's transitive Undici dependency to 8.12.3 resolved eight development and test alerts. The Go production client does not use it.
4. **Local deepmerge patch.** The Svelte Vite plugin brought in deepmerge 4.3.1 at build time. With no upstream fix available, pnpm patchedDependencies filtered `__proto__` from sources and targets in the index, CommonJS and UMD entry points. `web/scripts/check-security-patches.mjs` covered hostile targets and sources, null-prototype targets and normal merges. Docker copies workspace configuration and patches before installation. Version scanners may still flag the [low-severity advisory](https://github.com/advisories/GHSA-gcqx-w48m-w2h4). The team kept it visible pending an upstream upgrade and patch removal.
5. **Build configuration.** The Go minimum and Docker builder moved to 1.26.10. Docker now excludes `.env`, `.env.*` and `.orca` from future build contexts. Existing shared caches remained intact. Earlier stages may have contained local configuration. Only the application binary entered the final distroless image.
6. **Avatars.** Validation now explicitly requires an `image/` MIME type. Existing extension mapping already rejected ordinary attachments. The review found no confirmed bypass.

## Verification recorded at the time

- With TEST_DATABASE_URL pointing to an isolated database, `go test ./... -count=1 -p 1` and `go vet ./...` passed.
- All 199 frontend tests, the production build and both redirect and deepmerge regression checks passed.
- `pnpm audit --prod` reported zero known vulnerabilities.
- Updated govulncheck found zero reachable or imported-package vulnerabilities. It flagged an unused openpgp module issue (GO-2026-5932).
- Both updated local Docker application instances passed health checks.

## Remaining limits

Anyone with a media link could retrieve it. The /media handler did not check each private conversation or forum. The review left media access controls and signed storage links unchanged to preserve existing images, attachments and shared URLs.

Public HTTPS, proxy trust, deployed storage policies and model providers did not undergo independent deployment-level penetration testing. Dependency databases cannot rule out unknown issues or application logic errors.
