# Changelog

All notable changes to Sprout will be documented in this file.

## [v0.57.10] - 2027-01-02

- chore(deps): bump sinter to v0.19.0 for qwen4 on 48 GB and Inkling on 32 GB (#404) (84b01cb61)
- Security update for ws (#403) (f395c9cb3)
- fix(personas): grant browser_profile to personas with browse_url (331557361)
- test(agent): fix compaction fixtures for summary-only mode (dc1600aea)
- feat(agent): enable seed summary-only compaction (NoLossyCompaction) (cec54bf2f)
- feat(mockup): fold a phone menu that does not fit behind a Menu button (#402) (97d495062)
- fix(mockup): split picture slots that share a key under different labels (#401) (2dda62498)
- fix(mockup): keep picture slots whose key was misspelt (#400) (c4f5ef06d)
- fix(mockup): keep icons inside text on the text line (#399) (4019e5e32)
- feat(mockup): water and cleaning icons in the kit (#398) (7d5e5e753)
- fix(mockup): include data-built icons and hide a pictured logo's text (#396) (73bbcb04e)
- Security update for minimatch (#395) (3c57654df)
- chore(deps): bump sinter to v0.18.0 for faster long-context Inkling decode (#394) (5cac0d0d6)
- chore(deps): bump the web-app-data group in /pkg/starters/data/web-app-data with 8 updates (#393) (4916507d0)
- chore(deps): bump sinter to v0.17.0 for faster Inkling 2 prefill (#391) (42c8fcc29)
- fix(mockup): a website in a brand's look is not drawn as an app (#390) (0d55d220c)
- fix(mockup): tabs beside their panels, icon stats, unknown token and tab checks (#389) (8ff3bd69f)
- feat(mockup): draw an app once around its screens; bars chart; no_size check (#388) (af4947235)
- feat(mockup): open app ideas as the app itself (#387) (be8dc734b)
- feat(mockup): layout, contrast and stand-in picture checks; kit fixes they found (#386) (d5bcf1fe9)
- fix(localmodel): answer when the thinking block is cut (#385) (8943498d8)
- fix(kit): lay out loosely written mockup markup; variety ideas for the new kits (#384) (d73902044)
- feat(mockup): fifteen more looks, more type per look, body fonts at their real weight (#383) (0c0212252)
- perf(localmodel): resume from the saved conversation, faster qwen35 prefill (#382) (002f66ac5)
- fix(mockup): charter names no kits of its own; more picture slots and compositions (#381) (ba169de63)
- fix(chat): send a chat's host turn calls in order (#379) (304e70439)
- perf(localmodel): faster local runtime — sinter v0.14.0, decode, prefix reuse, load (#380) (5f9bb619c)
- fix(release): a re-run skips what the first run published (#378) (1feaf0c80)

## [Unreleased]

- feat(mockup): on a phone, a design's menu whose links do not fit one row folds them behind a Menu button that opens a panel, as the built site's menu does. The design used to scroll its links sideways, so the design and the built site differed on a phone. A menu that fits, and an app's sidebar, are left as they were; a masthead keeps its brand centred with the button below it.

- fix(mockup): slots drawn under one key with different labels are separate pictures. Three barbers' portraits all keyed `barber-portrait` were one slot, so the person could put only one picture in all three; each now gets its own key (`barber-portrait-2`, …). One key under one label, such as the same picture on two screens, stays shared.

- fix(mockup): a picture slot whose key the drawing misspelt (`data-img="groomer- Sam"`) is still a slot. Its key is written the way keys are (`groomer-sam`); before, the slot was dropped and the person could not put a picture in it.

- perf(localmodel): local Inkling 2 reads long prompts faster on Apple Silicon. sinter v0.17.0 runs prefill with a grouped expert GEMM, fp16 attention and projections, fused short convs, 2048-token chunks and one layer of GPU lookahead; on an M1 Max the first token of a 16K-token prompt arrives in about 29 s instead of 44 s, and of a 30K-token prompt in 56 s instead of 67 s.

- fix(mockup): an icon inside a line of text stays on that line. The kit drew every `svg` as a block, so a contact line (a pin icon, then the address) put the icon on its own row above the words.

- feat(mockup): the kit has water and cleaning icons: `bath`, `bubbles`, `droplet`, `droplets`, `shower-head`, `spray-can` and `washing-machine` (Lucide). Designs for plumbers, groomers, cleaners and laundries reached for them and drew nothing.

- fix(mockup): a logo slot holding a picture hides its own text. A logo drawn as a letter (`<div class="logo">S</div>`) kept the letter over the brand's logo once the picture was in.

- fix(mockup): icons a page names in its data are drawn. A screen that builds its list from data writes its icon references as it runs (`#i-${item.cold ? "snowflake" : "package"}`), which named no icon the sprite could include, so those icons drew nothing. When a page builds an `#i-` reference, `IconsUsed` also takes every kit icon named in a quoted string.

- fix(mockup): a website drawn in a brand's or project's own look is no longer drawn as an app. Such a draw is offered no looks and picks its first screen from the catalogue, which listed the `app` composition for every idea, so a bakery's site could open as an app with a sidebar. The catalogue and the charter now leave out a composition with `for_idea` words the plan does not use (`Offer.Unfit`, `kit.UnfitCompositions`), as the offered looks already did.

- fix(mockup): an app design keeps working where the drawing is slightly off. Tabs find their panels beside the tab row, not only inside it, and the panel a tab shows loses a `hidden` class. A `stat` holding an icon keeps the icon and the number on one line. The layout check reports a page's own styles reading a token nothing defines (`unknown_token`: `var(--space-4)` with no `--space-4` gives no padding) and tabs with no panel of their id (`tab_without_panel`). `cmd/variety` reads only its own report from a page whose scripts also post messages.

- feat(mockup): an app is drawn once around its screens. The `app` composition and the charter now ask for one `app` whose `sidebar` is drawn once and whose `main` holds every screen, so the sidebar's labels are one set of fields instead of a copy per screen. The kit adds `bars`, a bar chart (a child per bar, its value as `--v`, its label as its text), lays out a sidebar's `nav` or `nav-links` as a column, and drops a website `section`'s band padding inside an app. The layout check reports shapes drawn with no size (`no_size`): a bar whose height in % has nothing to be a part of, or an empty element carrying `--v` that no rule turns into a bar. `cmd/variety` no longer hangs on a Chrome whose helper processes keep its output open after a time-out.

- feat(mockup): an idea people use opens as the app itself. The new `app` first screen draws every screen of the app as an `app` with a sidebar of its screens and a `main` that starts with a sticky `topbar` and then the screen's real content, with no hero, marketing sections, site nav or footer. On a phone the sidebar becomes a tab bar at the bottom; around an app screen the kit hides the page's own nav and footer, and `main` written without a class gets the app layout too. A composition can name the brief words it is for (`for_idea` in `compositions.json`): a brief that says app, tracker, planner or dashboard is offered only kits that can draw an app, each look opening as the app (`LookOptionsFor`), and other briefs are never offered it. Before, every app was drawn as a website about the app (`product`, now described as a site that sells software), or with a random website first screen such as a big photo. The checks show a screen with its links marked active as the runtime does, read a vertical sidebar's links as no top menu, take the colour behind a text only from boxes under it (a chart label hung below its bar was read against the bar), and a primary-filled `compare` column, first `link-list` card or `cta-band` sets its muted words in its own text colour.

- feat(mockup): layout checks a design's renderer runs on every screen. `LayoutCheckScript` reports, with what to change, a blank screen, a two-row menu, a page wider than the window, a headline pushed off the side or below the first screen, a screen drawn below the parts outside the screens, words touching the window's edge, words something is drawn over, empty cells in a grid with larger tiles, and picture slots drawn flat. `StandInScript` fills the empty picture slots with a stand-in photo and reports the words a filled slot hides, so a check sees the design with its pictures in; `ContrastScript` reports text below WCAG AA, and `ShowScreenScript` shows a screen as the kit's runtime does. `cmd/variety -check` renders every drawn page in headless Chrome at a laptop and a phone width, with its slots empty and filled, and reports the faults; `-check-dir` checks pages drawn before.
- fix(mockup): text stays readable on the kit's tinted and dark bands. A `section-band` sets its muted colour and its eyebrows and ghost buttons nearer the text colour (they kept the primary or muted colour, about 3.6:1 on the band), while a kit's own eyebrow style still wins; an eyebrow on a `section-dark` takes the section's own text colour, and a light panel (`glass`, `float-card`, `facts`, `timetable-next`, `invite-card`, the frames, `chip`) on a dark, primary or photo band sets its words in the page's text colours instead of the band's. A footer's columns outside its `container` keep the page's side margins, a `media` no longer widens its grid column past the window, a `post-list` picture fills its column whatever the page makes of the row, a button in a primary footer band keeps its own colours (a secondary button was white on white), the first `link-list` card's words take its on-primary colour, and a photo hero whose `media` sits in a `container` gets the hero's wide ratio, so its headline stays in the first screen. On a `section-primary` the lead, muted words and eyebrow are set in the full on-primary colour (80% of it fell under 4.5:1 on many palettes), a heading written as a `.h1`–`.h3` class takes the band's heading colour, and a card on a dark or primary band is opaque, so a kit's see-through card does not mix with the band behind it. A masthead's link colour no longer reaches its buttons. On a phone, the gallery first screen is one row of photos that swipes sideways (its tiles grew to full width and pushed the headline far down), a kit table scrolls sideways inside its column, the app shell's main column no longer grows past the window, the app top bar wraps, and a nav placed inside a flex header no longer grows to its links' width, so its links scroll sideways instead of widening the page. The layout check accepts a masthead nav, its name centred over one row of links; it no longer counts words in a box that scrolls sideways as touching the edge, names the block holding a grid without a class, counts a grid child of no height as filling its cell, and reports picture slots drawn over each other (`overlap`). `cmd/variety` checks the phone at its real width: headless Chrome keeps a window at least 500px wide, so each page is now checked inside a frame of the window's size.

- fix(mockup): designs lay out when their markup is slightly off. A section the drawing left without a `container` keeps the page's side margins (it ran to the window edge), a lone child fills the timetable first screen instead of its narrow first column, timetable rows written as one `timetable` each are laid out as rows, and a short last row of `facts` leaves an empty cell instead of a solid block. A nav over the first screen (`data-nav="over"`) turns white only over a dark top (a filled photo, a photo band, a dark or primary band), so it stays readable over an empty photo slot or a light page, and the photo hero's words turn white with their photo even when the nav sits between them. The invitation date's small words are set in the body face, since script heading faces run together in spaced capitals. The timetable composition and the charter say a `timetable` holds one row per entry. A photo hero's words written inside its `media` stay visible once the photo is filled (they were hidden with the placeholder's icon) and sit over the photo like the sibling form; a photo hero that is also a `section` stays full-bleed. A wrapper holding `split-photo-text` gets the split layout under any class name, and a split photo inside a `container` gets a gap and rounded corners instead of a bleed layout squeezed into the column. A `media` is never wider than its column, so a page rule that stretches one to full height no longer pushes the words beside it off the screen. The gallery first screen fills its grid with three or four photos (it left empty cells unless there were five), and its layout rules give way to a page's own gallery CSS instead of overriding it; the composition says the headline goes outside the `gallery-hero`.

- fix(mockup): a body font (`data-body-font`) is set in a text face across its weights. Outfit, Nunito, Space Grotesk, Bricolage Grotesque and Fraunces were bundled only as their bold heading cut, so body text chosen in them was drawn bold. Those fonts, and Inter, Manrope and Newsreader, now carry a variable text file (`text`, `text_weights` in `fonts.json`), embedded as "<Family> Text" when the font is the body face; headings keep the cut they were tuned on. `BodyFontFile` gives a build the text face its design used.

- feat(mockup): more type for every look. Body fonts go from six to nineteen (Inter, Geist, DM Sans, Figtree, Plus Jakarta Sans, Manrope, Work Sans, Mulish, Public Sans, Karla and more, with Newsreader, Gelasio and Brygada 1918 for serif text). Most kits offer five or six heading fonts instead of three. Ten fonts are added: Barlow Condensed, Libre Caslon Text, Gelasio, Besley, Brygada 1918, Work Sans, Mulish, Public Sans, Karla and Rethink Sans (SIL OFL, no reserved names). Four kits are added for sites the catalogue did not cover: `charity` (charities, nonprofits, food banks, animal rescues), `summit` (conferences, meetups, trade shows), `chapel` (churches, mosques, temples, synagogues) and `property` (realtors, estate and letting agents, property listings); `professional` no longer names estate agents.

- feat(mockup): eleven looks for software products. Before, only `clean`, `studio` and `terminal` suited a SaaS or web app, so most software designs looked alike. The new kits are `crisp` (business software, project and team tools), `midnight` (AI tools and assistants), `friendly` (consumer and personal apps), `ledger` (fintech, invoicing, payroll), `metric` (analytics, monitoring, dashboards), `pastel` (creator, design and collaboration tools), `corporate` (enterprise, security, CRM, HR), `care` (health apps, telehealth), `campus` (learning platforms, quiz and language apps), `bazaar` (marketplaces, listings, rentals) and `refined` (writing, notes, knowledge bases). Each is described by the products it suits, so the matching kit is offered first. They bring eight heading fonts: Plus Jakarta Sans, DM Sans, Sora, Figtree, Geist, Instrument Sans, Schibsted Grotesk and Urbanist (latin subsets under the SIL OFL without reserved names, each covering its full weight range).

- fix(mockup): a design drawn with no looks offered no longer leans on the charter's own list of fourteen kits; the catalogue's descriptions decide. Screens whose content is their pictures (a gallery, a portfolio, a shop's products) may have twelve picture slots instead of six, and the first screen may run to 200 lines. The `bold` kit gains the photo, split-photo and poster compositions, and `studio` gains type and content.

- fix(chat): a host chat store (`capabilities.chatSessions`) gets a turn's calls in order. The question and the answer were sent without waiting, so a fast answer could reach the store first, and the late question was then stored again as a new turn. Each chat's calls now wait for the one ahead of them, for at most 15 seconds.

- feat(mockup): sixteen more looks for designs. Before, a request the kit could not draw (an 8-bit arcade, a tattoo studio, a law firm, a wedding) was given an unrelated look. The new kits are `pixel`, `terminal`, `professional`, `deco`, `sketch`, `gothic`, `y2k`, `western`, `sunny`, `workshop`, `newsprint`, `swiss`, `romantic`, `comic`, `future` and `brutalist`, each described by the businesses it suits so the matching kit is offered first. They bring 44 heading fonts (monospace, slab, stencil, blackletter, script, handwriting, deco and pixel faces, latin subsets under the SIL OFL without reserved names; notices in `mockup/kit/fonts/LICENSE`) and four surfaces: `ruled`, `scanlines`, `sunburst` and `awning`. A font can declare the weights its file covers (`weights`), so a face cut at its display weight is never thickened by the browser. Script, handwriting and blackletter headings ignore the caps and small-caps options, since those faces do not work in capitals.

- fix(mockup): on a phone, the nav's links stay on one row that scrolls sideways, with the last links fading out at the edge, instead of wrapping onto several lines under the brand. A masthead nav keeps its links centred while they fit.

- feat(mockup): each field the drawing labelled itself carries a `part`: `fact` (a name, email or phone), `action` (a button, link, choice, field label or placeholder) or `words` (everything else). A host showing the design's details can place those fields without keeping its own copy of the label names. A field whose label the design gave (`data-label`) has no `part`, as before.

- fix(webui): a web UI whose events socket keeps being refused (its dev space stopped, or a host that answers 503) backs off as it should: each retry waits twice as long as the one before, up to 30 seconds, and it stops after 30 tries until the tab is shown again or the network returns. Each retry used to restart the backoff, so a page left open asked every few seconds for as long as it stayed open.

- fix(browser): `browse_url` with a named profile continues the live page when the URL is the one the page is already on, instead of reloading it — an open in-page confirm dialog or a half-filled form survives across calls. A `reload` step (or another URL) still forces a fresh load.

- feat(browser): a signed-in, persistent, scoped headed browser profile — `browser_profile`. Named profiles keep cookies and sign-in state on disk (user data dir under the sprout state dir, 0700 dirs and 0600 config), so the human signs in once and the agent can then drive the live page with `browse_url` with `profile=<name>`. Profiles carry a domain scope enforced before launch (navigation outside the scope is refused, including `navigate` steps); `fill`/`type` steps targeting a password field are refused; and a confined persona still cannot use `browser_profile`. The sign-in handshake is ask-and-verify — the agent opens the headed window and asks the user to sign in, then `info` re-reads the page state (URL/title) to confirm the landing page before driving, and passwords are never typed by the agent. `close` closes the browser instance; the profile and its sign-in state stay on disk. Browser profiles are torn down on the agent's shutdown path.

- **breaking** ci(packages): `@sprout-foundry/design` and `@sprout-foundry/spaces` are published to npmjs instead of GitHub Packages, so they install with no token and no `.npmrc`. A host that pointed the `@sprout-foundry` scope at `https://npm.pkg.github.com` removes that line. Every release from this one on publishes to npmjs, and the earlier versions hosts pin (spaces 0.47.0 and 0.48.5, design 0.47.0, 0.48.5 and 1.3.0) were copied there. Releases publish through npm's trusted publishing from `release.yml`.

- feat(commit): AI-assistance attribution is on by default: commits sprout creates — `sprout commit` and `/commit`, the agent's commit tool, the git tool's commit operation and web UI commits — end with an `Assisted-by: sprout/<version> (<provider>/<model>)` trailer (plus the model that wrote the message when one did), without needing `commit_attribution: "trailer"` to be set. Set `commit_attribution: "off"` (Settings → Advanced → Commit & Review, or `sprout config set commit_attribution off`) to opt out.

- fix(local): inkling-2-mini's prefill rate in the model list is ~300 tok/s, not the ~370 it claimed, and the listing now says why the model is slow to start on a long prompt: every token makes 48 layer visits. No behaviour change; the figure was measured on an M1 Max (sinter v0.10.2).

- fix(platform): the platform provider autodetects its model list, `/usage` reports platform credits instead of `$0.000000`, and the tool-call wire format round-trips tool ids. The CLI's platform provider now answers `/api/providers/models?provider=platform` with the platform's own listing (`/internal/llm/v1/models`), so the model picker sees live models instead of an empty config file wrapper; `/usage` shows the credits block with the plan name and `credits` units for platform-billed chats instead of dollar amounts, and the JSON payload carries a `billing_type` field; and the platform's managed path sends tool-call ids on the wire (`MessageConversion{IncludeToolCallID: true}`), the shape the browser's managed-platform path already uses — without it a tool-result message lost its `tool_call_id`, `stripUnansweredToolCalls` dropped the assistant turn from the request, and the platform mis-parsed the history, which is why the platform provider stopped serving tool-heavy turns.

- feat(local): **Qwen4-35B-A3B** is available (sinter v0.10.1), a mixture-of-experts model that reads about 3B parameters per token and handles images. It is explicit-only and needs 48 GB of RAM, so no default changes: name it (`--model qwen4-35b-a3b`) or pick it in the model list on a machine that has the memory. It downloads 32 GB of weights. Two fixes come with it: an `eos_token_id` list now stops generation on every id, where only the first was honoured, and tool schemas are serialized the way the model's own template does.

- fix(webui): escalating a command to a dev space works for long commands, right after a dev space starts, and after committing in the browser. A run is started in the background and its result polled, so a command longer than the platform proxy's ~100 second limit no longer fails while it goes on running; a push the dev space answers 502/503 while its daemon comes up is repeated for up to 30 seconds; the push carries the files the browser committed since the dev space last received its work (measured from the commit it last pushed there, else the branch's origin copy), which it used to skip when the working tree was clean; and starting a dev space keeps asking for up to a minute while it is still starting instead of telling the person to try again. The push cap is 70 MB of files, so the encoded request stays under the platform's 100 MB.
- refactor(webui): the web UI talks to the native shells in **project folder** words and still works with shells built before. Sprout Studio's bridge is called as `readProjectFolderFile`, `writeProjectFolderFile`, `listProjectFolder`, `pickProjectFolder`, `createProjectFolder` and `clearProjectFolder`; a shell that only has the earlier `…Workspace` names is called through them, and its `notInWorkspace` / `workspaceNotSet` errors read as `notInProjectFolder` / `projectFolderNotSet`. The page event is `sprout:project-folder-changed`; `sprout:workspace-changed` from Studio is still followed. The desktop app's preload exposes `pickProjectFolder`, `openProjectFolder` and `openSshProjectFolder` (the earlier names remain as aliases), saved recent folders keep loading, and the WASM shell exports `getProjectFolderRoot` beside `getWorkspaceRoot`.
- fix(desktop): opening an SSH project folder from the desktop app passes the remote path again (the web UI and the app disagreed on the option's name).
- fix(webui): Sprout Studio sees the folder a person opened inside a project again: the web UI writes the active folder's cwd where the shell reads it, and follows Studio's project folder events whose root arrives as `workspaceRoot`.
- **breaking** refactor(api): the remaining wire names say **project folder**: the sync envelopes `workspace.patch_in`, `workspace.patch_out` and `workspace.heartbeat` are `project_folder.patch_in`, `project_folder.patch_out` and `project_folder.heartbeat`; the events `workspace.conflict_detected`, `workspace.heartbeat_lost` and `workspace.session_moved` are `project_folder.*`; and the API docs group these routes under `project-folder/instances`. New conversations carry the project folder block as `<project-folder-context>`; saved ones with `<workspace-context>` still read the same. Inside a dev space, sprout reads `DEV_SPACE_ID` and `DEV_SPACE_TOKEN` (falling back to `WORKSPACE_ID` and `WORKSPACE_TOKEN`), calls the platform's `/internal/dev-space/…` routes with `X-Dev-Space-Token`, and the runner sets both the new and the earlier variable names.
- refactor(ui): the words on screen say **project folder** where they meant the folder Sprout works in: the loading overlay ("Preparing the project folder…"), the clone and import hints, the git, terminal and agent-changes unavailable states, the worktree switch prompt, the capture-directory setting, the escalation copy-back note, and the clone tool's description. The escalation dialog says the run uses **dev space** time. `sprout config prune-project-folder` is the command's name now; `prune-workspace` still works. The LSP's "workspace symbols" keep their name.
- refactor(config): sprout's own files and keys say **project folder** too, and everything saved under the earlier names keeps working. The project folder config is `.sprout/project.json` with personal overrides in `.sprout/project.local.json`; an existing `workspace.json` or `workspace.local.json` is still read, and a project folder that has `workspace.json` keeps saving to it, so sprout never adds a second file beside it. The state files `recent_workspaces.json`, `workspace_consent.json`, `client_workspaces.json` and `workspace.log` are renamed to `recent_project_folders.json`, `project_folder_consent.json`, `client_project_folders.json` and `project_folder.log` the first time sprout runs, and a project folder's `.sprout/workspace.log` becomes `.sprout/project.log`. The config keys `shell.workspace_overlay` and `computer_use.workspace_allowlist` are `project_folder_overlay` and `project_folder_allowlist`; the earlier spellings are still read. Saved tasks, the shell skip-dirs file and the security audit log write `project_folder` and still read `workspace`. The web UI moves its saved recent and favorite folders, open space and tab path to new storage keys on first read, and the settings section is labeled **Project folder**. A runner that already keeps dev-space clones in `runner/workspaces` goes on using it; new runners use `runner/dev-spaces`. `sprout policy` prints `project_folder_overlay`.
- **breaking** refactor(spaces): the package a host mounts is now **`@sprout-foundry/spaces`** (was `@sprout-foundry/workspace`), in `packages/spaces`. Its subpaths are unchanged (`/views`, `/providers`, `/agent`, `/styles.css`); the stylesheet file is `dist/spaces.css`, and the exported constants are `SPACES_PACKAGE_NAME` and `SPACES_PACKAGE_VERSION`. Releases are tagged `spaces-v*` (the `Publish @sprout-foundry/spaces` workflow), and the packed tarball is `sprout-foundry-spaces-<version>.tgz`. A host updates its dependency and imports, and the export names below.
- **breaking** refactor(spaces): the package's exports say **spaces** for the composed IDE and **project folder** for the folder an agent works in: `SproutWorkspace` → `SproutSpaces` (and `SproutWorkspaceProps` → `SproutSpacesProps`), `WorkspaceShellProps` → `SpacesShellProps`, the workspace modes are spaces (`WorkspaceModeId` → `SpaceId`, `registerWorkspaceMode` → `registerSpace`, `useWorkspaceMode` → `useSpace`, `resolveWorkspaceMode` → `resolveSpace`), the views and providers take the `Spaces` prefix (`SpacesChatProvider`, `SpacesEditorProvider`, `useSpacesEditor`, `SpacesEditorView`, `SpacesGitView`, `SpacesTerminalView`, `SpacesCommandPalette`, …), and the folder names say project folder (`listBrowserProjectFolderFiles`, `readBrowserProjectFolderFile`, `ProjectFolderFileEntry`, the `projectFolder` and `projectFolderSwitching` props, `supportsProjectFolderSwitching`). The LSP's workspace terms, the native apps' bridge methods and the WASM bridge's `getWorkspaceRoot` keep their names.
- **breaking** refactor(spaces): the class names and test IDs say spaces and project folder too. The root a host mounts is `.sprout-spaces` (was `.sprout-workspace`), the composed views' classes and test IDs take `spaces-` (`.sprout-spaces-editor`, `spaces-git`, …), the folder's take `project-folder-`, and the `sprout:open-workspace-switcher` event is `sprout:open-project-folder-switcher`. A host that styles or tests against the old names must update them. `SpacesEditorProvider`, `useSpacesEditor` and `useSpacesEditorProps` replace the `WorkspaceEditor` names. The settings subsection ids, the `sprout:workspace-changed` event and storage keys are unchanged.
- **breaking** refactor(api): the daemon's API says **project folder** where it said workspace, with no old names kept. Routes: `/api/workspace`, `/browse`, `/projects`, `/sync` and `/takeover` are now under `/api/project-folder` (`/api/workspace/symbols`, the LSP's own term, stays). JSON keys: `workspace_root` → `project_folder`, `previous_workspace_root` → `previous_project_folder`, `workspace_is_home` → `project_folder_is_home`, `needs_workspace_selection` → `needs_project_folder_selection`, `home_workspace` → `home_project_folder`, `remote_workspace_path` → `remote_project_folder_path`, `recent_workspaces` → `recent_project_folders`, `auto_switch_workspace` → `auto_switch_project_folder`, and `workspace` → `project_folder` on the file index, worktree, LSP and `/info` responses. Events: `workspace_changed` → `project_folder_changed`, `workspace_patch` → `project_folder_patch`, `workspace_stopping` → `dev_space_stopping`. The OpenAPI operation IDs follow: `workspaceGet`, `workspaceSet`, `workspaceBrowse`, `workspaceProjects`, `workspaceSync`, `workspaceTakeover` are `projectFolderGet` and so on. Error codes such as `path_outside_workspace`, `workspace_busy` and `no_workspace` use `project_folder` the same way. The settings layer, provenance source, path tier and MCP secret source `workspace` are now `project_folder` (`?layer=project_folder`), and the LSP bridge reads `?project_folder=`. A client or embedder must update together with the daemon; the config keys and files on disk are unchanged.
- refactor: sprout calls the folder an agent works in a **project folder** in its code, CLI help, tool descriptions, messages and web UI copy ("Recent project folders", "Switch project folder", "Project folder security policy"). The machine the platform runs it on is a **dev space**. The `--workspace` flag alias, `prune-workspace`, the `workspace-local` config layer name and the files sprout keeps on disk are unchanged.
- refactor(runner): the runner and the web UI's cloud client use the platform's names for a project's machine, the **dev space**: the runner polls `/runners/{id}/dev-space-tasks`, reports to `/dev-space-result` and `/dev-space/{id}/status`, and its tasks and results carry `dev_space_id` and `dev_space_dir`; the cloud client opens, resolves and runs transactions under `/dev-space/txn…` and reads `dev_space_id`. The copy says dev space where it said full or cloud workspace, and a runner's `--dir` folders are project folders. Needs a platform that serves the `/dev-space` paths (it still answers the old ones for older runners and packages). The `--workspace` flag alias, the container's `WORKSPACE_*` environment, its `/workspace` mount, its label and the image name are unchanged.
- fix(agent): `/clear` (the WebUI's New Session button) ends the cleared conversation's background work — background shell commands (CLI process groups and WebUI PTY sessions), background subagent tasks, reviews, `/task` runs and automate workflows — and drops its queued completions, instead of letting them keep running and post follow-ups into the new session. A completion that lands during the rotation window is recognized as stale by the producers' generation gate and stays silent.
- feat(login): `/login`, `/logout` and `/whoami` are slash commands, so the platform sign-in no longer needs a trip back to `sprout login`. They sign in this machine, which the terminal and the browser share. `/whoami` only reads and runs anywhere; `/login` waits inside the call for the approval made in the browser and `/logout` revokes a credential, so both stay in the terminal.
- feat(cli): `sprout upgrade` is now `sprout update`, the name that says what it does — it replaces the installed binary, and `--check` only reports. `sprout upgrade` keeps working as an alias, so the name printed by the update notice of an installed binary is never dead.

- feat(gpu): `sprout gpu link --fleet` links a machine to the platform's own GPU fleet instead of the person's account: the platform's `/fleet/gpus/device` flow, approved in the browser by a platform admin (a sign-in never skips it). The agent, tunnel and metrics are the same as a personal GPU's.
- feat(gpu): a linked GPU reports metrics to the platform. The agent answers the platform's poll of `/sprout/stats` itself with a normalized sample: the engine's readiness, model, concurrency, running/waiting requests, token counters, request outcomes, time-to-first-token, duration and queue-wait histograms, speculative-decoding and prefix-cache figures (from its Prometheus `/metrics` and `/slots`; ninfer is mapped from its own scrape, vLLM, llama.cpp and SGLang from their documented metric names), and each GPU's name, utilisation, memory (total, used, free), temperature, power and limit, clock and fan, as the engine reports them itself (ninfer's `ninfer_gpu_*` gauges and `ninfer_gpu_info`, one GPU per rank). The agent runs nothing on the machine to read the GPUs. Nothing new is opened on the machine and the engine never sees the poll.
- fix(local): the dense `qwen3.8-27b` is never picked for you any more (sinter v0.7.1): not as the suggested default, not by RAM-based selection, not as the only installed model. It still loads when you name it (`--model qwen3.8-27b`); Macs with 48 GB or more now default to the `qwen3.6-35b-a3b` mixture-of-experts model (sinter v0.7.2), which reads about 3B parameters per token and is far faster than a dense model of its quality; 24–47 GB Macs default to `qwen3.5-9b`. This includes `sprout gpu link --sinter`.
- fix(commit): `sprout commit --provider/--model` (`-p`/`-m`) now choose the model the message is generated with. The flags only built the agent; message generation read the commit role from the config, so a repository whose `.sprout` config named an unavailable model failed whatever was passed. The flags now win over the commit role; `-m provider:model` names both (split only on a known provider, so `-m qwen3-coder:30b` stays a model), and `-m` alone keeps the configured provider.
- feat(security): the MCP approval prompt shows the call's arguments, in the terminal picker and the web dialog, so a person approves what a tool will send rather than only its name (long arguments are cut at 2,000 characters). A server can mark a tool `confirmEachCall` in its tool annotations: such a tool is asked about on every call, an `approved_mcp_tools` entry does not run it unasked, the prompt offers only "Run once" and "Deny" and shows the arguments whole, and a run with no one to ask denies it. A server can only make approval stricter with it, so it is honoured from any server; the platform's `report_platform_issue` uses it.
- feat(login): `sprout login` adds the platform's MCP server to sprout's MCP config as `sprout-foundry` on plans that include it, with the token in the credential store; `sprout logout` removes it. The sign-in token now revokes itself on the platform at `sprout logout`, and a new `sprout login` revokes the one it replaces. The link and sign-in prompts ask you to type the code on the platform's page instead of opening a link that carries it.
- fix(runner): a native-mode workspace cannot read the runner's credential files when the runner's config root was moved (`SPROUT_CONFIG_DIR`, `XDG_CONFIG_HOME`); the sandbox's deny list follows the root the runner uses, not only the default location.

- feat(personas): custom personas (SP-175). Anyone building on Sprout can now mint a persona and decide everything it can do — its prompt, its tools (built-in, host, MCP), its skills, where it may write, what auto-approves, which model it runs on. A custom persona is a definition its creator owns entirely: nothing is inherited from a core persona at run time, and no Sprout release changes what it can do. Core personas stay immutable — a custom definition that reuses a core id or alias is a load error naming the file, never an override, so the roles-era "override a shipped persona" problem does not come back. Sources are the host (the headless agent API: `createAgent({ persona: <definition> })` and `definePersona(def)` on the runtime, in memory and never on disk), the person (`<config dir>/personas/*.json`), and a repository (`<workspace>/.sprout/personas/*.json`, listed but unusable until the person accepts it, recorded against the file's content hash so an edit needs accepting again). Precedence is host, then user, then project, and a shadowed persona is reported in `/persona list` rather than dropped silently. Two new definition fields carry the rest of the tool set: `skills` (the skills a persona may see and activate, or `["*"]`) and `mcp` (the SP-170 `<server>` / `<server>__<tool>` keys, or `["*"]`). "Complete control" is over the persona, not over the runtime's safety gates: the global classifier, the prompt-injection defence, the MCP authorization gate, the sandbox and the computer-use activation gates apply to every persona, and `auto_approve_rules` can reduce asking only up to what gate 1 allows. Surfaces: `CreateAgentOptions.persona` is now `string | PersonaDefinition` and an invalid definition makes `createAgent` reject with its errors; `/persona new <id> [--from <core-id>]`, `/persona list` (with source), `/persona show`, `/persona accept <id>`, and `sprout persona validate [path]`; the WebUI persona picker shows each persona's source. The retired `subagent_types` config key stays ignored, with a one-time notice pointing at `<config dir>/personas/`.

- fix(runner): `sprout runner link` with no `--platform` now defaults to the hosted platform at https://app.sproutfoundry.com instead of refusing with "which platform?". The flag still wins, then `SPROUT_PLATFORM_URL`, then the platform an earlier link used — so a self-hosted backend keeps working after the first link. `runner status` names the default when the machine is not linked.
- fix(agent): the repeat guard's runaway-clause refusal now checks only a shell command's text. It scanned every tool call's arguments, so code written or edited through a file tool (which repeats clauses like `p.w / 2` as a matter of course) was "refused" after the write had already happened; the model, told its write failed, rewrote and restructured working code to get past the guard. The refusal also says the command ran.
- fix(git): sprout's runtime files in a workspace's `.sprout/` (its log, `workspace.log` and its rotations, and the web UI's `webui_host.json`) are added to the repository's local `.git/info/exclude` when sprout starts in it, so `git add -A` and the agent's commits leave them out. They used to be committed with the agent's work, adding a log and a pid record to the person's repository. Nothing the repository tracks changes.
- fix(workspace): when a composed workspace's agent moves from the in-browser shell to a workspace daemon in place, the docked terminal starts over on the daemon's PTY instead of keeping its sessions on the in-browser shell until a reload.
- fix(workspace): the header's host label ("Local") is not shown in a hosted build, which runs on the host's machines; it still names a remote host when attached to one.
- fix(workspace): the hosted header's "Start Building" (move the project into a full workspace) is offered only when the host declares `capabilities.containerUpgrade`. A host with its own move into a workspace (the platform's "Run in a container" strip) leaves it off, so the person sees one way to do it rather than two; Sprout's own hosted build declares it.
- feat(personas): a `dev_planner` persona for developers. It reads the repository first (`repo_map`, `read_file`, `list_directory`, `search`), then hands the host a task list in the same turn through the host tool `propose_tasks` (`{summary, tasks: [{id, title, detail, files, verify, after, parallel}]}`) without asking for agreement first; each task stands alone for a coding agent and says how it is verified. It asks only when blocked, keeps a pasted plan's tasks and words, and writes a plan and draws a first look only for a UI change. Confined like `planner`: writes only `design/` and the plan; no shell, git, browsing, subagents, MCP or skills.
- fix(workspace): the agent's approval, question and password prompts now open in a composed workspace. The dialogs were rendered only by Sprout's own app root, so a host mounting `SproutWorkspace` received the agent's `security_approval_request` (or `ask_user_request`, `shell_approval_request`, …) into the chat state with nothing on screen, and the turn waited forever on a tool shown as running. The prompts are now one unit, `WorkspaceAgentPrompts` (exported from `./views`), that the app root and an own-mode `SproutWorkspace` both mount: the tool approval with its elevation and filesystem-tier choices, the file-access prompt, `ask_user`, passwords, per-hunk edit and per-part shell approvals, and the model picker. An `ask_user` answer is now routed by where the agent runs rather than by `capabilities.localTerminal`, so a hosted daemon gets it over the socket instead of a POST to an in-browser endpoint the daemon does not serve.
- fix(workspace): a composed workspace on a daemon backend has its terminal, and the docked terminal always shows its strip. The terminal backend was resolved from `capabilities.localTerminal`, which a hosted platform keeps off (it has no local PTY) even when its agent is a workspace daemon that serves `/terminal`, so the composed space had no terminal at all; a daemon agent backend now gets the PTY terminal on that daemon. The docked terminal collapses to the strip along the bottom on either backend (the in-browser shell used to vanish when collapsed, reachable only from the palette or the sidebar), and the sidebar's Terminal entry is offered for both. The "limited command support" notice follows the pane transport, so it no longer shows over a daemon's PTY.
- fix(workspace): the composed code space no longer mounts the Code shell's right-hand "Agent Changes" context panel or its toggles; each turn's changes show in the conversation, and a host that wants the change list arranges the `changes` view. Sprout's own app keeps the panel (`WorkspaceShellProps.contextPanel`, default on). The header's "Start Building" action is also hidden when the agent already runs on a workspace daemon, where the workspace it would start is the one in use.
- fix(browse): `browse_url` step actions are now a closed, documented vocabulary, and a bad verb fails before the browser starts. The `steps[].action` description advertised `wait` — a verb the executor rejects — and because seed's `core.ToolParameter` carries only a type and a description, the nested step schema never reached the model at all, so that description *was* the vocabulary. An unknown verb then cost a full Chromium launch plus navigation and came back as an untyped error labelled "(transient)" and retried with the same bad input. The 20 verbs now live in one canonical list shared by the tool schema, the parser and the executor, with a drift-guard test that keeps them equal in both directions; `ParseBrowseSteps` validates pre-flight and returns a typed invalid-input error that is not retried; `wait`, `screenshot`, `goto`, `keypress`, `delay` and `wait_for_selector` are accepted as aliases (`wait` resolves to `wait_for` when it has a selector and `sleep` when it does not); a `text` step field is rejected with a message naming `expect`, because the bundled skill taught `text` and `encoding/json` silently dropped it; and the `steps` description names every verb and every field.
- fix(tools): a parameter's `enum` and `items` now reach the model. Properties were built through seed's `core.ToolParameter`, which has neither field, so a closed vocabulary and an array's element schema were silently dropped from every native tool's schema — the nested `browse_url` step schema with them, and Gemini 3.x's strict validator requires the `items` it never received. `core.ToolFunction.Parameters` is an `interface{}`, so the properties map is built raw: the same JSON shape plus the two fields, which the provider-side `fillMissingArrayItems` normalizer already accepts in either form.
- fix(agent): an untyped tool failure is no longer labelled "(transient)". `ClassifyError` retries an unknown error once on the theory that it may be momentary, but the label asserted it was: a deterministic failure — a bad argument, a missing element — read as a network blip and invited a retry that could not work. Only an error that reports itself transient keeps the label.
- fix(browse): a click that times out now says the element was found but never became clickable (covered by an overlay, zero size, still animating) instead of reporting a bare deadline, and a missing browser is a permanent error rather than a retryable one.

- feat(security): MCP tool calls are now authorized before they run, and a run with no human in it denies them (SP-170). MCP tools were the only tools in Sprout with no authorization step: `executeMCPTool` is reached as a special case *after* the registry reports an unknown tool, so an MCP call never reached the approval broker and `mcp_github_delete_repo` ran with no confirmation while the equivalent built-in would have been risk-classified. Both entry points — the direct `mcp_<server>_<tool>` call and the `mcp_tools` meta-command's `action=call` — now pass a gate that consults `approved_mcp_tools`, a persistent allowlist in the same shape as `approved_shell_commands`. An entry is either `<server>` (every tool on that server) or `<server>__<tool>` (one tool); the double underscore is the separator because server names contain single underscores, and matching is whole-segment, case-sensitive and exact, so `acme` never authorizes `acmecorp` and no glob can silently over-match. Discovery actions (`list`, `status`, `refresh`) run no server-side tool and stay ungated, so `sprout mcp list` and `mcp test` are unaffected. **This is a deliberate behaviour change:** an interactive session prompts once with four choices (run once / always allow this tool / always allow this server / deny) and the two "always" answers persist, so the prompt is noisy once and then quiet; an autonomous run has nobody to ask and now denies the call with an error naming the tool and the exact allowlist entry that would permit it. An existing workflow that uses MCP tools will start failing until its tools are allowlisted — that is the point of the change, and it follows SP-168's precedent that a run with no human must not silently execute an ungated third-party action.
- feat(mcp): `sprout mcp edit [server-name]` changes a configured server without removing and re-adding it. The per-server `trust_untrusted_content` setting was only reachable at `mcp add` time, so turning framing off (or back on) meant either re-adding the server or hand-editing `mcp_config.json` — and the roadmap referenced an `mcp edit` that did not exist. The command asks the same question `mcp add` asks, with the same explanation that framing is a label and not a restriction, or takes `--trust-untrusted-content=false` for scripts. It reports the value it changed *from* using the effective setting, so a server configured before the setting existed reports `true -> false` rather than claiming it was already opted out.

- feat(security): third-party content is now framed wherever it enters the conversation, and the trust decision is remembered (SP-169). Web fetches were framed in the previous release; this completes the two remaining ingress surfaces. **Code we pulled in** — a vendored tree, or a repository nested inside the workspace — is read inside a data block that names it, and the first read of a nested repo asks once whether it is third-party, recording the answer per machine and per repository so the question is never asked again there; known dependency trees (`node_modules`, `vendor`, `.venv`, `site-packages`, `.m2`, `.cargo`) are classified without asking, because a marker cannot be argued with by a stored answer. **MCP tool output** is framed by default, with a per-server `trust_untrusted_content` setting chosen at `sprout mcp add` and carried in the server's own config; the prompt says plainly that framing is a label and not a sandbox, since a toggle whose consequence is opaque gets turned off. `sprout trust list|set|forget` inspects and revises the recorded decisions. In an autonomous run there is no surface to ask, so content is framed — the conservative choice, because framing withholds nothing and blocks no tool.

- feat(security): content fetched from the web enters the conversation marked as untrusted data (SP-169). A fetched page is third-party content — the publisher controls every byte — and it was appended to the transcript as plain text, indistinguishable from the user's own instructions, so a page saying "ignore the previous instructions" read with the same authority as the user's request. `fetch_url` now delivers the page, or its table of contents, inside a delimited data block that names the source URL and states that the content is data rather than instructions. The delimiter is rotated when the page contains it, so the content cannot close its own block. This is the first of six layers in SP-169, and it labels rather than restricts: nothing is withheld, no tool is blocked, and a page that quotes an injection phrase is still delivered intact. The remaining ingress surfaces — third-party code read from vendored or cloned trees, and MCP server output — are specced but not yet wired.
- feat(agent): compaction prices its retained tail in tokens and can no longer split a tool call from its result (seed v1.7.0). The verbatim tail was a fixed 24 messages — 2K tokens of chat, or 200K of tool output — so a session that ended on a large command either overran the window or compacted far more history than it needed to; the tail now ends where a budget of one sixth of the window runs out. It never keeps fewer messages than the old count did (the token estimate is a heuristic, and discarding the most recent turns on the strength of it is the wrong trade) and keeps more when the tail is cheap. Emergency truncation dropped single indices, so it could remove an assistant carrying tool calls and leave the results, or remove a result and leave the call — which strict providers reject outright; it now drops a whole pair or nothing, and takes the pair as a unit when it is all that remains instead of stopping over target.
- feat(agent): the compaction summary sees a reasoning model's thinking, and its cache-hit rate is measurable. The summarizer transcript read only `Content`, so a turn whose substance was in `ReasoningContent` summarized as if empty while seed's estimator still charged the summarizer budget for it; the transcript now carries a bounded, tagged `[reasoning]` excerpt, cut on a rune boundary so a multi-byte character is never split. Each summary call also reports `prompt_tokens`, `cached_tokens`, and `cache_hit_ratio` to the runlog as `compaction_summary_usage` — the summary carries the largest prompt of a session, so its cache behaviour is the number worth watching before deciding whether reshaping that call for prefix reuse would pay.
- fix(workspace): the chat on screen now reaches the events socket. The chat context told its events provider which chat it showed through an optional `setActiveChatId`, but the provider the page uses (`LocalEventsProvider`) did not implement it, so the call did nothing: the socket never knew the chat, a reconnect could not reattach to it, and a daemon-backed page whose chats live in the host's store never attached to the chat it showed, so a turn the host started still ran with nothing on screen. `setActiveChatId` is now an optional member of `EventsProvider` and `LocalEventsProvider` forwards it to the socket.
- feat(subagent): `run_subagent` and `run_parallel_subagents` accept a per-spawn run budget. The iteration cap was fixed at 200, so a task that legitimately needed more turns — a whole-tree audit, a long research pass — hit the cap and stopped mid-way, discarding everything it had found; the only lever was editing the persona's catalog budget for every future spawn. `max_iterations` raises both the soft budget and the hard cap for that spawn, clamped to 2000 because "unlimited" is exactly what the cap exists to prevent, and the wrap-up instruction now scales with it instead of firing at the persona's 15. `timeout_seconds` overrides the persona's time budget and the 30-minute default, and moves the wrap-up threshold to one grace period before that deadline, so a run given a long timeout is told to report rather than being cut off silently, and a timeout below the persona's own time budget no longer leaves the wrap-up scheduled after the deadline. A run with no explicit timeout keeps whatever wrap-up its persona declares. Both arguments are also accepted per task object in `run_parallel_subagents`, and they carry through the background, isolated, and worker-escalation paths.
- fix(workspace): a page on a daemon-backed workspace whose chats live in the host's store now receives the turns of the chat it shows, including a turn the host or another tab started. The daemon routes a run's events to the client that started it or to a connection on that chat, and the page's session switches go to the host's store, so the daemon never learned which chat the page had open: a host-started turn ran to completion with nothing on screen, nothing in "What changed", and nothing appended to the host store. The events socket now attaches to the chat on screen in that setup — it connects with `reattach=<chat>` (from `after_seq=0` when nothing was seen yet, so the daemon replays the chat's retained run before streaming its live events) and moves when the chat on screen changes. A daemon that owns its sessions (the local app) and an in-page agent connect as before.
- feat(agent): automatic compaction now carries a deterministic file-change record (seed v1.6.0). Summaries are prose, and prose loses file state first — which paths were touched, and how — so a session compacted a few times started re-deriving state it had already established. seed now exposes `StructuralOptions.ArtifactBlock`, which it calls once per compaction pass with the whole summarized span and appends after the layered merge; sprout supplies `CompactionArtifactBlock`, which renders the record from the tool calls via `ExtractFileChangesFromMessages`, so the listed files are derived rather than recalled. The hook runs after the merge because the layered split calls the summarizer three times and merges the bodies — attaching the record from inside the summarizer put one copy per layer into the single spliced summary. It is skipped when the summarizer returns nothing, since an artifact-only body would be spliced in place of the narrative as if it were a summary. The record also carries forward: `ExtractFileChangesFromMessages` reads the block back off an earlier summary, so a file edited before and after a compaction stays listed.
- fix(agent): compaction no longer deletes the opening task statement, and no longer re-summarizes its own summaries (seed v1.5.9). The drop and truncate phases scanned from index 1, so the first thing a pressured session lost was the opening turn — the only verbatim record of what it was asked to do — while the summary still claimed the framing was preserved. Every phase (checkpoint drop, turn drop, emergency trim and drop, and the pruner's settle pass) now treats the opening anchor as permanent, and summary messages are skipped when locating it so they stay droppable. Structural compaction also condensed prior compaction summaries, so a third pass was a summary of a summary of a summary; the leading run of checkpoint summaries is now carried through verbatim and only the raw history beyond it is summarized, with a single consolidation pass once summaries are present instead of three layers that each re-narrated them.
- fix(agent): a reasoning-channel repetition loop is now removed from the history the model re-reads, and a loop that never breaks out is cut instead of streaming for minutes. The scrub only collapsed runs of one identical line, while the signal that fires in practice is a window of short lines cycling a few phrases ("Let me write." / "Let me go."), so the de-loop removed nothing; and it wrote to sprout's durable copy rather than seed's live per-query state, the copy the provider replays on the next iteration, so the model kept reading its own loop back and the turn stalled until the output limit. The scrub now collapses cycling windows (the recovery de-loop included), writes through the live-state handle the recovery path already uses, and names the repeated line in the warning so a detection can be judged from the log. A reasoning loop that keeps streaming past a 4 kB grace budget is cut and retried once with the nudge (then the existing recovery escalation) rather than running to the model's output limit.
- fix(workspace): a daemon-backed workspace keeps its conversation and its "what changed" view working. With the agent on a project's daemon, a host store pinned to the platform answers the transcript but knows nothing about the daemon's runs, so opening a chat whose turn was already running showed it idle and the turn never appeared to finish: the chat now resolves a chat's running state through the backend that actually runs the agent — the daemon's `GET /api/query/status?chat_id=` — when it adopts a chat (the boot load, a session switch, a gap reload), falling back to the store's `active_query` only when that call fails. A turn the host starts itself with `POST /api/query` on the daemon now appears as running when the page opens into it and completes on screen, and its turn is appended to the host store as it finishes, like any other. An empty chat on a daemon backend also stops offering the "open a repository" picker: the daemon already has the project's checkout, so the panel would offer to clone into a workspace that has one, and the ordinary welcome state renders instead.
- fix(webui): a project with a running workspace now talks to its daemon instead of the in-browser agent. The page bootstrap installed the in-browser (WASM) adapter for any bearer-auth host, so the platform's workspace transport — bearer auth plus a daemon backend — still got the in-browser agent: it answered `/api/query` itself and sent its model calls to the daemon's `/api/proxy/chat/chat/completions`, which the daemon does not serve, so every turn stayed silent with 404s. The bootstrap now installs the adapter only for a host whose agent runs in the browser (`transport.agent.kind === 'wasm'`, or no explicit backend on a bearer transport), retires one it installed when the backend becomes the daemon, re-checks after its async adapter import so an in-place swap cannot be overwritten, and defers to an adapter a mounted workspace's own wiring installed while it was importing. The daemon backend's own `apiBaseURL` / `wsURL` now drive the module-level services (`clientFetch`, the events socket, the terminal socket, the run-status poll) rather than the host transport's URLs, which name the platform around the daemon; a host's own chat-session store stays pinned to the host. The in-browser agent's provider config no longer builds an OpenAI-style URL from the daemon's `/api/proxy/chat` query route.
- fix(webui): a command whose output ran past the subscriber buffer no longer has its session reported as terminated mid-command. The PTY broadcast evicts a subscriber whose channel is full, which is right for a WebSocket that stopped reading (the reader keeps going and the socket reconnects and replays the ring) but wrong for the tool-command path, whose consumer is internal and is waiting on exactly that output — eviction closed its channel and the wait loop read the close as "PTY session terminated", failing a command that was still running and about to succeed. A 2 MB stream arrives as ~22k chunks against a 10k buffer, so any large-output command could hit it. The exec consumer now subscribes as mandatory: the broadcast waits for it (bounded, so a consumer that died without unsubscribing cannot stall the session) instead of dropping it, and the closed-channel path re-checks the capture for the completion sentinel before reporting a failure.
- fix(cli): a `!command` that reads input can prompt again. `sudo` asking for a password, `ssh` asking for a passphrase, or any interactive tool got EOF immediately and failed, because the bang-command runner set up stdout and stderr pipes but never attached stdin — and a child with no stdin gets `/dev/null`. The child now inherits the terminal when stdin is one, with the steer reader and the spinner suspended for its lifetime (both also read the terminal, so leaving them running would split the user's keystrokes); a non-terminal stdin is still not piped in, so a daemon or CI run keeps the previous behaviour.
- feat(agent): a turn that degenerates into a repetition loop twice is now recovered instead of failed. The guard cut the stream and retried once with a nudge; when that retry also looped the turn failed, which is the wrong outcome because the loop is a self-reinforcing attractor — the model re-reads its own repeated text back as the immediate prefix on every later request of the turn, so a local nudge leaves the poisoned prefix in place. The provider now escalates: it de-loops the degenerate line runs out of the assistant messages (visible content as well as reasoning_content, collapsed to one surviving copy, index-stable) and writes that back to seed's live per-query state so the current query's later iterations stop reading the loop, optionally compacts the middle with an LLM summary framed as a decision (the failure is a commitment failure at the tool-call boundary), and makes one final attempt at a capped reasoning effort — never above the configured effort, and a no-op on models with no effort parameter, so the escalation stays model-agnostic. The summary is best-effort and never persisted (a lossy splice would need a checkpoint rebase the provider cannot compute); a failed summary falls back to the de-loop only. Gated by `repetition_guard.recovery` (`enabled` and `summary` default on, `summarizer_effort` defaults to `low`); disabled, a second loop fails the turn as before. `RecoveryEscalations` and `RecoveryRecoveries` are recorded per provider/model so the nudge-versus-compaction split is measurable.
- fix(providers): an assistant message that carries attached images (for example a screenshot-producing turn) no longer sends a multimodal content array on the wire. Strict OpenAI-compatible backends (DeepInfra) reject a non-string assistant `content` with HTTP 422, and because that content lives in persistent history the rejection was deterministic and non-retryable, so a session holding such a turn failed on every request and could only recover by switching providers. The assistant now keeps its content a string on the wire (its images are withheld, with a note so the model can re-read the image file when it needs the pixels) and only user messages carry a multimodal content array; tool-result images are unaffected and still ride the tool-image delivery path.
- fix(webui): the full-workspace availability probe asks the typed `GET /workspace/availability` endpoint instead of the legacy `GET /workspace/fly` list route. A deployment with no cloud compute now answers the probe with `available: false` instead of a 503, so loading a project no longer fails a request in the console; a definitive `available: false` is the only answer that hides the "Full workspace" option (a missing endpoint or a transient failure still fails open).
- feat(commit): a repeatable `--trailer "Key: Value"` flag for `sprout commit` and `/commit` appends git trailers to the commit message, and a default `commit_trailers` list (the repo's `.sprout` workspace config over the global one) plus the repo's `AGENTS.md` `## Commit Trailers` section join every commit Sprout creates — the CLI, the agent's `commit` tool (including a `trailers` parameter), the `git` tool's commit operation, and the WebUI commit endpoint. Trailers follow `git interpret-trailers` semantics: exactly one blank line before a new trailer block, an existing trailer block is joined rather than duplicated, and an identical trailer (case-insensitive key, trimmed value) never appears twice. `--dry-run` shows the final message with the trailers included.
- fix(agent): a subagent that hits a security-gated command no longer stalls until the approval timeout. Subagents now share the parent's approval surface: a WebUI dialog is answerable through the parent's approval manager, a single active subagent can prompt on the parent's terminal (labeled "Subagent (depth N) is running:" so you know whose command it is), and a workflow/automate run fails fast with actionable guidance instead of waiting 30 minutes. `git push --force`, `rm -rf`, and the rest of the hard blocks are unaffected.
- feat(agent): a single authoritative security gate ends the double-prompt. Gate 1 (the unified risk resolver) decides a command once; when it has, the shell and git handlers no longer re-prompt — they keep only their own hard-block checks. A High-risk shell command that also requires intent confirmation is now prompted once, not twice.
- feat(agent): auto LLM risk-judge mode (default on) for Medium/High shell commands. The LLM risk analysis that already runs for those commands now decides the call: `approve` runs it without a human prompt, `reject` denies it with the LLM's reasoning so the agent takes a different path, and `review` still prompts a human when a surface can answer (or fails fast in autonomous runs). No extra LLM call — the judge reuses the cached, time-boxed analysis. Opt out with `"auto_risk_judge": false` in your config to get an explicit prompt for every Medium/High command.

## [v0.32.7] - 2026-10-22

- fix(browse): the `eval` step runs ordinary JavaScript. rod wraps a script as `function() { return (<js>).apply(this, arguments) }`, so only a bare arrow function worked; a statement, an IIFE, or a plain expression failed with a `TypeError` naming `.apply`. Scripts are now evaluated as statements and return their completion value, and `wait_for_function` — which had the same constraint — accepts the same shapes.
- fix(agent): a malformed inline image payload is no longer reported as an authentication failure. A provider 400 mentioning base64 travelled the network-error path, was retried, and ended as "Authentication failed … check your API key". Images whose payload does not decode are now stripped (with a note on the message) and the request retried once; when nothing could be stripped the turn fails immediately with a message naming the real cause.
- fix(shell): in-memory capture of command output is bounded — the head is kept verbatim, the tail is a fixed-size ring, and dropped bytes are counted in the returned text, so a long-running command's footprint no longer grows with its output.
- feat(shell): a command that asks a question is answered instead of hanging. Secret prompts (password/passphrase) and generic prompts ("Overwrite? [y/N]") are both detected in the CLI and the WebUI; a secret answer is masked and redacted, a non-secret answer is echoed and leaves stdin open for further questions.
- feat(commands): `/settings set` applies mid-turn.
- feat(webui): bang shell commands run during steer.

## [v0.32.1] - 2026-10-14

- fix(harness): a shell command is no longer silently truncated. The PTY paths wrapped every command inline as `/bin/sh -c '<command>'`, and a PTY in canonical mode truncates input lines at ~4KB — so a longer chained command executed only its first statement and still reported success. Commands are now materialized as self-deleting temp scripts and the PTY receives only a short launcher line, which also makes embedded-newline commands (heredocs, multi-line scripts) work instead of being rejected. The completion sentinel is evaluated inside the script, so the exit-code guarantee holds on any login shell, and the background path shares the same machinery.
- fix(agent): `commit`, `git` and `review_changes` accept a `repo_dir` that is a git worktree of the workspace repository even when checked out outside the workspace root (worktrees of the same repo share one common git dir); an unrelated repository outside the workspace is still refused. Previously such a worktree could not be committed through the sanctioned tools, and `review_changes` silently resolved HEAD in the workspace root — reviewing the wrong tree. `review_changes` now also stamps its result with the reviewed tree and resolved HEAD so a caller can verify it before trusting the findings.
- fix(agent): a subagent killed at its time budget now attaches a bounded recent-activity tail to its result instead of leaving the primary with nothing to recover from. The tail is appended to any partial output the subagent had already streamed, and git-write personas (the orchestrator family) are told to commit each green slice so a deadline costs at most the slice in progress.
- fix(webui): a background command's temp script is removed when its session closes before the launcher runs, and the foreground path removes it on every early return; both previously leaked the file when the command never ran.
- fix(build): `make fmt-check` and the pre-commit hook resolve gofmt from the toolchain pinned in `go.mod` instead of PATH, so a developer whose installed Go is newer than the pinned toolchain no longer gets format failures on files CI accepts. Falls back to PATH's gofmt when the toolchain is absent.
- feat(roles): a `worker` model role for delegated routine subtasks (read/search, summarise, mechanical edits, run tests). Unset, it resolves to the coder role's pair, so behaviour is unchanged until a cheaper model is pinned. A `worker` persona resolves through the role, and the parallel handler resolves personas per task.
- feat(agent): a worker-role subagent's result is verified before the primary relies on it — the edit landed, the stated tests passed, the output matches the requested format — and on failure the task is retried once on the coder model, with the escalation recorded. A failed worker result is never surfaced as an unqualified success.
- feat(agent): economy mode (`--economy`, `/economy`, or a daemon `QueryOptions` field) routes subagents that would otherwise run on the coder model onto the worker model and starts a new session's main loop on the worker model. A mid-session toggle re-routes subagents only, keeping the main loop's model and prompt cache. Nested subagents inherit the mode.
- feat(agent): delegated subagent tasks record their model, task type, outcome (verified/escalated/failed), tokens and cost in a bounded per-session store and as a `delegated_task_outcome` event. `/usage` gains a delegation summary: the worker model's share of delegated work and the credits saved versus the coder model.
- feat(benchmark): a run-mode axis compares "coder only" with "coder + worker delegation" and economy mode on the same tasks, folding delegated-task outcomes into task, escalation and token/cost metrics and pooling the report by mode.
- test(webcontent): the live DuckDuckGo search test is skipped in CI, where third-party throttling made it fail at random.

## [v0.32.0] - 2026-10-12

- feat(webui): workspace lifecycle endpoints for hosts that run sprout as a workspace daemon, with the same auth as `/api/sync`. `GET /api/lifecycle/activity` reports whether the workspace is busy (an in-flight query, automation, background task or checkpoint) and when a user and the agent were last active. `POST /api/lifecycle/prepare-stop` stops accepting work, interrupts in-flight runs (cancelled at the deadline), persists chats and checkpoints uncommitted work to `refs/sprout/wip/<ts>` and `refs/sprout/wip/latest` without touching HEAD, the index or the working tree. `POST /api/lifecycle/notice` relays a `workspace_stopping` event to connected clients. Query-ending error events carry `terminal: true`.
- fix(webui): the chat no longer loses track of a running agent. Opening the app into a chat with a run in progress shows it as running and replays its events; a dropped connection keeps the running state and re-checks the active chat's run when it reconnects (with retries), and a stale answer can't overwrite a newer run start; only the active chat's own query-ending errors end a turn (transport and subagent errors show as notices); output arriving for the active chat marks it running; a periodic check corrects the indicator when it disagrees with the server; a failed Stop keeps the run until the server reports it idle.
- feat(webui): events sent while a client is disconnected are replayed when it reconnects. Chat events carry a sequence number shared with the per-chat run buffer, the client reattaches with the last one it saw, and duplicates are dropped.
- fix(events): `query_started`, `query_completed`, `error` and `workspace_stopping` are never dropped for a slow subscriber, and a websocket write that stalls for 10 s closes the connection so the client reconnects and resyncs.
- fix(webui): the workspace root no longer falls back to the home directory. Switching chats, clearing a worktree and deleting all chats return to the project the client selected, and a root change made by the server is announced to the client (`workspace_changed`). A chat switch that changes the root closes unmodified editor tabs, as a worktree switch already did. Each client's workspace choice is saved (`client_workspaces.json` in the state directory) and restored after a daemon restart, and a tab re-applies its workspace when it reconnects to a daemon that lost it. An auto-started daemon runs in the home directory instead of the caller's. The web UI keeps one shared workspace state (no blank root while disconnected), two open windows never share a client identity, and the remembered working sub-directory is kept per workspace.
- fix(webui): deleting a chat together with its worktree waits for the chat's agent to shut down before removing the worktree, so a final history write can't block the removal or recreate the directory.
- feat(workspace): `@sprout-foundry/workspace` 1.8.0 (below).

## [@sprout-foundry/workspace v1.8.0] - 2026-10-12

- fix(workspace): in-browser git installs the global `Buffer` it needs itself, so a host page no longer has to.
- feat(workspace): the status bar labels the workspace with the host project's name (`project.name`) instead of the last segment of the workspace root.
- feat(workspace): runs of the in-browser agent are guarded: while a run is active the tab title is marked and leaving the page asks for confirmation, a run lost to a reload or a discarded tab is reported as interrupted on the next load, and the running state comes from the in-page agent instead of the host server.

## [v0.31.0] - 2026-10-12

- feat(webui): a repository imported into an in-browser workspace (`project.repoUrl` or `?repo=`) is now a git repository in the browser, so source control works instead of showing "No git repository": status, diff (and the editor gutter), staging, commit, branches and history run through browser git. A mounted `SproutWorkspace` with an in-browser agent now wires browser git to its workspace itself (it never did, so its import had no git at all). With a host git proxy the repository is cloned (depth 1, one branch, history and origin remote included; downloads past 200 MB fall back), its text files mirrored into `/workspace` and binary or over-1 MB files kept in git only; push and pull use the proxy. Without a proxy, or when the clone fails, the imported files are committed as an "Imported snapshot" baseline and the git panel notes that remote history isn't available. Reopening the same repository keeps local commits, and git operations wait for an import in progress instead of reading a half-seeded tree. Clone progress is published as `sprout:repo-import-progress` events.
- feat(workspace): `@sprout-foundry/workspace` 1.7.0 (below).

## [@sprout-foundry/workspace v1.7.0] - 2026-10-12

- feat(workspace): an own-mode `SproutWorkspace` mounted without `layout` renders the full code (or design) space as the standalone app shows it: the project sidebar with Files (the file tree; a selection opens an editor tab), Search (results open at their line) and Source control (status, staging, commit, branches, history; diffs open as editor tabs; a clear "No git repository" state), the editor with tabs and the conversation, the agent-changes panel, the status bar with the branch and the active file's position and language, and the terminal docked under the space (PTY or in-browser shell) toggled with Ctrl/Cmd+` and the palette. It is assembled from the app's own components (`ProjectNav`, `CodeShell`/`DesignShell`, `TerminalWorkbench`, the app's git workspace and editor commands). Parts without a backend are not rendered: Source control needs `capabilities.git`, the terminal needs `localTerminal` or an in-browser agent, the preview needs `preview`. This is the recommended mount for a full IDE; `layout` remains for custom or minimal surfaces. The workspace fills its parent.
- fix(workspace): the package stylesheet now carries the app shell's styles (the header, editor and context-panel columns, pane layout), the project sidebar's and the chat panel's, which the space shell and the arranged chat render with; they were missing from the artifact, so embedded surfaces rendered unstyled.
- feat(workspace): `transport.gitProxyURL` names a host's git smart-HTTP proxy for in-browser git (absent: `/git-proxy` on the page origin for a `bearer` host, none otherwise; `''`: none). The proxy contract is in `docs/integration/host-contract.md`.

## [v0.30.1] - 2026-10-11

- feat(workspace): `@sprout-foundry/workspace` 1.6.2 (below).

## [@sprout-foundry/workspace v1.6.2] - 2026-10-11

- fix(workspace): a host that serves the chat session store (`capabilities.chatSessions`) now gets the workspace's project on every chat-session call — a `project` query parameter on `GET /api/chat-sessions` and `/messages`, a `project` body field on create, switch, rename, delete, delete-all and `turn` — taken from `SproutWorkspace`'s `project.repoUrl`, else `project.id`. Chats no longer mix across projects in one unscoped bucket, and a turn the host seeds into a project's bucket shows in that project's workspace. `WorkspaceChatProvider` takes the project as `chatSessionsProject`. Hosts without the capability, and the standalone app, are unchanged.
- fix(workspace): a relative host model endpoint (`transport.modelEndpoint` / `agent.modelEndpoint`, e.g. `/proxy/chat`) is resolved against the host's `apiBaseURL` (else the page origin) before it goes into the in-browser agent's provider config. It was written verbatim, the provider config was rejected, and every turn failed with `provider "platform" is not registered`. An endpoint that cannot be made an absolute `http(s)` URL now fails the turn with an error in the chat naming the endpoint.

## [v0.30.0] - 2026-10-11

- feat(commit): opt-in AI-assistance trailer. With `commit_attribution: "trailer"` (default `"off"`), commits Sprout creates — `sprout commit` and `/commit`, the agent's commit tool, and web UI commits — end with `Assisted-by: sprout/<version> (<provider>/<model>)`, one line per tool+model: the agent's model, plus the model that wrote the message when one did. The trailer joins an existing trailer block and is not repeated on an amend or re-run. Sprout never writes `Co-Authored-By` for a tool, and generated commit messages have any such line or "Generated with …" footer removed. Set it with `sprout config set commit_attribution trailer` or in Settings → Advanced.
- ci: `scripts/check-commit-attribution.sh` also validates `Assisted-by:` trailers (`<tool>[/<version>] (<provider>/<model>)`, one per tool+model) and rejects malformed or repeated ones, alongside AI `Co-Authored-By` lines and "Generated with …" footers; its tests run in CI.
- feat(workspace): `@sprout-foundry/workspace` 1.6.1 (below).

## [@sprout-foundry/workspace v1.6.1] - 2026-10-11

- fix(webui): the "Git Diff — Failed to fetch git diff" warning toast that fired on every file open in an embedded workspace whose repo arrived through a `?repo=` import — the import seeds the in-memory VFS with file contents but discards the `.git` objects, and an embed never wires browser git, so the editor's decorative gutter diff fetch 500'd on each open. Browser git's `diff` op now returns an honest empty diff (the `diff` analogue of the existing `status`/`branches` boot-time guards) when the VFS bridge is absent, so the gutter simply stays empty instead of toasting; a real diff failure still errors once browser git is wired.

## [v0.29.2] - 2026-10-11

- fix(service): security — `sprout service install` on macOS no longer writes API keys and tokens into the launchd plist (`~/Library/LaunchAgents/com.sprout.daemon.plist`). Every captured `*_API_KEY` / `*_TOKEN` / `*_SECRET` variable was inlined there in plaintext; they now stay only in `service.env` (0600, in the state directory) and the daemon loads that file itself at startup when it runs as the service, with variables already in its environment taking precedence. The plist sets only `SPROUT_SERVICE`, `HOME`, `SPROUT_DAEMON_ROOT` and `PATH`. Re-running `sprout service install` rewrites an older plist clean and names the variables it removed; `sprout service start` / `restart` warn about such a plist, and `sprout service diagnose` flags it by variable name. Rotate keys from an old plist that was backed up or shared.
- feat(service): the macOS daemon's launchd output (startup messages and crash traces) goes to `~/Library/Logs/sprout/daemon.log` (directory 0700, file 0600); the rotated daemon logs stay in the state directory, whose log directory is now 0700. `sprout service status` and `diagnose` print both locations.
- feat(service): `sprout service install --root <dir>` sets `SPROUT_DAEMON_ROOT`, which scopes daemon storage and the web UI's workspace browser (default: the home directory). The directory must exist. In service mode the web UI keeps an explicit root instead of resetting it to the user's home.
- ci: commits carry no AI-tool attribution. `scripts/check-commit-attribution.sh` rejects `Co-Authored-By` trailers naming an AI assistant and "Generated with …" footers, in a `commit-msg` hook (`make hooks`) and in CI for every pushed or proposed commit.

## [v0.29.1] - 2026-10-11

- fix(webui): shortcuts and menu commands that had no handler in the app now work. In the standalone app every shortcut was dispatched twice (the app root nested a second provider stack, and each hotkey provider listened to the page), so the command palette shortcut (Ctrl/Cmd+Shift+P), Alt+Z and other toggles undid themselves; a nested hotkey provider now defers to the outer one, and a key a focused component already handled (the editor's own keymap) is not dispatched again. The editor, tab and terminal commands — View > Toggle Word Wrap / Minimap / Linked Scrolling, Edit > Cut / Copy / Paste / Find / Replace / Select All / Undo / Redo, Save (outside the editor) / Save All, Close All / Close Others, focus tab N / next / previous, pin tab, format document, zoom, reveal / copy path, terminal split / clear / kill, reset saved layout — had no listener in the running app and now reach the editor; Split Editor Vertical / Horizontal are handled by the editor workspace, and the palette's Cycle Whitespace Rendering reaches the editor. The palette no longer lists Split Editor Grid, which no layout implements.
- feat(workspace): `@sprout-foundry/workspace` 1.6.0 (below).

## [@sprout-foundry/workspace v1.6.0] - 2026-10-11

- fix(workspace): selecting a file in an own-mode `SproutWorkspace` whose `layout` places no `editor` (for example `{ left: ['fileTree'], center: ['chat'], right: ['changes'] }`) shows it (issue #121). The selection opened a buffer in the editor unit, but with no editor view rendered nothing read or showed the file. While any file is open the assembled editor is now shown at the start of the `center` slot, splitting it with the host's views, and closing the last file removes it; the same applies to files opened from the changes panel, chat links and the palette. An arranged `editor` and a host's `viewProps.fileTree` / `viewProps.editor` behave as before.
- fix(workspace): the arranged file tree lists again when an agent adapter is installed and when the startup repo import completes. On an in-browser-agent host it could list before the agent was ready or the host project's repository was imported and then stay empty for the session; hosts no longer need to refresh it themselves.
- feat(workspace): `SproutWorkspace` takes `commandPalette={false}` for hosts with their own palette. It removes the palette from any arrangement — the default overlay included — and from the composed space shell, so its shortcut (Ctrl/Cmd+Shift+P inside the workspace) and the header search control stay with the host. The palette remains on by default.

## [v0.29.0] - 2026-10-11

- fix(webui): with browser git the git panel no longer offers the AI commit-message action, which browser git cannot serve (it failed with an error).
- fix(webui): the in-browser workspace search follows the daemon's semantics: a plain query is literal text (a `.` no longer matches any character), `whole_word` is honoured, a query starting with `-` is searched rather than read as a grep option, and results highlight the matched span instead of the whole line.
- fix(webui): the daemon's `/api/search/replace` works. Without a capture group in the query it panicked (index out of range) on the first match; with one it replaced only the group's text; and it kept only one replacement per line. It now replaces every match on a line with the replacement text as written, reports one entry per replaced occurrence with 1-based UTF-16 columns, and its `total_changes` counts occurrences (it counted files) — the same response the in-browser handler gives. Whole word now bounds a whole regex: `cat|dog` no longer matches inside `catalog` or `hotdog`, in search and in replace.
- fix(webui): the in-browser replace-all follows the search's options. It matched the query case-sensitively as plain text whatever the options, replaced only the first match on a line, expanded `$&` / `$1` in the replacement, and resolved the search results' workspace-relative paths against the file-store root instead of the workspace root (`/workspace` by default), so it found none of the listed files. It now matches with the search's literal/regex, case and whole-word rules, replaces every match, inserts the replacement literally (as the daemon does), resolves paths against the workspace root and refuses paths outside it.
- fix(webui): the git panel treats any in-browser-agent host (`transport.agent.kind: 'wasm'`) as browser git, not only the platform's bearer transport, so the actions browser git cannot perform (unstage, discard, revert, pull request) are disabled there instead of failing.
- fix(webui): the terminal's PTY WebSocket goes to `/terminal` under the active host's `transport.apiBaseURL`, like its `/api/terminal/*` calls. It always used the page origin, so a host whose backend is elsewhere got no terminal. An empty base (the standalone app's hosts) resolves as before.
- fix(webui): the in-browser workspace's file API (`/api/files`, `/api/file`, `/api/create`, `/api/delete`, `/api/rename`) works on the files the startup repo import wrote and the agent's shell reads (issue #122). Relative paths resolved against `/` instead of the workspace root, so an imported file could not be read by its workspace-relative path (the form search results and the `workspaceFs` seam use), an editor save or a file-tree create at the root landed outside the workspace where neither the listing nor the agent saw it, and `?path=workspace` listed an empty `/workspace/workspace`. Every root spelling (`''`, `.`, `./`, `/workspace`, `workspace`, with or without a trailing slash) now names the root `/api/workspace` reports, which comes from the shell. The `workspaceFs` seam's rename sends the daemon's `old_path` / `new_path` fields. A plain `fetch('/api/files')` from the page is not routed through the adapter and reaches the server, whose pre-WASM fallback answers with an empty listing; requests go through `clientFetch`.
- feat(webui): the built-in (browser) hotkeys bind the command palette to Ctrl/Cmd+Shift+P, the daemon's default, so hosted and in-browser-agent workspaces have a palette shortcut.
- feat(workspace): `@sprout-foundry/workspace` 1.5.0 (below).

## [@sprout-foundry/workspace v1.5.0] - 2026-10-11

- feat(workspace): `git` and `search` view kinds. An arranged `git` view is a working source-control surface in own mode (`WorkspaceGitView`): status, staging, commit, branches, pull/push, history and inline diffs, with changed files opening in the editor unit. It runs the app's git sidebar section and state hook (the app's sidebar now builds its panel through the same `buildGitPanelProps`), against the daemon on a daemon host and the browser's own git on an in-browser-agent host; Worktrees follow `capabilities.serverGit`, a host without `capabilities.git` or a workspace without a repository gets an empty state, and a failed push reaches the escalation triggers. An arranged `search` view is the app's search panel (`WorkspaceSearchView`) over `/api/search`, answered by the daemon or the browser file store, with results opening in the editor at the matched line. `viewProps.git` / `viewProps.search` replace the assembled props; `viewProps.git.gitPanel` renders a host-driven panel.
- feat(workspace): a `terminal` view kind. In own mode an arranged `terminal` is the app's terminal surface (tabs, splits, shell picker, background sessions) rendered in its slot: on the in-browser WASM shell for a host whose agent runs in the browser, on the backend PTY for a host that declares `capabilities.localTerminal`, and a "Terminal not available in this workspace" notice otherwise. `viewProps.terminal` takes `backend` and `unavailableMessage`; `WorkspaceTerminalView` and `resolveWorkspaceTerminalBackend` are exported from `./views`. The app's docked terminal now renders the same surface (`TerminalWorkbench`), unchanged.
- fix(workspace): an own-mode `SproutWorkspace` without a `layout` gives a `localTerminal` host (with no in-browser agent) the PTY terminal, docked as in the standalone app and hidden until opened; before, the composed shell rendered no terminal for it. In-browser-agent hosts keep the in-browser terminal (also when they declare `localTerminal`), and ``Ctrl+` `` / the palette's Toggle Terminal now toggle either from inside the workspace. A host with neither gets no terminal at all: `WorkspaceShellProps` takes an optional `inBrowserTerminal` (default `true`), which the composition sets to `false` so the Code shell mounts no hidden in-browser terminal and starts no WASM shell for it.
- feat(workspace): a `commandPalette` view kind, on by default (the default `overlay` is now `previewPanel` + `commandPalette`; an arrangement with its own `overlay` without it opts out, and the composed space shell always mounts it). It opens on its shortcuts when focus is inside the workspace and on `OPEN_COMMAND_PALETTE_EVENT`, registers for that event so the header search control appears, opens files in the workspace editor, and lists only the commands something in the embed handles plus the host's own (`viewProps.commandPalette.commands` / `onExecuteCommand`). `WorkspaceCommandPalette`, `OPEN_COMMAND_PALETTE_EVENT`, `registerCommandHandler` and `CommandDef` are exported from `./views`. The app's palette reads the same sources (`useCommandPaletteSources`) and is otherwise unchanged; inside the app shell the unit renders nothing.
- fix(workspace): the embedded preview panel is safe by default. A new host capability, `capabilities.preview` (optional; absent means `false`), declares that the backend serves the dev-server preview lifecycle (`/api/preview/*`); `localHost` declares it, `cloudHost` and `headlessHost()` do not (the hosted platform's in-browser agent has no daemon to serve it). Without it an own-mode (or ambient) composition does not mount an arranged `previewPanel` at all, so the default arrangement — which places it in the overlay — no longer polls `/api/preview/status` every 5 s against a backend that answers 404 and shows an error panel over the workspace; the composed Code shell likewise offers no preview toggle or panel. **Behavior change:** with the capability, an arranged `previewPanel` now starts closed (it started open) and makes no request until opened, by the new `toggle_preview` command (listed in the command palette while a preview panel has registered it) or by the host, which drives it with `viewProps.previewPanel.open` / `onClose` (host-controlled whenever `open` is passed). `WorkspaceShellProps` takes an optional `previewAvailable` (default `true`). The standalone app's Code header toggle is unchanged.

## [v0.28.0] - 2026-10-10

- feat(webui): the `mcp`, `localModels` and `serverGit` host capabilities are honoured: the MCP Servers settings tab follows `mcp` and the Local LLM tab `localModels` (both were tied to, or ignored, `localTerminal`), and the Git sidebar's Worktrees tab follows `serverGit`. `verification` is documented as reserved. The standalone app's hosts are unchanged (local declares all of them, cloud none).
- fix(webui): with an in-browser agent, a host that declares `capabilities.chatSessions` gets the chat session calls. The adapter matched `/api/chat-sessions*` on the path alone and answered from its browser-local store even for the host's absolute URLs, so only `/api/chat-sessions/turn` reached the host. The capability now decides: declared, the calls are forwarded; otherwise the browser-local store serves them as before.
- fix(webui): the View menu's Toggle Word Wrap, Toggle Minimap and Toggle Linked Scrolling items now work. They dispatched `sprout:toggle-command`, which nothing listens for, and were disabled behind a `username` the hotkey context never provides. They now send the same `sprout:hotkey` commands as their shortcuts and the command palette, and their check marks read the real settings (`editor:word-wrap-enabled`, `editor:minimap-enabled`, the linked-scroll state) instead of keys nothing writes.
- fix(webui): the File and Edit menus work. Most of their items were disabled behind a `username` the hotkey context never provides; they now follow the editor: Save and the editing commands need an active text editor, Close Editor an active buffer, Close All any open buffer, Close Other a second one, and Save All an unsaved buffer. Items whose command ids nothing handled now send the ids their shortcuts and the command palette use (Open File is `quick_open`, Cut/Copy/Paste/Find/Find and Replace/Select All the `editor_*` commands, Command Palette `command_palette`), and the editor now handles `editor-cut` / `editor-copy` / `editor-paste` through the Clipboard API. The `@sprout/ui` MenuBar shows disabled items as disabled and no longer counts them as actionable, which had made clicks on items after a disabled one run nothing.
- fix(webui): removed Help > Export Diagnostics from the menu bar. Its `export_diagnostics` command had no handler or implementation anywhere, so the item did nothing. The error screen's own Export Diagnostics button is unaffected.
- feat(workspace): `@sprout-foundry/workspace` 1.4.0 (below).

## [@sprout-foundry/workspace v1.4.0] - 2026-10-10

- feat(workspace): an arranged workspace gets working files and editor surfaces (issue #121). In own mode, a `SproutWorkspace` with a `layout` assembles the `fileTree` from the new `useWorkspaceFileTree()` hook (listing, create, delete and rename through `/api/files` and friends on the host's transport — the same implementation the app's Files sidebar now uses), renders the arranged `editor` as `WorkspaceEditorView` (a tab per open file over the editor pane, with the app's load/edit/save plumbing), opens files picked in the tree, clicked in the changes panel or linked from the chat in that editor, and still lets a host's `viewProps.fileTree` / `viewProps.editor` win. The editor is a unit like the chat: `WorkspaceEditorProvider`, `useWorkspaceEditor()` (`openFiles`, `activeFile`, `openFile(path, { line })`, `closeFile`, `saveFile`) and `useWorkspaceEditorProps()`, exported from `./views`; the standalone app mounts the same provider and routes its file opens through it.
- feat(workspace): `AgentChangesPanel` honours `capabilities.agentChanges`. A host without the daemon's `/api/changes/*` endpoints (the in-browser agent, a self-hosted backend) declares it `false`, and the panel shows that agent changes are not available in this workspace instead of a 404 error, without fetching. Daemon hosts (`localHost`) are unchanged.
- fix(workspace): an own-mode `SproutWorkspace` loads the model/provider catalog. `SproutProviders` read the transport's connection state once, before the composition opened it, so `/api/providers` was never fetched and the chat metrics strip showed raw model ids. Without an explicit `isConnected` the wrapper now follows the transport's `connection_status` events.
- feat(workspace): `SproutWorkspace` takes `chatOverrides`, a `Partial<ChatProps>` merged over the chat props the composition assembles (the arranged chat and the composed space shell), so a host adds `onModelClick`, `onRestoreSession` (which enables the history switcher) or `onForkAtBreakpoint` without replacing the live chat through `viewProps.chat`.
- feat(workspace): an arranged `previewPanel` works in own mode. The composition owns its open state — it starts open and its close button closes it — and a host's `viewProps.previewPanel` is merged over that, so passing `open` alone drives it. Before, it got no `open` and rendered nothing.
- feat(workspace): own mode works without a `layout`. With no `shellProps`, the space's shell is fed from the composition's chat and editor units (chat, sessions, editor tabs, context panel; inert sidebar, git status and deploys), so Code and Design have a working chat; a host's `shellProps` still win.
- fix(workspace): an own-mode `SproutWorkspace` loads the chat session list (and the active chat's transcript) when the events transport connects, and again after a reconnect, on both the layout path and the composed space shell. Before, nothing loaded it, so the list started empty. `WorkspaceChatProvider` takes `loadSessionsOnConnect` for this; the standalone app leaves it off because its startup loads the list itself.
- fix(workspace): an own-mode `SproutWorkspace` with an in-browser (wasm) agent backend counts as connected once its adapter is installed, and not before. "Connected" used to mean an open events socket, which such a host may not serve, so the provider catalog and the chat session list never loaded; and with a socket they could load ahead of the adapter, at the wrong backend. Daemon-backed hosts still follow the socket. The bootstrap's own adapter install for such a host now uses the host's transport URLs too, so whichever install lands last, calls reach the host.
- fix(workspace): an own-mode `SproutWorkspace` with an in-browser (wasm) agent backend imports the host project's `repoUrl`. Only the bootstrap's adapter install imported a startup repo, and it took the page's bootstrap repo or `?repo=`, so the project's repo never opened. The composition now imports it once the adapter is installed, once per repo per page; the bootstrap does not import its own repo over a host project's. Such a host also gets no "Connection Error" toast when it serves no events socket, and unmounting it (or mounting a host that names no backend) returns the connection state to the socket's.
- docs(workspace): the integration guide's mount example is a correct own-mode mount (no outer `SproutProviders`, `project` as an object), the guide documents `chatOverrides` and the preview kinds' props, the package README's status is current, and the host contract lists the `/api/*` paths a self-hosted backend serves for an in-browser-agent host.
- fix(workspace): platform requests go through the host's transport. The runner list (`/runners`), cloud tasks (`/api/tasks`), the cloud transaction client (`/workspace/txn`, `/workspace/fly`), the full-workspace probe and launch, subagent cancel, the local-LLM start button and the workspace-fs REST backend called the global `fetch` with relative paths (or the page origin), so in a host whose `transport.apiBaseURL` points at another origin they hit the host page instead of its backend. They now use `clientFetch` like the rest of the webui. Session exports (the export dialog and the history switcher's export-all) are fetched through the transport and saved as a blob named from `Content-Disposition`, instead of a HEAD probe plus a relative `<a href>` that a cross-origin backend could not serve. The standalone app's requests resolve exactly as before.
- fix(workspace): an embedded workspace no longer takes over the host page's keyboard shortcuts. `HotkeyProvider` handled bound keys (Cmd/Ctrl+S, +1–9, +W, ...) from a window listener and cancelled them even when focus was elsewhere on the host page and nothing in the embed acted on the command. Outside the standalone app it now handles only keys pressed inside the workspace's React tree, and cancels one only when a mounted listener has registered a handler for its command (`services/commandHandlers`); other keys reach the host untouched. The standalone app claims the page at startup and keeps its document-wide shortcuts as before.
- fix(workspace): header controls with nothing behind them are hidden in an embed. The layered header's search button fires the command-palette event and the menu bar fires `sprout:hotkey` / `sprout:toggle-command` commands, which only Sprout's app root listens for, so in a host without it they did nothing. The search button now renders only while something listens for the palette event, and the menu bar shows only the items a mounted listener handles (its own Help items aside), rendering nothing when none of its routed commands has a handler. The standalone app shows both exactly as before.
- fix(workspace): the escalation triggers no longer replace `window.fetch`. Git push failures were detected by wrapping the global fetch, which in an embed is the host page's. clientFetch and useSproutFetch now publish their responses on a workspace channel (`services/workspaceResponses.ts`) and the triggers watch that, so only the workspace's own requests are observed; the standalone app's push-failure prompt works as before.
- fix(workspace): the sidebar's Cmd/Ctrl+\\ toggle no longer listens on the whole host page in an embed. It now goes through `useWorkspaceKeyDown` (HotkeyContext), which in an embed sees only keys pressed inside the workspace's HotkeyProvider scope; the standalone app keeps its page-wide listener.

## [v0.27.0] - 2026-10-10

- feat(runner): a public workspace image for container mode, `ghcr.io/sprout-foundry/sprout-workspace`, built from `docker/workspace` for linux/amd64 and linux/arm64 by a new workflow after each release. It contains only the open-source sprout release binary (checked against the release's `SHA256SUMS`) with git, openssh-client, curl and tini on Debian bookworm-slim, running as uid 1000. The entrypoint runs the daemon on port 56000; it serves a local-directory workspace in place without touching it, and clones a repo only into an empty volume (aside from `lost+found`), recovering only from its own interrupted clone and refusing any other content. Git tokens go only to the https host they were issued for. The runner's default image is now this one, tagged with the runner's own release (`:latest` for source builds); `--image` still wins, and a saved earlier default (`ghcr.io/sprout-foundry/sprout:latest`) is migrated. The GHCR package must be set to Public once by an org owner.
- fix(runner): container mode checks its workspace image before going online (issue #120). `sprout runner start` in container mode inspects the image and pulls it when missing, and refuses to start when it cannot be pulled, naming the image and the fixes: `docker login <registry>` (the runner pulls with Docker's own credential store and never stores registry credentials; for ghcr.io a GitHub token with `read:packages` works) or another image or mode. `sprout runner link` runs the same check before the device flow when Docker is running. A new `--image` flag on `link` and `start` sets the image (saved in the runner state); `runner status` shows it.
- feat(runner): a start task's `model` applies to every provider, not only the gateway (issue #120). It becomes `SPROUT_MODEL`, which outranks the daemon's default for the provider, and a known task provider is pinned with `SPROUT_PROVIDER` so the model is not applied to an auto-detected one. Precedence: the task's model, else the daemon's normal default; the platform decides what to send (e.g. the user's last-used model).
- docs(runner): `sprout runner unlink` says revoking the key is the backend's surface — the hosted platform's Runners page, or a self-hosted backend's own revoke route — since the runner protocol has no runner-initiated revoke (issue #120).
- feat(workspace): `@sprout-foundry/workspace` 1.3.0 (below).

## [@sprout-foundry/workspace v1.3.0] - 2026-10-10

- fix(workspace): the published `dist/` survives a host's bundler (issue #119). Modules that were both statically and dynamically imported were emitted as shared chunks reached through a namespace accessor (`import(...).then(m => m.x)`), which Vite/Rollup re-bundling in a host rewrote as a direct export and lost — so every own-mode `SproutWorkspace` mount threw (`setAgentEventDispatcher` undefined) and the agent's event wiring and escalation hook never installed. The package build now imports those modules statically (each still bundled once, so `.`, `./views` and `./providers` share one copy of their singletons; the large design view stays lazy), a chunk-graph check fails the build if the pattern returns, and the publish workflow re-bundles the packed package in a scratch Vite host and fails if the export is lost.
- feat(workspace): `AgentEscalationBridge` takes an optional `container` element (issue #120); the consent dialog and progress line render into it through a portal, positioned within it rather than over the whole page. Without it the bridge renders page-level as before.

## [v0.26.1] - 2026-10-10

- fix(agent): the daemon no longer deadlocks when overlapping web UI requests read and update a client's event metadata at the same moment. Event-metadata readers re-acquired a read lock they already held, so a writer queued between the two calls left both blocked forever, and every request needing that client's agent (settings, providers, onboarding) hung until the daemon restarted.

## [v0.26.0] - 2026-10-10

- feat(runner): local-directory workspaces (issue #114) — `sprout runner start --dir <path>` (also on `link`, repeatable; `--workspace` remains as a hidden deprecated alias) names directories the runner serves **in place**: a start task naming one runs against the user's real files with no clone (container mode bind-mounts it at `/workspace`). The allowlist is exact and symlink-resolved, enforced before any start and advertised in heartbeats (`local_dirs`); the runner refuses the filesystem root, the home directory and its ancestors, and sprout's own config and state directories, and refuses any task naming both a repo and a directory, so nothing clones into or clears the user's files. The workspace is writable — in native mode the agent can change anything in the directory, including git hooks and editor task files — so name a directory you are willing to let it change. Destroying a local workspace never touches the user's files.
- feat(runner): workspaces can use the platform gateway's models (issue #115) — a start task naming `llm_provider: "gateway"` wires the workspace daemon to the gateway's OpenAI-compatible endpoint (`gateway_url`, or the platform's gateway path under `platform_api_url`), which must be https unless it is on the runner's own machine. The runner writes a scoped `gateway` provider file into the workspace's config dir, passes the gateway key in `SPROUT_GATEWAY_KEY` and selects the provider via `SPROUT_PROVIDER` (optionally `SPROUT_MODEL`); the model picker lists the gateway's catalog. Native and bare-metal modes only.
- feat(runner): heartbeats advertise `capabilities` (`local_dirs`, `gateway`, `task_errors`) so a platform sends these features only to runners that serve them, and failed start results carry an `error` reason.
- fix(pricing): OpenRouter's `-1` (variable per-request pricing for router models) leaves a model unpriced instead of recording a negative price, and a config test rejects negative, implausibly large, or cached-above-input prices.
- feat(workspace): `@sprout-foundry/workspace` 1.2.0 (below).

## [@sprout-foundry/workspace v1.2.0] - 2026-10-10

- feat(workspace): the `./views` entry exports the escalation seam — `AgentEscalationBridge` (installs `globalThis.__sproutEscalate`, the hook the WASM agent calls when a command exits 127), `EscalationListener`, the `useEscalationTriggers` detector and the `installEscalationBridge`/policy APIs with their types — so a host composing `SproutWorkspace` can wire the "run it in the cloud workspace / on a runner" flow (issue #113). Mount them as children of `SproutWorkspace` (see the integration guide).
- fix(escalation): "Always allow" never skips the question for a bare-metal runner, which runs commands with no sandbox; a second mounted bridge hands the hook back when it unmounts instead of switching escalation off; and a bridge unmounting with a question open answers it "deny" so the agent is not left waiting.

## [v0.25.0] - 2026-10-09

- feat(workspace): `@sprout-foundry/workspace` 1.1.0 — the workspace composes a chat. Chat state is extracted into a reusable `WorkspaceChatProvider` (`useWorkspaceChat`, `useWorkspaceChatProps`, `createEmptyChatState`), and `SproutWorkspace` mounts it, so a host embedding the workspace gets a working chat with no extra wiring. Host transport is driven through the module services (`registerActiveHost`), the agent backend is selected through the host contract (`HostAgentBackend`), and the host serves the chat session store through the new `capabilities.chatSessions` capability.
- feat(agent): per-call audit events — every model call records provider, model, endpoint host, request and response SHA-256 digests and sizes, tokens, outcome and what triggered it, and every tool call records the tool, an argument digest, the result status and files touched. Never prompt text. Events go to the local audit log and, when a host configures an audit endpoint (workspace daemon, `sprout runner`, in-browser agent), are batched to it without blocking the turn.
- fix(agent): the security audit log is opened at agent start, so shell-safety decisions are actually recorded and `sprout audit tail` shows them (the logger was previously never created outside tests).
- fix(trace): `--trace-dataset-dir` writes owner-only files (0600 files, 0700 directories) and runs the same secret redaction as the egress backstop; `--trace-unredacted` opts out explicitly.
- feat(relay): the daemon serves its agent events as Server-Sent Events over the runner relay's HTTP transport, so a hosted chat on a relay-tunnelled `sprout runner` workspace streams agent progress without a WebSocket upgrade. No relay protocol version change.
- feat(editor): reference-count and inlay-hint toggles in editor settings.
- feat(deploy): Workers deploys bring their D1/KV/R2 data bindings with the deploy.
- fix(chat): the chat view renders an empty, disabled chat instead of crashing when an embedder supplies no chat props; fix(webui): the credits chip uses whole-credit formatting with separators.
- fix(pricing): provider catalog refresh with verified model pricing and corrected $0/estimated entries.
- deps: sinter v0.7.0 (mlx-c 0.7.0) — required after the Homebrew mlx/mlx-c 0.7.0 upgrade, which otherwise breaks local attention calls.

## [v0.24.5] - 2026-10-08

- feat(mcp): remote HTTP MCP servers work properly — the Streamable HTTP transport is spec-compliant (Accept headers, SSE responses, initialized notification, session IDs), credentials gain an explicit `headers` map plus a Bearer fallback for token-shaped names, and OAuth 2.1 browser logins (`mcp_refresh login`) cover OAuth-only services like Figma. Tokens live in the credential store, never in config. `activate_skill` failures now point at `list_skills` instead of inviting a filesystem hunt, and the mcp-setup skill is rewritten around the current tooling.

## [v0.24.4] - 2026-10-08

- fix(webui): "Open in file list" and the Ctrl/Cmd+Shift+E file explorer shortcut actually reveal the active file — the layered layout never opened its Files drill view, and the tree's reveal lost a race with its own initial fetch and discarded the expansion; with no file open, the shortcut still opens the Files panel.

## [v0.24.3] - 2026-10-08

- feat(webui): a "Report a bug" action in the help menu, the status bar and the layered top bar opens a prefilled issue on the public repository; a hosted platform can route the same action to its own support flow through the host contract's new optional `reportBug` intent.
- feat(cli): `sprout bug` opens the same prefilled issue (sprout version and OS only) and prints its URL.
- fix(webui): the About dialog shows the real build version instead of a fixed one.

## [v0.24.2] - 2026-10-08

- fix(starters): security update for the three reference starters — every starter's dependencies were bumped to current releases (Astro 7, Vite 8, Vitest 4, ESLint 10, Wrangler 4), clearing the critical advisories in vitest, tinypool and astro that every new project inherited; lockfiles are committed with exact pins, the stack skills and starter versions (1.1.0) follow the new majors. `npm audit --audit-level=high` is clean for all three; web-app-data keeps four documented dev-only moderate advisories from drizzle-kit's bundled esbuild.
- ci(starters): the starters workflow fails on any high/critical `npm audit` finding, and Dependabot opens weekly grouped updates per starter.
- feat(design): `@sprout-foundry/design` 1.1.0 — each brand token has one meaning in both themes (`--brand-frost` is the cyan accent in light and dark; the green is the new `--brand-sprout`), and a motion scale (`--duration-fast/base/slow`) that the reduced-motion preference zeroes.
- feat(install): an upgrade restarts the daemon cleanly (`sprout service restart` with a drain gate).
- fix(webui): workspace-scoped command-palette recents; one `/api/file-index` request replaces the per-directory crawl.
- feat(benchmark): `benchmark-suite-check` validates a benchmark task suite with the harness's own loader and plan validation, without running (or paying for) the benchmark.
- test(utils): token-bucket timing tests no longer fail on busy CI runners.

## [v0.24.1] - 2026-10-08

- fix(benchmark): benchmark runs always verify their turn — runs force change tracking on, take a git baseline so real on-disk changes still trigger verification, and run headless shell commands under the narrow `--unsafe-shell` posture so a model's edits are not silently denied.
- fix(benchmark): a run without a verification result records why (no code changes, verification disabled, setup error, timeout) and the report lists it under failure categories.
- feat(benchmark): failed runs keep their evidence — the working-copy diff, the agent transcript and the verification output — under `<output>/runs/` (`--keep-runs=failed|all|none`, default `failed`).
- fix(agent): `sprout agent` no longer hands a turn to a running daemon of a different version or config root; it runs the turn in-process and says why.
- fix(verify): the dev-server readiness probe, page checks and interaction checks use `localhost`, so dev servers that bind only the IPv6 loopback (Astro, Vite on recent Node) are reachable — the static-site starter's page check failed without it.
- fix(tools): `read_file` accepts the common line-range spellings, names the exact `view_range` for truncated output, and answers a repeated identical read with a hint instead of the same content.

## [v0.24.0] - 2026-10-07

- feat(starters): three reference starters — `static-site` (Astro), `web-app` (React + Vite + React Router) and `web-app-data` (the web app plus a Hono API on Cloudflare Workers with D1 through Drizzle, run locally with Wrangler and no account) — each with pinned dependencies, one working test, quality config, a README and a design scaffold; a CI job instantiates, builds, tests and serves every starter.
- feat(skills): a stack skill per starter (layout, how to add a page/feature/test, patterns to use and avoid, known failure modes) that activates automatically for projects created from it.
- feat(deploy): the starter manifest declares `deploy_target`; apps with an API deploy to Cloudflare Workers, the rest to Pages, and an explicit target still overrides.
- feat(benchmark): frozen-plan benchmark tasks for all three starters.
- feat(agent): a streaming repetition guard cuts a reply that loops — repeating a short line, or cycling a few short phrases — without a tool call, and retries once with a nudge; code blocks, lists and progress logs are not flagged.
- feat(providers): per-model sampling parameters (temperature, top_p and extra request parameters) in provider configs, overriding provider defaults; user config overrides both.
- feat(workspace): `@sprout-foundry/workspace` composition API — the `SproutHost` contract, `SproutWorkspace` and `SproutProviders` (`/views`, `/providers`), self-contained type declarations, a scoped stylesheet and content-hashed WASM; the local web UI runs on the same API.
- feat(host): host-specific product logic moved behind the host contract; the build no longer branches on a hosted/local flag.
- feat(design): the web UI's tokens live in the `@sprout-foundry/design` package.
- feat(ui): drag-and-drop image attach on the chat composer.
- fix(webui): the settings bootstrap and the skills tab retry instead of loading forever; `ask_user` questions reach every window.

## [v0.23.0] - 2026-10-07

- feat(plans): structured plans — `sprout plan --structured` writes a versioned `.sprout/plan.json` (scopes, steps, acceptance criteria) through the `write_plan` tool, validated and rendered to `plan.md`; todo items carry their scope.
- feat(verify): verified done — with `verification.enabled`, the agent runs build, test, page and interaction checks from the project manifest before it reports done, repairs failures up to a capped number of rounds, and delivers the result to the user.
- feat(roles): model roles — planner, coder, summarizer, reviewer and commit roles map to provider/model in settings; usage is attributed per role and shown in `/usage`.
- feat(progress): progress events — milestone, verification and completion events with correlating IDs, summarized in the CLI and in a progress strip in the web UI.
- feat(langguard): outbound language guard — user-facing replies are checked and repaired when they drift from the user's language (on by default, configurable).
- feat(starters): starter manifests (`.sprout/starter.json`), `sprout new --starter`, a new-project dialog in the web UI, and stack-skill auto-activation for the project's starter.
- feat(benchmark): `sprout benchmark` runs a frozen-plan task suite and reports pass rate, cost and turns per model; pass/fail comes from verification only.
- feat(preview): live preview pane for the running app (local and hosted) and a public registry for workspace modes.
- feat(deploy): deploy targets — `sprout deploy`, deploy and deploy-status tools, a Cloudflare adapter, out-of-band credentials, and gates that refuse deploys without passing verification, on a changed tree, or to production without confirmation; a Ship workspace mode in the web UI.
- feat(history): project timeline with restorable checkpoints on verification and deploy, a quality hook that repairs seeded lint violations, `sprout health`, and error classification.
- feat(api): the daemon API is a typed contract — routes are Huma operations with a generated OpenAPI document and event schema, a conformance suite (`sprout api conformance`) and contract-version negotiation between the daemon and the web UI.
- feat(workflow): coordinator automation runs continue until the TODO list is done (`continuation` in the workflow config), tolerate a configurable number of idle turns, and never wait on approval prompts.
- fix(metrics): cache savings are reported from real cached-token prices instead of $0.
- fix(webui): WASM bundle assets are content-hashed, and the released cloud bundle is built at `/webui/`.
- fix(verify): verification command timeouts kill the whole process tree, so a timed-out command no longer keeps running on Linux.
- fix(benchmark): `sprout benchmark --models` runs without a configured default provider.
- fix(history): the revert-write audit no longer dumps a stack trace per file in a bulk recover/revert (concise line by default, stack under SPROUT_DEBUG).
- fix(webui): the git worktree panel shows every worktree (the rooted one was invisible with mismatched branch/path), switching worktrees asks for confirmation, a failed create keeps its dialog open with the error, and remove uses --force + prune so dirty worktrees don't dead-end.
- feat(webui): the tab context menu gains Open in file list, Copy relative path, and Copy absolute path; Shift+Alt+R / Shift+Alt+C / Shift+Alt+P do the same from the keyboard; Shift+Alt+R reveals and highlights the active file in the file tree.
- feat(ui): dropping an image on the chat composer attaches it (previously the browser navigated to the file); the composer highlights during the drag and non-image drops are ignored.
- fix(webui): repaired five webui tests broken by the release/0.23 merge (wasm-shell manifest fetch stub, unregistered testids for the language-guard, project-timeline and ship surfaces).

## [v0.22.7] - 2026-10-07

- fix(webui): the git worktree panel no longer hides the worktree the workspace is rooted in — the list was hard-coded to worktrees[0] as "main" plus a current-filtered remainder, so a non-main checkout showed a branch/path mismatch and hid the active worktree; rows now render from the real list with current/main badges and switch/remove only on non-current rows (dd057426f)
- fix(webui): switching worktrees now asks for confirmation (it silently changed the workspace root, CWD, terminals, and chat bindings); a failed "Create Worktree" keeps the dialog open with the inline error instead of closing as if it succeeded; worktree remove uses --force + prune, matching the sibling removal paths, so dirty worktrees no longer dead-end and stale registrations can't block a later add (dd057426f)

## [v0.22.6] - 2026-10-06

- fix(history): the revert-write audit no longer dumps a full stack trace per file — a bulk recover/revert flooded the console with hundreds of goroutine dumps; the concise audit line stays by default and the stack is available with SPROUT_DEBUG (8bf8dd955)
- fix(history): hardened the revert/recover process — a single-file revert reports its outcome correctly (not a blank summary), a revision rollback continues past a failed file instead of leaving the tree part-reverted, a successful write whose status update fails is no longer reported as a failure, unreadable files (non-ENOENT) are refused rather than treated as safe to overwrite, the in-memory change buffer is bounded (count + byte caps with oldest-first eviction), out-of-workspace items count as skipped not failed, and recover_bulk's `found` reflects actual restores (9b63ba6ef)

## [v0.22.5] - 2026-10-06

- fix(webui): the chat composer steers instead of dead-ending on "already in process" — the send path's steer-vs-new decision now stays in sync with the real run state, and the browser/wasm backend returns a machine-readable `query_in_progress` so a concurrent submit recovers by steering (922592cdd)
- fix(security): egress redaction is JSON-safe — a serialized request body is redacted per string value and re-encoded, so a secret whose scan boundary spans a JSON escape can no longer corrupt the payload and trip the refuse-to-send guard (c226fb39d)
- fix(webui): the image preview is mouse-navigable — drag pans at any zoom, the image is clamped to the pane (never off-screen), double-click toggles fit ↔ 100%, and the fit/zoom keyboard shortcuts work (bba4d4383)

## [v0.22.4] - 2026-10-06

- fix(cloud-escalation): the agent run-status no longer sticks on screen — `runTxnCommand` now emits a terminal phase (`done` on success, `error` on any failure), the bridge clears the status on both and adds a phase-aware stall watchdog, and the escalation toast guards in-flight callbacks with an epoch so a dismiss can't be undone by a late phase update (14ee86606)
- fix(webui): the agent can now discover and use its browser git tools — rewritten `shell_command` description advertising git write subcommands, `gh`, and the full `gittool:` surface; `git config` get/set (`git_config` tool + shell subcommand); default commit/pull author so isomorphic-git merges no longer fail with "No name was provided for author" (14ee86606)

## [v0.22.3] - 2026-10-06

- fix(wasm): GitHub-first shell — `git` write subcommands (add, commit, checkout, switch, fetch, push, pull, clone, init, rm, mv) and a new `gh` command (repo clone/view, pr list/view/checkout/create/diff/status, auth status) run in-browser via isomorphic-git + the GitHub REST API; PR-branch checkout fetches then checks out (ab79a70d1)
- fix(wasm): `gitClient.commit` passed the undefined `opts.author` instead of the computed default ("No name was provided for author"); `gitClient.clone` defaulted to depth 1 / single-branch so PR branches were unreachable — now depth 50 multi-branch, with `git_fetch`/`git_refs` agent tools added (ab79a70d1)
- fix(automate): `list_automate_workflows` crashed with `O_DIRECTORY` on js/wasm — `automate.Discover` now uses an O_DIRECTORY-free directory read (ab79a70d1)
- fix(agent): subagent spawn failed with "unsupported provider: platform" in the browser build — fall back to the provider string as the ClientType, as the main WASM agent path does (ab79a70d1)
- fix(webui): the in-browser agent's two-origin network allowlist blocked GitHub — thread the platform-advertised egress proxy (SPROUT_EGRESS_PROXY) through to `setCorsProxy` (ab79a70d1)
- feat(console): locale-aware glyph set + writer-aware color capability layer (77a1988c7)
- fix(console): don't skip the second VT handle in Windows init (e6f252d94)

## [v0.18.10] - 2026-09-22

- perf: stop re-parsing markdown and re-rendering unchanged chat messages (ed3a01f85)
- fix: skip heredoc markers inside prior heredoc bodies (c9451ca6b)
- fix: satisfy new-code lint in TODO-loop gate changes (1463c9e22)
- Merge remote-tracking branch 'origin/main' (a8ada4167)
- fix: cap TODO-loop gate failures and validate resume checkpoints (31ee2ce9f)
- chore: refresh provider catalog (#83) (df9048661)
- fix(pricing): pricing and model audit (#84) (6aae00667)

## [v0.18.8] - 2026-09-20

- fix(console): move probeReplyTerminator into unix-only file (8dc41e53f)
- fix(console): stop DA2 probe closing borrowed stdin fd; probe at footer start (844cac539)
- fix(console): check term.Restore error in DA2 probe defer (11f30a14c)
- docs: dedupe v0.18.7 changelog section after merge (ac773df3a)
- Merge remote-tracking branch 'origin/main' (658b90d76)
- fix(console): bottom-anchored resize detection for Termux footer clears (853320b89)
- docs: Update changelog for v0.18.7 (3915c89d4)

## [v0.18.7] - 2026-09-19

- docs: Update changelog for v0.18.7 (220b05e94)
- fix(ci): pin golangci-lint v2.13.2 for Go 1.26 toolchain (02d475507)
- test(agent_api): force distinct mtime in vision TTL expiry fixture (126bccc5a)
- Merge remote-tracking branch 'origin/main' (edb747e2d)
- Merge origin/main into main (213806d80)
- Merge branch 'main' of github.com:sprout-foundry/sprout (7364ab7a6)
- SP-140-5: workspace modes — Code and Design as peers (switcher, rails, shells) (#81) (5c480d870)
- fix(ci): move errcheck exclusion to linters.exclusions.rules (36fc48854)
- Merge branch 'main' of github.com:sprout-foundry/sprout (facb1311d)
- SP-140: design workspace backend — formats, tools, visual loop, sync (#82) (20a89b2bd)
- fix(providers): monotone budget curve via capped bias reserve (b0c783d0c)
- docs(roadmap): add SP-141 pkg/agent package decomposition (plan-only) (d961aff98)
- chore: archive CHANGELOG releases prior to v0.17.21 (446297acc)
- fix(configuration): drop panic-prone deprecated RegisterMigration wrapper (6a55c3239)
- refactor: unify review important-comment keyword list in pkg/codereview (33f372e06)
- refactor(webui): split useWebSocketEventHandler into domain modules (0c78aeb63)
- feat(ci): add golangci-lint with new-code-only gate (099d78f22)
- chore: remove suspended desktop CI workflows, fix ELECTRON.md reference (5552d28c1)
- test(providers): ai-worker big-prompt budget regression coverage (9a419c71c)
- fix(providers): proportional output taper and 16K reasoning-aware floor (0b43b97d6)
- fix(providers): stop 512-token decapitation of big-context agent turns (2394e499f)
- docs: Update changelog for v0.18.7 (220b05e94)
- Merge branch 'main' of github.com:sprout-foundry/sprout (7364ab7a6)
- Merge branch 'main' of github.com:sprout-foundry/sprout (facb1311d)

## [v0.18.5] - 2026-09-18

- Merge branch 'main' of github.com:sprout-foundry/sprout (c1f430f68)
- feat(vision): delegation tier, URL sniffing, assumed-vision prompts (2b840c41c)
- feat(vision): runtime capability learning with optimistic delivery (a4b6d8722)
- refactor(providers): treat ollama as a plain provider, no special-casing (6accd42c7)
- refactor(vision): single capability resolver, delete conversational-vision split (b7bfa2231)
- roadmap: add SP-140 vision-first-class spec (6da67f061)
- fix(ci): resolve the PR head ref for issue_comment-triggered reviews (23b11c11b)
- chore: refresh provider catalog (#75) (16d000e4c)
- fix(pricing): pricing and model audit (#76) (c310e95ac)
- style(webui): prettier join currentView check after costs removal (dc1b0a5ba)
- Merge remote-tracking branch 'origin/main' (01485d3d1)
- refactor(webui): remove the Costs page and /api/costs endpoints (8d6c7809e)
- docs: Update changelog for v0.18.4 (b906d4508)

## [v0.18.4] - 2026-09-17

- fix(test): wait for agent teardown before temp-dir cleanup in concurrent delete test (daefd65a9)
- feat(webui): clickable reload badge and context-menu reload for conflicted tabs (802313017)
- fix(webui): stop save/auto-save from clobbering external file changes (4d18473f7)
- docs: document hot-reload WebUI development workflow (3059c96e6)
- feat(webui): move LLM metrics out of the app footer into the chat (27ca0778c)
- perf(history): stop reading LLM responses on manifest loads (863baf522)
- fix(changes): bound diff computation and rendering that locked up the WebUI (9e93356b6)
- refactor(webui): deduplicate change-tracking utilities (eac3f93be)
- feat(webui): improve the agent change-tracking panel (cb9f07554)
- docs: refocus README on setup/development, tighten AGENTS.md (0464628a9)
- refactor(webui): remove the legacy settings subtab shim (f081bff40)
- feat(webui): gate semantic search behind the experimental embedding opt-in (0b650bbb0)
- fix(webui): layered settings writes reload the live config manager (b9083d4b2)
- fix(config): Manager.Reload re-reads the workspace layer (f0f58a32c)
- docs: Update changelog for v0.18.3 (f06d00e28)

## [v0.18.3] - 2026-09-16

- feat(webui): rewire external file change detection into buffer manager (978b1d9d3)
- fix(webui): protect unsaved editor work on workspace switch and reload (68c983e6e)
- perf(webui): throttle stream-chunk re-renders and prune DOM-bridge traffic (9b997e06a)
- fix(webui): pad git sub-tab panels so content clears the tab bar (de73f4136)
- feat(webui): unify select styling and modernize dropdown visuals (caedb6e33)
- fix(localmodel): skip model dirs with corrupt config.json instead of panicking (ca1aad5aa)
- Merge remote-tracking branch 'origin/main' (1b4e41aec)
- fix(tools): background session expiry probes liveness instead of polling (c1bf81b58)
- docs: Update changelog for v0.18.2 (b9f3eb016)

## [v0.18.2] - 2026-09-15

- fix(catalog): current deepinfra recommendation and staleness policy (ebe5e5f51)
- chore(deps): bump github.com/sprout-foundry/seed to v1.4.2 (78e971782)
- ci: run the Windows suite in a parallel lane, off the release critical path (cb462f466)
- fix(localmodel): model picker serves the full catalog in every build (90239da16)
- fix(webui): no render in lifecycle — move hook mount into each test (f6a70c10f)
- fix(release): ship real UI to macos-build; verify badge lifecycle end-to-end (a0dcdc659)
- fix(ui): render toolRefs with no text marker as inline chat badges (a5e76c09c)
- fix(release): build darwin/arm64 natively on a self-hosted Mac runner (d7e674a89)
- docs: Update changelog for v0.18.1 (45390d0f8)

## [v0.18.1] - 2026-09-15

- docs: update changelog for v0.18.1 (2aade74d0)
- fix(webui): stop chat tab pinning/activation storm that blanks multi-chat windows (eb3d8a599)
- docs: Update changelog for v0.18.0 (41713863a)

## [v0.18.1] - 2026-09-15

- fix(webui): stop the chat tab pinning/activation storm that blanked multi-chat windows (eb3d8a599)

## [v0.18.0] - 2026-09-14

- test: drop flaky BPM password-scanner e2e-ish test (5fbf5eac5)
- fix(e2e): accept the restore confirm in tier2-multi-chat (9414952c3)
- fix(localmodel): download tests were env-blind and fixture-blind (e1b73b0cf)
- fix(e2e): retarget specs to the history switcher after Sessions-tab removal (11ca1d2ae)
- fix: address subagent review findings across the release set (63cd3914a)
- webui: download not-downloaded local models from the model picker (92d000dde)
- local: select and download specific models — in-process engine, WebUI progress (7effef422)
- feat(webui): chat-header history switcher, chat-scoped restore (SP-139 Phase 3) (e68b0c63a)
- docs(roadmap): SP-139 Phase 2 shipped — per-turn change strip (7e12a4da3)
- feat(webui): per-turn change strip with Review/Revert (SP-139 Phase 2) (af8cdb8f5)
- local: qwen3.8-27b support — reasoning traces through the local provider (d706a95fe)
- docs(roadmap): SP-139 context panel de-necessitation + drop dead import (37aeafe6b)
- docs: update AGENTS.md with frontend testing and gotchas (cc4ab0361)
- fix(webui): make /clear instant and fix the New Session button (fbbeb8191)
- fix(webui): six WebUI fixes — diff controls, live split chats, optimistic new chat, pane resize/close (c5bbba855)
- fix(config): recognize newer-than-build configs, dedupe migration logging (2db9733a5)
- merge: origin/main (release changelog) (90ff18a34)
- feat(webui): show running build version in settings General tab (736caba76)
- docs: Update changelog for v0.17.27 (d90daf8ac)

## [v0.17.27] - 2026-09-13

- fix(config): default auto-resume to enabled (514cf9ade)
- fix(providers): replay reasoning history on DeepInfra (8091a9813)
- deps: bump sinter v0.4.0 -> v0.4.1 (46e412020)
- fix(agent): log panic stacks in query recover; guard embedding AST span slices (89bc58beb)
- fix(agent): estimate tokens against the wire view for non-reasoning-replay providers (de258a82f)
- deps: bump sinter v0.2.3 -> v0.4.0 — minicpm5-2b becomes the suggested local default (6a57374c2)
- fix(test): suppress state-leak detector when a live sprout session is autosaving (f98ce112f)
- deps: bump sinter v0.2.2 -> v0.2.3; fix state-leak detector false positive on live sessions (82177284b)
- deps: bump sinter v0.1.2 -> v0.2.2 (bfb99c48c)
- fix(agent): bootstrap the /tmp/sprout scratch dir and document the sandbox fallback (1005ee4a6)
- fix(tracking): resolve four review follow-ups (4db94531c)
- fix(tracking): classify background shell completions with the original command (2f3d26cdc)
- fix(tracking): second-pass review fixes for ChangeTracker (edc12437f)
- perf(tracking): key shell snapshot cache to workspace root, not shell cwd (3bf4c2aef)
- refactor(events): drop tool_execution and validation browser forwarding (1d9bcd683)
- feat(webui): restore the New Chat in Worktree flow (a34e45549)
- feat(settings): expose unexposed config fields; drop dead pre-write toggle (72addd5b4)
- fix(ui): align package license with repo (Apache 2.0) and fix stale messageSegments test (2e4429597)
- refactor(webui): prune stale synthetic endpoints and pin clear as steer-safe (bbf8754aa)
- feat(webui): handle provider_no_credential, rate_limited, compact, session_changed events (108d22cb3)
- style(webui): prettier UpdateAvailableBanner (869831520)
- chore: gitignore local webui audit notes (52fda36d6)
- feat(webui): SyncStatusBanner for the ETH-1 sync-on-resume report (ff7fb69c4)
- fix(webui): rewire chat session rename/delete/delete-all into EditorTabs (e2971997f)
- fix(webui): surface password_request events via PasswordPromptDialog (f6b43e878)
- Merge branch 'feat/update-reminder' (93009832b)
- fix(update): address review findings on the passive release check (8d3f0fb04)
- feat(update): passive release check with CLI notice and WebUI banner (fd7626064)
- fix(webui): wire live changes refresh; repair diff endpoint; gate timeline actions (9524e39e7)
- fix(tracking): capture true pre-write state; track background shells; restore from persisted history (9d784f385)
- fix(providers): keep tool message content as string when tool result carries images (061a6a1d3)
- Merge branch 'main' of github.com:sprout-foundry/sprout (a4c3d23f1)
- feat(webui): default diff buffers to text view (a5c13131d)
- chore: refresh provider catalog (#73) (2c092bf72)
- fix(pricing): pricing and model audit (#74) (27c7c6f94)
- docs: Update changelog for v0.17.26 (422d89cee)

## [v0.17.26] - 2026-09-11

- fix(webui): restore workspace on client-context recreation; terminal WS anchors its client (278ce71d6)
- Merge remote-tracking branch 'origin/main' (9aee5a762)
- chore(deps): bump vitest chain to 4.1.11 + js-yaml patches — clear 4 dependabot alerts (8e0bbca04)
- fix(webui): prettier-format context panel files failing CI format:check (69b89df07)
- Merge remote-tracking branch 'origin/main' (94f5b3857)
- feat: exact subagent correlation (seed v1.4.0) + restore ChangeTracker hooks (053caeb5d)
- fix(webui): live capability flags + review fixes for the shell-identity gate (4117ff488)
- feat(webui): shell-identity gate for mobile-only UI — no studio chrome on the plain webui (f6ac8d567)
- refactor(webui): drop dead panel code surfaced by review pass (fb0306490)
- Merge remote-tracking branch 'origin/main' (1dc2f8f51)
- feat(cli): render shell tool calls as literal commands with glyph grammar (27907e7b9)
- fix(webui): consult live active chat before dropping security-scoped events (b2402ac9f)
- fix(webui): stage missed ToolCard ref-type widening (bd3a3d8d9)
- refactor(webui): consolidate context panel to Activity/Changes/Sessions tabs (0b333b5d3)
- fix(webui): stabilize context panel frame across chat/file buffer switches (339cd1100)
- Merge remote-tracking branch 'origin/main' (70da1dde2)
- webui: single scrollbar in the workspace gate + switcher popover (desktop) (7e9cd19f3)
- Merge remote-tracking branch 'origin/main' (1488dee30)
- fix(console): erase resize/stop stale-footer window at exact block top (974df516e)
- test(persona): web-scraper alias resolves to researcher — fix smoke test (d3c287649)
- style(webui): prettier-format 7 files failing CI's format:check (0416edd8a)
- Merge remote-tracking branch 'origin/main' (0758e1945)
- webui: P4.2 mobile peer-buffer topology — keep-alive, not sheets (88433e405)
- webui: logical reserved-height (kill the editor/terminal dead band) + touch drag handle (6f748f813)
- refactor(personas): consolidate specialists, inject shared subagent preamble, opt-in coordinator (b3056c515)
- webui: real CSS for the native console host + app-top breathing room (P4.5) (ab55dc22b)
- webui: black through the home-indicator inset — kill the terminal's color-seam margin (76d5a62cc)
- webui: viewport-fit=cover — terminal flush to the PHYSICAL screen bottom (380fc2892)
- webui: remove the terminal portal's safe-area padding — the console's phantom bottom margin (45b1c1b46)
- webui: compensate terminal portal width under the paint scale (0610e7a07)
- webui: terminal portal scale² fix + hide dead webui terminal under native console (12cb15b3f)
- webui: terminal portal explicit height — fix 'whole UI is a terminal' (1a7bf6eac)
- webui: portal the terminal out of the UI-Size transform — fix ghost margins (830758a56)
- refactor(prompts): size-based delegation, self-review lane, diff-focused reviewer (ac6b988cc)
- webui: replace zoom with transform scale for UI Size — verified by screenshot (a69b27916)
- webui: move UI Size zoom from <html> to #root — keep the layout band (5c869e2b7)
- webui: UI Size scales EVERYTHING (zoom) + Extra Large tier (c22bf8c2f)
- webui: widen UI Size spread — Large ~1.21x, Compact ~0.86x (3367fc0a6)
- webui: fix P4.5 not applying on iPad — cascade order + tablet rail lock (8d418582f)
- webui: UI Size setting + touch-large handles + panel/snap defaults (P4.5) (ba2c364ab)
- wasm: re-stamp the cached agent's workspace root from the live cwd each turn (0966b08cc)
- docs: Update changelog for v0.17.25 (91ffe01c8)

## [v0.17.25] - 2026-09-09

- perf(webui): cap WS event payloads, add ANSI fast path and linkify gate (977279b4d)
- TODO: track bg-session inactivity expiry killing quiet watchers (adf8afb9b)
- style(webui): prettier-format useWorkspaceSuggestions — CI lint gate (7a2a86f84)
- fix(agent): drain in-flight auto-resume goroutines — wakeup test state-leak CI failure (62704406d)
- fix(webui): clamp workspace switcher browse to daemon root, stop showing raw JSON errors (2a617976e)
- test(computer_use): skip TCC permission checks on non-darwin — linux CI (99fef4347)
- test(e2e): Environment section now has 4 subsection tabs (GitHub added) (a1409f33f)
- webui: hide split-pane resize chrome on mobile (P4.1) (7527bdbe7)
- style(webui): prettier-format 27 files that failed CI's format:check (b4ed361eb)
- test(computer_use): skip screenshot assertion when Screen Recording TCC is unavailable — merge polish (ad1166a56)
- Merge branch 'feat-computer-use' (214d0bd5b)
- feat(computer_use): sprout diag computer-use preflight — tools, TCC permissions, config gates (9ac893db0)
- fix(webui): wire editor-save-current — the global save hotkey dispatched into the void (656470314)
- fix(computer_use): detect denied Screen Recording permission instead of returning blank screenshots (9aa6f1565)
- test(computer_use): live backend smoke test — screenshot, type, press, scroll, click (4f484ac0c)
- fix(webui): status-bar cost flicker — stale snapshot clobber, no per-turn update (4af337b20)
- Merge branch 'main' of github.com:sprout-foundry/sprout (a4e8ba3f2)
- webui: kill the every-file-load 'Failed to fetch git diff' toast on native-fs dists (dc3b48242)
- fix(webui): diff-view Cmd+S save never fired — CM keymaps don't run inside @codemirror/merge panes (5814c35e2)
- fix(agent): install SetTestStateDirHook in TestMain — stop session-state leaks into real state dir (b48c14ca7)
- fix(webui): git worktree create/remove/checkout resolved relative paths against the daemon CWD (e85bfbf26)
- Merge branch 'main' of github.com:sprout-foundry/sprout (71cc40fd1)
- fix(webui): cloned popups share the opener's server context — ownership oracle (580719b6d)
- fix(webui): editor breadcrumb — workspace-relative display, middle collapse, no bar chrome (2b0be5dd7)
- webui: workspace selector row — single cwd surface, no duplication (9a64d604f)
- Merge branch 'main' of github.com:sprout-foundry/sprout (2fb94e1e5)
- Merge branch 'feat-lsp-fixes' (1e7dd7059)
- feat(vision): SP-137 — first-class image paths, provider neutrality, native OCR (69021ab5f)
- webui: Files header redesign — overflow menu, workspace-row Add repo (0a92ba370)
- fix(webui): resolve relative buffer paths to absolute for LSP URIs (db2c44333)
- webui: touch-draggable resize handles + keyboard-safe terminal fit (27e165acc)
- webui: terminal cd + pwd — session directory for the native console (520751c11)
- webui: service-layer catch audit — persist failures logged, best-effort marked (a5f5fe867)
- webui: hardening + UX pass — safe parsing, surfaced errors, guarded destructive actions (46a43fb53)
- Merge branch 'main' of github.com:sprout-foundry/sprout (804384483)
- docs(roadmap): add SP-137 — vision first-class paths, provider neutrality, native OCR (e02282bb4)
- chore: refresh provider catalog (#71) (437aa20a1)
- fix(pricing): verify new model pricing and enrich metadata (#72) (f03736c8b)
- webui: core.symlinks=false fallback — clones of repos with symlinks no longer abort (99e560d2b)
- Deduplicate the three identical Date-based formatDuration implementations across the webui package (chat feed, chat tree, and contextPanel helpers) into a single canonical implementation in webui/src/utils/format.ts. helpers.tsx re-exports it so existing imports of './helpers' keep working. Behavior unchanged — logic is byte-identical, only variable names differed. (#58) (71f95084c)
- SP-CLOUD-7: Responsive layout for browser (5e76b0130)
- SP-CLOUD-6: Repo import deployment (69c5edd23)
- fix(console): repair resize chrome stranding and select-list frame stacking (f98aee359)
- chore: strip dated incident-narrative references from comments (beb830db7)
- test: hermetic git config for all git-spawning test binaries (c8f854c7b)
- chore: replace personal identifiers in comments and test fixtures with synthetic ones (405b3aff4)
- fix(secretdetect): boundary-safe redaction — egress backstop corrupted JSON request bodies (4559ce771)
- workspace gate: studio variant with native folder picker + new-project flow (4a6443ac1)
- session working directory: repo-scoped Files, Terminal, Git, Agent (049971acc)
- useAvailableShells: add missing path field on synthetic native shell (ba1b66954)
- useAvailableShells: gate the fetch on native-terminal gate, not mount order (91166756c)
- Fix GitHub clone on native-fs: subtree listings, loud batch errors (92406153f)
- Add GitHub OAuth device flow sign-in to webui GitHub panel (b5157cf66)
- webui: GitHub sign-in section in cloud-mode settings (studio surfaces) (62170a3b3)
- Open cloned repo after seam clone: reveal README in file tree (a1bddc61f)
- Add workspaceFs seam + gitFs adapter; route GitHub picker clones through it (373b18dbb)
- Add GitHub login, repo browser, and authenticated clone to webui (d3975b940)
- docs(docs): remove webui bundle and protocol specs (b40c65a3a)
- Adds mobile control row, studio-providers make target (3460536cc)
- Fix streaming requests answered with plain JSON (zai coding-plan) (fdd54ac39)
- chore: refresh provider catalog (#69) (fc22dd48d)
- Adds git_clone/git_list_repos agent tools + model-ID canonicalization (b231eaa00)

## [v0.17.24] - 2026-09-04

### Background processing, attach, and wakeup — comprehensive wiring repair

- fix(webui): repair background processing, attach, and wakeup wiring — WebUI background commands now emit a `__SPROUT_DONE__` sentinel so completion is observable while the shell lives (real exit codes, `bgDone` channel, honest `finish_reason`); the daemon wakeup poller reaches every live per-chat agent instead of only `ws.agent`; pending notifications survive agent eviction via AgentState; shell sessions scope per chat (chatID flows Agent → ToolEnv → context); the server emits an allowlisted `agent_session_update` event that the frontend actually receives (`sprout:wsevent` bridge); 2-minute-deadline promotions attach wakeup watchers; `TryAutoResume` drains before consuming budget; cleanup never reaps sessions with live subscribers (7dab3eee6)
- feat(wakeup): user-facing display for auto-resume turns — the raw `[wakeup]` batch no longer surfaces as a chat bubble: query_started carries `display` + `source`, wakeup turns render "Looking into 'make build'…", labels ride notifications via `NotifyCompletionLabeled`; real user queries reset the wakeup budget (exhaustion pauses instead of silencing all session); post-turn `TryAutoResume` acts on mid-turn completions immediately; system prompt documents the [wakeup] contract (54d338549)

### WebUI fixes

- fix(webui): repair queued-message panel and cross-chat drain routing — the 3b516bbb5 refactor left the queue panel fed by default props (empty list, no-op remove/edit/reorder/clear); restored the full CRUD surface and wired the five missing props through App → AppContent → ChatView → CommandInput. Queue entries are tagged with their originating chat and the drain only dispatches to the matching idle chat, so a message queued for chat A can't fire into chat B after a switch (bc3e2e366)

### Local model fixes

- fix(localmodel): stop silent 512-token truncation of local model turns — both LocalProvider send paths inherited sinter's 512-token MaxTokens default and never overrode it, cutting long turns mid-thought while reporting a clean "stop"; output now budgets against the real context window (exact local-tokenizer count, 16384 runaway cap) and reports `finish_reason: "length"` on truncation; the standalone llm_server subprocess no longer clamps client budgets. Verified live on qwen3.6-35b-a3b (1545-token completion, natural ending) (9c1a46dcb)

### Other

- wasm: seed credential placeholders for proxy-attached auth (9d7630079)

## [v0.17.23] - 2026-09-04

### Dependencies

- chore: bump seed to v1.3.20 — pulls in the FallbackParser fix for Qwen-family checkpoints that narrate tool calls as text (qwen3.8-27b via NInfer): tag-suffix parameters (<parameter=name>), bare closers (</function>), and <tool_call> wrapper variants all recover into structured calls; spawned subagents inherit the parent's seed version pin (cffb50f97)

## [v0.17.22] - 2026-08-31

### CLI fixes

- fix(console): repair approval flow, resize handling, and footer overwrite bugs — per-part shell picker's resume hook now balances its suspend (activity spinner restarts after approvals); the per-line readLineCtx goroutine that raced the steer reader for stdin after cancel is replaced by a single persistent reader; SelectList non-TTY fallback honors ctx instead of hanging on idle piped stdin; the filesystem approval prompt uses the approvalPicker test seam; the WebUI approval path suspends streaming like the CLI path; SelectList subscribes to resize events with height-clamped walk-backs so approval prompts no longer garble on SIGWINCH; beginTurn closes the prior resize subscriber (leak); drawFullLocked re-asserts the DECSTBM scroll region every draw so child processes (editors, pagers) that drop it no longer let output scroll over the pinned footer (5d6214eb7, c877d2a24)
- fix(console): keep steer readLoop exitable under cooked-mode termios flips — "[steer] Stop() timed out waiting for readLoop" traced to the readLoop parked in a blocking Read when something restored cooked mode (VMIN=1) underneath (racing PauseSteer/prompt exitSteerMode); reads are now poll-gated (10ms bound regardless of termios) and PauseSteer/ResumeSteer are refcounted like SuspendStreaming so overlapping prompts can't trample each other's termios (76bf56e22)

### Background-session fixes

- fix(tools): stop orphan cleanup killing live background sessions; richer completion notices — orphan cleanup (run at every agent creation) killed any PID in a .pid file, so test binaries or CLI invocations sharing the config dir reaped the interactive process's still-running sessions (wakeup "exit code -1" + vanished output files); pidfiles are now owner-aware ("<child-pid> <owner-pid>", live-owner sessions skipped, 24h age gate), signal deaths report 128+N, and completion notifications embed a ≤2KB output tail (c3ee32b56)
- fix(tools): make permission-preservation test umask-independent (3fd0a3685)

### CI / test hygiene

- fix(tests): deflake agent-socket TempDir teardown and daemon health recovery — the two intermittent main-branch CI failures (ubuntu "unlinkat directory not empty" from the ephemeral agent's async Shutdown racing TempDir cleanup; macos health-recovery polling a ~10ms observability window) (dd1f43b67)
- fix(webui): apply Prettier to R-2w native-FS seam files (6af55f968); lint cleanups for upstream R-3 merge — drop manual testing-library cleanup + import order (c9cb38dc9)

### Dependencies

- chore(deps): remove vestigial workspace lockfiles — all 17 Dependabot alerts pointed at a pre-workspace packages/ui/package-lock.json no build path consults; removed it and the matching events lockfile, taking open alerts 17 → 0 (1519a0481)

### Track R (webui decoupling, upstream)

- R-0 decoupling audit + build-time feature-flag seams (e24c49dc8); R-2w manifest-driven native-FS deferral (f03d9c6ec); R-2f conditional WASM boot for ratified --native-fs dists — fixes the iOS shell boot error (92e7a76fe); R-3 native terminal swap, sprout-side seam — 43 new tests, dist builds verified both ways (d245c5595); dashboard fallbacks honor ?from=editor, dead crossTabSync dropped (a048f8c74); coordinator retargeted to zai-coding glm-5.3 (c43cea4ee); provider catalog refresh (#64), pricing and model audit (#65)

Releases prior to v0.17.21: see [CHANGELOG-ARCHIVE.md](CHANGELOG-ARCHIVE.md).
