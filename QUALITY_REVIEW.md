# Quality Review

Software engineering audit of code quality, simplicity, and maintainability. Static review. `go vet` clean, `go test` passing, coverage 33.3% at review time.

**Date:** 2026.12.14
**Version reviewed:** v0.0.3

## Findings

| # | Severity | File | Lines | Issue | Confidence |
|---|----------|------|-------|-------|------------|
| 1 | HIGH | cmd/browser/main.go | 1-345 | One file mixes CSS, JS, bindings, and URL logic. About 290 lines are embedded strings with no tooling. | 9/10 |
| 2 | HIGH | cmd/browser/main.go | 140-247 | Injected JS is untested. Toolbar, spinner, page-size, and F5 logic have no coverage. | 9/10 |
| 3 | MEDIUM | cmd/browser/main.go | 140-247 | Go and JS are coupled through implicit `window.*` globals. | 7/10 |
| 4 | MEDIUM | cmd/browser/main.go | 258-303 | `bindBrowserActions` repeats the bind-and-wrap pattern five times. | 8/10 |
| 5 | MEDIUM | cmd/browser/main.go | 255-272 | `navigate` and `cache_refresh` handlers are near-duplicates. | 7/10 |
| 6 | MEDIUM | cmd/browser/main.go | 306-345 | `buildCacheBustedURL` re-parses a URL that `normalizeURL` already parsed. | 7/10 |
| 7 | MEDIUM | cmd/browser/main.go | 232-240 | `log.Fatal` skips deferred `Destroy`. `log/slog` is not used. | 7/10 |
| 8 | LOW | cmd/browser/main.go | 143 | Toolbar height `74px` hard-coded in JS. | 8/10 |
| 9 | LOW | cmd/browser/main.go | all | No package comment or function doc comments. | 8/10 |
| 10 | LOW | cmd/browser/*.go | all | `gofmt -l` flags files because of CRLF; no `.gitattributes`. | 9/10 |
| 11 | LOW | repo | n/a | No CI, lint config, or `govulncheck`. | 7/10 |

## Done well

- URL helpers are small and pure.
- Errors wrapped with `%w`.
- No global mutable state and no extra dependencies.
- Descriptive names and accessibility attributes.

## Remediation plan

1. Split into `main.go`, `commands.go`, `urlpolicy.go`, `toolbar.go`, with `toolbar.html`, `toolbar.css`, `toolbar.js` embedded via `go:embed` (1, 3, 8).
2. Replace five binds with one table-driven command handler and a shared navigation helper (4, 5).
3. Reuse the parsed URL for cache busting (6).
4. `run()` returns errors; use `slog` (7).
5. Add doc comments (9).
6. Add `.gitattributes` and run `gofmt` (10).
7. Add GitHub Actions with `go vet`, `go test`, `govulncheck` (11).
8. Add command-handler tests; JS remains verified by syntax check and manual run (2).
