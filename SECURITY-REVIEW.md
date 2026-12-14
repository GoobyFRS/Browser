# Security Review

OWASP Top 10 (2025) audit of GoobsBrowser. Static review only. The GUI was not run and `govulncheck` was not available.

**Scope:** `cmd/browser/main.go`, `cmd/browser/main_test.go`, `go.mod`, `go.sum`, `.github/`.
**Date:** 2026.12.13
**Version reviewed:** v0.0.2

## Summary

| # | Severity | File | Lines | Vulnerability | OWASP 2025 | Confidence |
|---|----------|------|-------|---------------|------------|------------|
| 1 | CRITICAL | cmd/browser/main.go | 248, 258-303 | Any page or cross-origin iframe can call the Go bridge | A01, A06 | 8/10 |
| 2 | HIGH | cmd/browser/main.go | 131-230 | Toolbar lives in the page JS world and can be spoofed or hijacked | A06 | 8/10 |
| 3 | HIGH | cmd/browser/main.go | 240 | `glaze.New(true)` enables DevTools in all builds | A02 | 9/10 |
| 4 | MEDIUM | cmd/browser/main.go | 306-330 | No IDN/punycode handling, no http warning, local/private hosts allowed | A01, A04, A10 | 6/10 |
| 5 | MEDIUM | cmd/browser/main.go | 259-303 | No security-event logging or rate limit on bridge calls | A09 | 7/10 |
| 6 | LOW | go.mod, .github | n/a | No vulnerability scanning, CI workflow, or Dependabot | A03 | 7/10 |
| 7 | LOW | n/a | n/a | TLS, popup and download handling rely on WebView2 defaults with no guard test | A02, A10 | 5/10 |

## Findings

### 1. CRITICAL: Untrusted pages can call the Go bridge

- Glaze installs the bridge with `AddScriptToExecuteOnDocumentCreated`, so `window.__webview__.call()` and the bound globals exist in every page and frame.
- The message handler has no origin or top-frame check. The only top-frame guard (`window.top !== window`) covers the toolbar UI, not the bridge.
- Impact: any site or ad iframe can force navigation, loop back/forward, or send the user to a phishing page without a user gesture.
- Fix options:
  - Move the chrome out of the page (native control or separate WebView).
  - Replace back/forward/refresh binds with native key handlers.
  - Remove page-visible binds and navigate from a native address bar.

### 2. HIGH: Toolbar can be spoofed or hijacked

- The host element id `goobs-browser-toolbar` is in the page DOM. A page can remove, restyle, or cover it. `z-index` is not exclusive.
- Handlers resolve `window.navigate`, `window.refresh`, and similar globals at call time, so a page can overwrite them.
- The page shares the main world and can tamper with `Promise.prototype.then` and `performance.getEntriesByType`.
- Impact: a fake toolbar can show any address. The address bar is page-rendered, so it proves nothing about the loaded site.
- Fix: move chrome out of the page. As a stopgap, capture and freeze bridge references at init and delete the global names.

### 3. HIGH: DevTools enabled in all builds

- `glaze.New(true)` passes `debug=true` to `PutAreDevToolsEnabled`.
- Fix: gate on an env var or build tag, for example `GOOBS_DEBUG=1`.

### 4. MEDIUM: URL policy gaps

- `normalizeURL` correctly blocks non-http(s) schemes, userinfo, and empty hosts.
- Gaps: no punycode display for IDN homographs, no warning for plain http, and localhost/private ranges are navigable.
- Fix: normalize with `golang.org/x/net/idna` (requires approval, new dependency) or the standard library, and show the ASCII form.

### 5. MEDIUM: No logging or throttling

- Bridge handlers log nothing on accept or reject, and calls are unbounded.
- Fix: structured `log/slog` events with redacted URLs and a minimum interval between navigations.

### 6. LOW: Supply chain hygiene

- Dependencies are pinned (glaze v0.0.88, purego v0.11.3) and `go.sum` is committed.
- Missing: `govulncheck`, `go mod verify`, a CI workflow, and Dependabot.

### 7. LOW: Defaults not guarded

- Glaze registers no certificate-error, navigation-starting, or new-window handlers, so WebView2 defaults apply. These defaults are safe.
- Fix: document the reliance and add a test that fails if certificate errors are ever ignored.

## Checked, no finding

- Toolbar markup is a compile-time constant passed through `strconv.Quote`.
- Text is set with `textContent`, and the address is set as a property.
- The cache buster uses `url.Values`, which prevents query injection.
- Error messages are short validation strings with no paths or stack traces.

## Done well

- Strict http/https allowlist.
- Userinfo and empty hosts rejected.
- Scheme-less input defaults to https.
- Toolbar installs only in the top frame and uses a closed shadow root.
- Errors wrapped with `%w`.
- Dependencies pinned and `go.sum` committed.
- URL helpers have unit tests.

