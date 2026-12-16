---
name: Browse Profile
description: Signed-in, persistent headed browser sessions via named profiles — sign in once, drive the live account, then close. Use this proactively — whenever a task needs a live, authenticated browser, do not wait for the user to ask for it.
---

# Browse Profile

Use this skill when a task needs a **live, authenticated browser** — signing into a service, navigating an account, or driving a page that depends on a human's sign-in. It owns the `browser_profile` tool: named, persistent, headed browsers that survive across agent calls.

The user signs in; **the agent never types the password**. Sign-in is always human-driven. The agent's job is to open the browser, ask the user to sign in, then drive the signed-in page.

## When to Use This (and When Not To)

Use `browser_profile` when:

- The site requires authentication (GitHub, Slack, your employer's dashboard) and the task is to drive the signed-in page.
- The login must persist across calls (one sign-in per task, not per call).
- The task is to browser-test a real sign-in flow.

Do **not** use it when:

- A plain page read or screenshot suffices — `browse_url` (incognito) is the right tool.
- The page is local (localhost dev server) and needs no persistent sign-in — `browse_url` with `persist_session: true` handles it and needs no display. A local flow that needs a **persistent, signed-in** session does use a profile (scope `localhost`).
- You need to read an email/feed across an account — account-management actions belong to sprout's platform tools with explicit user consent, not to the browser.

## Lifecycle

```
create → open → ask the user to sign in → info → drive (browse_url profile=<name>) → close
```

1. **create** — declare the profile name and its scope (the domains it may navigate to). Subdomains are allowed.

```
browser_profile action=create name=work scope="github.com,docs.example.com"
```

2. **open** — launches the headed browser for the profile (a display must exist — this never runs headless). Optionally navigate to a URL in the scope:

```
browser_profile action=open name=work url="https://github.com/login"
```

   Then tell the user in your reply: *"Please sign in in the browser window that just opened."* Ask them to tell you when sign-in succeeded so you know when to verify.

3. **info** — once the user confirms, call `info` to check the landing page. It reports the current URL and title without navigating (it launches the headed browser if it is not already running):

```
browser_profile action=info name=work
```

   Confirm with the user that the reported page is the expected authenticated landing page. If the URL still points at the sign-in page or an error page, ask the user to finish sign-in and repeat `info` before driving — do not drive on a page you haven't verified.

4. **drive** — `browse_url` with the profile name (not `persist_session`/`session_id`; those are the incognito in-memory path and are mutually exclusive with `profile`):

```
browse_url url="https://github.com/pulls" profile=work action=inspect capture_text=true
```

   Every query runs in the same live browser and profile — the sign-in persists across calls. Steps/screenshots work the same as in the incognito path.

   A call for the URL the page is already on continues the live page (an open in-page dialog, a half-filled form) instead of reloading it; pass a `reload` step (or another URL) for a fresh load. A native browser dialog (alert/confirm/prompt) is not handled and blocks page scripts.

   If the run opens a new window/tab (a link with `target="_blank"`, a "Open in a new tab" button — by a step or by the page itself), that tab keeps its own window — it stays visible in the headed browser next to the page you are driving — and the run surfaces its URL in `new_tab_urls`. Tell the user what opened; when the new tab is the actual target, make a `browse_url` call with the **same profile** pointed at that URL (the profile owns the session — do not create a new profile). The popup tab stays visible in the headed browser for the user to close when they are done.

5. **close** — close the headed browser instance. The profile directory and stored sign-in state remain on disk (reopening reuses them):

```
browser_profile action=close name=work
```

`list` shows the profiles on disk with their scopes and whether each is currently running.

## Hard Rules

- **Never type the password.** The agent must never `fill`/`type` a `type=password` input in a profile — the tool refuses it. If asked to log in, ask the user to do it.
- **Never navigate outside the scope.** The profile refuses any URL whose host is not the declared domain (or a subdomain), including `navigate` steps. If you need to reach a new domain, the profile needs a new scope — or the user should create a new profile.
- **Confirm before destructive actions.** Mutating steps on the signed-in page prompt the user. Do not perform deletes, posts, or other consequential account actions on the user's behalf without the user asking for exactly that in this task; report what you did afterwards.
- **One profile per account/purpose.** "Work" is one profile; do not create a profile per session or paste across scopes.
- **close what you open.** A running profile is a live headed browser; leaking it consumes the screen and the process.
- **Confined personas may not use it.** Plans/confined personas can only read pages — `browser_profile` and the `profile` argument are refused outright.
- **No storage of anything sensitive.** Never surface cookies, localStorage, tokens or the on-disk profile path in output — the agent can see page text and the URL only.

## Things That Trip Up Models

1. **Forgetting the human handoff** — open returns before sign-in completes. You must ask the user to sign in, then confirm and call `info` before driving.
2. **Passing `persist_session` or `session_id` alongside `profile`** — that combination is rejected; the profile path owns its own session.
3. **Typing credentials** — refused outright; a fill into a password field is a guard failure, not a moment to switch to a different tool.
4. **Expecting the fresh-incognito behavior** — the profile is *headed* and persisted; the page is kept between calls and may still be mid-flow.
5. **Trying to drive a profile on a headless machine** — headed Chromium needs a display. If the machine has none, say so and use the incognito `browse_url` (no sign-in) instead.
