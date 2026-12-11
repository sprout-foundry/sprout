---
name: QA Review
description: Systematic human-like QA pass over a running app with browse_url, with findings backed by captures and turned into replayable plan checks.
---

# QA Review

Use this skill when asked to QA, smoke-test, or review a running app — a dev server, a local web UI, or any URL — rather than debug one specific known bug (that is `browse-debugging`).

The output is a **report** whose every finding is backed by a capture, plus **replayable checks** that turn the pass into a test running on every future turn. Both are recorded in one `qa_record` call (step 5) — the report file is the deliverable you point the user at.

## Close-out — mandatory, do not skip

The report is the deliverable. After the walk, **call `qa_record` exactly once in this session** (do NOT delegate the record step to a subagent — the subagent can't reach this tool reliably — and do NOT hand-write the report file), then stop and point the user at the returned `report_path`. A QA pass that never reaches `qa_record` failed.

## 1. Boot and confirm it is up

- Start the dev server (or confirm it is already listening). Navigate to the root URL.
- Confirm the app rendered: `final_url` is not an error page, `capture_text` is non-empty, and no `page_errors`.
- If it does not come up, that is a **blocker** finding — report it and stop; do not QA a dead app.

**Before walking, verify the plan's selector set against what rendered.** The stack you boot is chosen by the caller, and the plan's checks may target a different rendering than the one you just booted (a layout, a flag, a build variant). Navigate, then check that the plan's FIRST selector is visible. If it is not, that is a **stack-vs-plan mismatch, not an app failure**: stop and fix the stack or the plan before walking. Do not improvise alternative selectors and call the check broken.
- **Check where the text you are about to assert actually renders.** Copy often renders in an input's `placeholder` attribute, a tooltip, or a `title` attribute — not in visible text. If the plan asserts `assert_text` against copy that only renders in one of those, that check cannot pass while the app is healthy — assert the right surface (or record it as a plan mismatch), not a product bug.

## 2. Lay of the land — ONE call

Do not explore by clicking blindly. One inspect call gives you the map:

```json
{
  "url": "http://localhost:3000",
  "persist_session": true,
  "action": "inspect",
  "capture_text": true,
  "include_console": true,
  "capture_network": true,
  "capture_selectors": ["nav a", "button", "input", "form"]
}
```

From the text + selectors, list:

- **Golden paths** — the few journeys a user actually takes (sign in, create the main object, edit it, delete it, search, sign out). Write them down before touching anything.
- **Visible interactive elements** — buttons, links, inputs, forms, and their selectors.

Keep the `session_id` from this call: every path reuses the same browser, so cookies and state carry over like a real user.

### The snapshot action — the lay-of-the-land tool

`action: "snapshot"` returns a compact accessibility-style inventory of the page: every interactive and landmark element with its role, accessible name, a clickable CSS selector, visibility, enabled state, bounding box, and whether it is in the viewport, plus a one-line-per-element text rendering.

```json
{"url": "http://localhost:3000", "session_id": "<id>", "action": "snapshot"}
```

Call it **once** before walking golden paths (it names the buttons, links and inputs and their selectors), and again **whenever you are lost** — after a navigation, a modal, or a step whose selector stopped matching. Use the selectors it reports (`#id`, `[data-testid="…"]`, `tag.class`) directly in `steps`; prefer those over hand-written CSS. It is textual: for sight, take a screenshot whose `steps` also run — `screenshot_path` alongside an `inspect`/`interact` call, or the `screenshot_selector` step — so the capture is of the state you are inspecting. Screenshots from any action — and from `screenshot_selector` steps — attach inline.

## 3. Walk each golden path like a user

For each path, batch the whole journey into one `steps` array:

```json
{
  "url": "<final_url from the previous call>",
  "session_id": "<id>",
  "steps": [
    {"action": "click", "selector": "nav a[href='/items/new']"},
    {"action": "wait_for", "selector": "form#item"},
    {"action": "fill", "selector": "#name", "value": "QA item"},
    {"action": "click", "selector": "button[type=submit]"},
    {"action": "wait_for_text", "expect": "QA item"},
    {"action": "assert_url", "expect": "/items/"}
  ],
  "action": "inspect",
  "include_console": true,
  "capture_network": true
}
```

Rules for the walk:

- **When a check fails on what rendered vs. what the plan expects, classify it.** A planned assertion that cannot render in this environment (a condition the fixture or environment cannot satisfy — a state only a real user sees, a surface only available behind a flag, an environment fact the app can only report from a real checkout) is a **fixture/expectation mismatch**, not an app defect. Record it as such — the report's value lives in distinguishing app bugs from plan/fixture mismatches.
- **Wait, never sleep.** `wait_for` (selector) or `wait_for_text` (text) after every navigation or submit. A `sleep` step is a finding about the test, not the app.
- **`fill` vs `type`**: `fill` for inputs and textareas — it sets the native value and dispatches `input`/`change` events, so the app sees the change. `type` for autocomplete/keystroke-sensitive fields where per-key events matter.
- **Screenshots for major states** — landing, filled form, success, error, empty. Whole page: `screenshot_path` alongside any action. One element: step `screenshot_selector` with `selector` + `screenshot_path`. Every screenshot the run takes attaches inline.
- **The capture follows the steps, never replaces them.** A screenshot taken without steps is a freshly-navigated boot of the page — it re-renders the same landing screen no matter which buttons you clicked before, so screenshots taken that way for "different" states come out byte-identical and prove nothing. For any state after an interaction, pass everything in ONE call — `steps` first, `screenshot_path` alongside: the steps run, then the capture fires on the settled screen. Pair each capture with a `wait_for`/`wait_for_text` step so the page has rendered what you claim to be looking at.
- **Distinct states need distinct captures.** Before recording a finding, compare the captures: if `search-clicked.png` and `automations.png` hash identically, you captured the boot screen twice — not what you clicked. Check the DOM/text of the supposedly-changed state before claiming it changed.
- **Capture at each state**: console errors, network failures (non-2xx, failed fetches), and the visible/bounding-box state of the elements that matter (`capture_selectors`). A button that is present but zero-height or covered is a finding.
- **Negative paths count**: empty submit, invalid input, 404 route, back button. Errors shown to the user are part of QA.

## 4. Report findings

One finding per line, severity first, each backed by a capture — a screenshot path, a console message, a network request, or a selector check. Never report by vibes.

| Severity | Meaning |
|----------|---------|
| **blocker** | A golden path cannot be completed |
| **major** | Path completes but a core action is wrong (data lost, wrong state, error shown) |
| **minor** | Noticeable defect with a workaround (validation message missing, layout shift) |
| **cosmetic** | Visual only (spacing, alignment, copy) |

```
major — Save button does nothing on empty name
  path: create item → submit empty form
  evidence: screenshot /tmp/qa/create-empty.png; console "TypeError: cannot read 'trim' of undefined"
minor — 404 route renders blank page
  evidence: network GET /nope → 200 (SPA fallback), capture_text empty
```

## 5. Make it durable — one `qa_record` call

**`qa_record` is a built-in tool registered in your tool roster — call it directly, as `qa_record`. Do NOT search for it via `mcp_tools` or `list_skills`; it is not an MCP tool. Do NOT delegate the record step to a subagent — call it yourself, in your own session.** A QA pass that lives only in chat is wasted. Record it with **`qa_record`**: one call writes a durable report under `.sprout/qa/<file>.md` (title, timestamp, findings in severity order, counts) **and** — when you pass `scope` + `checks` — records the replayable checks as plan acceptance items (revision bumped). Then point the user at the returned `report_path`; do not hand-craft a plan update.

```json
{
  "title": "QA: item CRUD on :3000",
  "findings": [
    {"severity": "major", "title": "Save button does nothing on empty name",
     "evidence": "console \"TypeError: cannot read 'trim' of undefined\"", "path": "/tmp/qa/create-empty.png"},
    {"severity": "minor", "title": "404 route renders blank page",
     "evidence": "network GET /nope -> 200 (SPA fallback), capture_text empty"}
  ],
  "scope": {"id": "qa-items", "title": "Item CRUD passes QA"},
  "checks": [
    {"id": "qa-create", "kind": "interaction", "check": "create an item end to end",
     "steps": [
       {"action": "click", "selector": "nav a[href='/items/new']"},
       {"action": "fill", "selector": "#name", "value": "QA item"},
       {"action": "click", "selector": "button[type=submit]"},
       {"action": "wait_for_text", "expect": "QA item"},
       {"action": "assert_url", "expect": "/items/"}
     ]},
    {"id": "qa-empty-name", "kind": "interaction", "check": "empty name is rejected",
     "steps": [
       {"action": "click", "selector": "button[type=submit]"},
       {"action": "assert_text", "expect": "Name is required"}
     ]},
    {"id": "qa-visual", "kind": "manual", "check": "item list spacing matches the design"}
  ]
}
```

Rules for the call:

- **`findings`** — one per finding, severity first (`blocker|major|minor|cosmetic`), each backed by evidence (screenshot path, console message, failed request) and optionally a `path`. A clean pass is a valid record: omit `findings` or pass `[]`.
- **`checks`** (requires `scope`) — what becomes durable plan acceptance:
  - **`kind: "interaction"`** with a non-empty `steps` array — the replayable check. Steps use the same vocabulary as `browse_url` (`click`, `fill`, `type`, `wait_for`, `wait_for_text`, `assert_text`, `assert_url`, `assert_selector`, `press`, `screenshot_selector`, ...). Encode the golden path that must keep working, and an assertion for each fixed finding.
  - **`kind: "page"`** with the route as `check` when the check is just "this page renders".
  - **`kind: "manual"`** for things a script cannot assert (visual polish, copy tone). Manual items are **listed, never gated** — a checklist, not a blocker.
- Inputs are validated first: a bad call (unknown severity, missing `title`, a scope without `checks`, an interaction check without `steps`) writes nothing. The report is always written once validation passes; only the plan write can fail loudly, and the report is kept if it does.
- Keep step selectors stable (ids, roles, `data-testid`) — a check that breaks on a CSS refactor is noise.

**Fallback:** when you only need to add checks to an existing plan (no report to record), `plan_add_scope` takes `{"scope": {...}, "acceptance": [...]}` with the same check shapes.

## 6. Re-verify after fixes

After the fixes land, **re-run the same golden paths** with the same steps and confirm each finding is gone — the console is clean, the network calls succeed, the assertion now holds. Do not declare a fix verified from the diff alone. Then close the session (`close_session: true`).

## Things That Trip Up Models

1. **Skipping the lay-of-the-land call** and clicking around until something breaks — you miss golden paths and cannot tell a defect from never having tested it.
2. **Fixed `sleep` polling** instead of `wait_for` / `wait_for_text` — slow, flaky, and captures mid-transition states.
3. **Findings without evidence** — "the form seems broken" is not a finding; a screenshot path, a console message, or a failed request is.
4. **Forgetting `session_id`** — each call without it is a fresh browser, so login state and created objects vanish between steps.
5. **Screenshotting the same URL hoping to see different states** — a bare `action: "screenshot"` call re-navigates and captures the same boot screen every time; two captures of "different" states come out byte-identical and prove nothing. Screenshots belong to the call that also ran the steps that produced the state (and need a `wait_for`/`wait_for_text` before them).
6. **Leaving the session open** — persistent sessions leak Chromium processes; close the session when the pass is done.
