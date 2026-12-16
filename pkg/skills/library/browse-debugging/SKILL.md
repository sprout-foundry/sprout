---
name: Browse Debugging
description: Multi-step interactive browser debugging with persistent sessions for web UI investigation — use proactively whenever a task needs to drive a web page, not only when the user asks for it.
---

# Interactive Browser Debugging

Use this skill when debugging web pages, testing local dev servers, investigating UI bugs, or scraping JS-rendered content with `browse_url`.

## Session Lifecycle

Every multi-step debug session follows this pattern:

```
Call 1: persist_session=true  → get back session_id
Call 2+: session_id=X         → reuse same browser, same page state
Final:   close_session=true    → clean up (or sessions leak browser processes)
```

**Always close sessions.** Each persistent session is a full incognito Chromium process. Leaking them consumes memory and file descriptors.

## Critical: URL is Navigated on Every Call

Even with `session_id`, the `url` parameter triggers a navigation. If you want to stay on the current page, pass the `final_url` from the previous result. If you want to go somewhere new, pass the new URL.

Do NOT assume `session_id` means "stay where you are." It means "reuse the same browser context (cookies, localStorage, service workers)."

## When to Use This (and When Not To)

Use this skill — and the sessioned browser behind it — **proactively**, but only when the task genuinely needs a live browser: open a session early (rather than trying a single-shot call that will fail) and **close it with `close_session=true` when the task is done** — a leaked session leaks a Chromium process. The user rarely needs to ask. Do not wait for a specific request to find the feature.

Use `browse_url` (incognito sessions) for the common case. For a page that needs a **signed-in, human-confirmed browser**, use the `browse-profile` skill (headed, persistent) instead — that one owns the sign-in hand-off.

## New Tabs Opened During a Run

If the run opens a new window/tab (a link with `target="_blank"`, a `window.open()` call, an "Open in a new tab" button — by a step or by the page itself), that tab keeps its own window and the result surfaces its URL in `new_tab_urls` (the main page stays where it is). Open a **new `browse_url` session** pointed at that URL and do whatever is needed there — the popup is not captured by the current session. Do not try to get the popup into the same window.

Known limit: only popups whose opener is the page itself are surfaced. A popup opened from an embedded frame or from another popup is not listed — open the popup tab and drive it directly instead. And as a snapshot, the list only covers popups open at the end of the run.

## When to Use Steps vs Round-Trips

**Batch in `steps`** when you know the full sequence upfront:
```json
{
  "url": "/login",
  "session_id": "abc",
  "steps": [
    {"action": "fill", "selector": "#email", "value": "user@test.com"},
    {"action": "fill", "selector": "#password", "value": "pass123"},
    {"action": "click", "selector": "button[type=submit]"},
    {"action": "wait_for_text", "expect": "Dashboard"}
  ],
  "action": "inspect",
  "capture_text": true
}
```

**Round-trip to the model** only when you need to make a decision based on what's on the page.

## Fill vs Type

- `fill` — sets `.value` directly, dispatches `input` + `change` events. Fast. Works for most forms.
- `type` — sends individual keystrokes (keydown/keyup/keypress). Slower but necessary for **React controlled inputs**, autocomplete dropdowns, and components that listen for native keyboard events.

**Rule of thumb**: If `fill` doesn't seem to register (form validation fails, input appears empty after fill), switch to `type`.

## Wait Strategy

After clicking something that triggers navigation or loads dynamic content:

1. **Best**: `{"action": "wait_for", "selector": ".result-item"}` — waits for a specific element
2. **Good**: `{"action": "wait_for_text", "expect": "Results loaded"}` — waits for expected text
3. **Avoid**: `{"action": "sleep", "millis": 3000}` — fixed delays are brittle and slow

Never skip waits. Without them, you'll capture the page mid-transition and get stale content.

## Step Vocabulary

A step's `action` must be one of these 20 verbs:

| Verb | Purpose |
|------|---------|
| `click`, `hover`, `type`, `fill`, `press` | interact with an element (`press` also takes `key`) |
| `navigate`, `reload`, `back`, `forward` | page navigation (`navigate` takes the target in `value`) |
| `wait_for` | wait for `selector` to appear |
| `wait_for_text` | wait for `expect` (or `value`) text to appear |
| `wait_for_function` | wait for the JS `script` to return truthy |
| `assert_selector`, `assert_text`, `assert_title`, `assert_url` | assert page state; failure fails the step |
| `scroll_to` | scroll to `selector`, or to the `millis` y-offset when no selector |
| `eval` | evaluate `script` and capture the result — write a plain expression or statement (`document.title`); a top-level `return` is not allowed, and an arrow function is returned as-is and serializes as `{}` (call it, e.g. `(() => document.title)()`, to get the value) |
| `screenshot_selector` | element screenshot to `screenshot_path` |
| `sleep` | fixed delay of `millis` |

**There is no `wait` step.** Use `wait_for` (element), `wait_for_text` (text), or `sleep` (fixed delay). `wait` is accepted as an alias — `wait` + `selector` means `wait_for`, `wait` alone means `sleep` — but prefer the explicit verb.

**There is no `screenshot` step.** For a whole-page screenshot use the top-level `action: "screenshot"` with `screenshot_path`; for one element use the step `screenshot_selector` (which needs both `selector` and `screenshot_path`).

Text expectations go in `expect`, never `text` — there is no `text` field, and an unknown field is rejected rather than silently ignored.

## Diagnostic Capture Guide

Choose captures based on what you're debugging:

| Symptom | Captures to Use |
|---------|----------------|
| Blank page / missing content | `capture_text`, `include_console` |
| JS errors / broken interaction | `include_console`, `capture_dom` |
| API not returning data | `capture_network` (shows fetch/XHR status codes) |
| CORS issues | `capture_network` (populates `cors_issues` array) |
| Auth not persisting | `capture_cookies`, `capture_storage` |
| Wrong element state | `capture_selectors: [".btn", ".modal"]` |
| Redirect issues | Check `final_url` in result (always present) |

For initial triage, use `action: "inspect"` with `capture_text: true` and `include_console: true`. Add more captures as you narrow down.

## Common Patterns

### Debug a local dev server page
```
Call 1: url="http://localhost:3000/dashboard", persist_session=true, action="inspect",
        capture_text=true, include_console=true
→ Read text + console errors. Identify issue.

Call 2: url="http://localhost:3000/dashboard", session_id=X,
        steps=[...interact with page...],
        action="inspect", capture_network=true
→ Check network requests after interaction.

Call 3: close_session=true, session_id=X
```

### Screenshot for visual verification
```
Call: url="http://localhost:5173", action="screenshot",
      screenshot_path="/tmp/debug-homepage.png"
→ Capture visual state, then analyze the image or share with user.
```

### Check specific elements
```
Call: url="...", action="inspect",
      capture_selectors: ["#error-banner", ".api-status", "table tbody tr"]
→ Returns text/content of each matched element without full DOM dump.
```

## Things That Trip Up Models

1. **Forgetting `persist_session: true` on the first call** — Without it, the browser closes immediately and `session_id` is never returned.

2. **Using `action: "text"` when you need diagnostics** — `text` only returns visible text. Use `action: "inspect"` for console, network, cookies, and selector captures.

3. **Not waiting after form submission** — Clicking submit then immediately capturing text captures the loading state, not the result.

4. **Ignoring `page_errors` in inspect output** — JavaScript errors are reported separately from console messages. Check both.

5. **Miss-reading `new_tab_urls`** — a window opened during the run is not in the current session. Check `new_tab_urls` in the result; open a new session at the URL there.

6. **Assuming selectors exist** — Dynamic pages may not have elements immediately. Use `wait_for` before interacting, or `wait_for_selector` at the top level.