## Recommended order

1. Findings 1 and 2 (privilege boundary and chrome trust).
2. Finding 3 (debug gating).
3. Findings 4 and 5.
4. Findings 6 and 7.

## Remediation status (v0.0.4)

| # | Status | Notes |
|---|--------|-------|
| 1 | Mitigated | One bound command `goobs_command` requires a per-run random token. The token exists only in the injected script closure, which captures `window.__webview__.call` before page scripts run. Pages calling the old `navigate` or `go_back` globals no longer work. Residual: token isolation is not runtime-verified on WebView2, and pages could in theory pollute built-ins before document start only if they run earlier than the Init script, which WebView2 does not allow. |
| 2 | Partially mitigated | Bridge calls cannot be hijacked by overwriting globals. Pages can still remove or cover the page-rendered toolbar. Full fix needs native chrome outside the page and is future work. |
| 3 | Fixed | DevTools only when `GOOBS_DEBUG=1`. |
| 4 | Partially fixed | URL length cap and ASCII-only hosts (punycode required). Plain http logs a warning. Localhost and private hosts remain navigable by design. |
| 5 | Fixed | `slog` events for rejected commands and navigations (scheme and host only) plus a 150 ms rate limit. |
| 6 | Fixed | CI runs gofmt, `go mod verify`, vet, test, and govulncheck. Dependabot enabled. |
| 7 | Open | Relies on WebView2 defaults. No guard test yet. |

## Remediation status (v0.0.5)

Findings 2, 4, and 7 were revisited. Glaze v0.0.88 on Windows exposes no navigation, certificate, new-window, or download hooks (`OnNavigation`, `OnNewWindow`, and `OnScriptDialog` are macOS and Linux only), and it does not expose the WebView2 COM objects. Controls that need those hooks cannot be built on Glaze alone.

| # | Status | Notes |
|---|--------|-------|
| 2 | Partially mitigated | The toolbar host uses inline `!important` styles and a `MutationObserver` that re-attaches and restores it if a page removes or hides it. A page can still draw its own bar over the toolbar, so the address bar is not a trust anchor. A real fix needs native chrome outside the page: a native Win32 toolbar through purego, a second WebView in its own window, or an upstream or forked Glaze that exposes WebView2 events. |
| 4 | Changed by design | Local development is supported. Loopback, private, link-local, Tailscale (100.64.0.0/10 and fd7a:115c:a1e0::/48), `localhost`, `*.localhost`, `*.local`, and single-label hosts are never blocked. Scheme-less input to these hosts defaults to http, and plain http to them does not log a warning. All other hosts default to https, including `*.ts.net`. Explicit `http://` is always honored and logged as a warning for public hosts. |
| 7 | Accepted, documented | TLS: WebView2 defaults apply, which block invalid certificates with an interstitial the user can override per visit. The app sets no flag that ignores certificate errors. Popups: `target=_blank` links and `window.open` load in the current window through the validated `navigate` command, so no uncontrolled window opens through those paths. Other new-window paths (form targets, scripts that bypass the override) use WebView2 defaults. Downloads use WebView2 defaults. |

Known limits of the v0.0.5 changes:

- Popup containment applies to the top frame only. Links and `window.open` inside iframes use WebView2 defaults.
- A single-label name such as `devbox` defaults to http. A DNS search suffix could resolve it to a public host. This is an accepted tradeoff for local development.
- Browser-only IP shorthand such as `127.1` is not recognized as local and defaults to https.
- Toolbar restoration is rate-limited to 100 repairs per second so a hostile page cannot force a loop.

## Remediation status (v0.0.6)

The toolbar is now a native Win32 window outside the page (Windows only). Finding 2 is resolved: pages cannot draw over, hide, or script it.

| # | Status | Notes |
|---|--------|-------|
| 1 | Reduced | The page-visible bridge accepts only `navigate` (popup containment, rate limited) and `report`. Back, forward, refresh, and cache bust are native and not reachable from a page. |
| 2 | Resolved | The address box shows `location.href` sent by the token-gated reporter. The window title uses the real host. |

Known limits of the v0.0.6 changes:

- The command token is captured with `postMessage`, `JSON.stringify`, and related functions at document start. This holds only if `chrome.webview` exists then. It has not been verified on a live run because Defender blocked the test build.
- Reports are ordered by a page timestamp, and stale ones are dropped. A page can only affect its own display this way.
- The address box shows the real URL again when it loses focus after a redirect. While the user is typing, the box may show their text.
- Non-Windows builds exit with an error. TLS, iframe popups, and downloads still use WebView2 defaults.
