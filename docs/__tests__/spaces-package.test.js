// @sprout-foundry/spaces build-artifact tests
// ==============================================
// The package is the hosted artifact: a host installs `dist/` and nothing
// else. These tests assert what that artifact contains — the entry, its
// lazily loaded chunks, the type declarations and the publish allowlist —
// and that the scaffold wiring (workspaces, the `make build-all` step) is in
// place.
//
// The assertions read `packages/spaces/dist`, produced by the package's
// own build. `make install` runs the spaces package build before this file
// and `make build-all` runs it as part of the full build, so the artifact is
// always fresh where these tests matter. A missing `dist/` (a bare `make lint`
// on a fresh checkout) skips the artifact assertions with a message instead of
// failing on an artifact the test did not produce.
//
// Run with: node docs/__tests__/spaces-package.test.js

import { test, describe } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { createRequire } from "node:module";
import { fileURLToPath, pathToFileURL } from "node:url";

// ── Helpers ────────────────────────────────────────────────────────────

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const ROOT = path.resolve(__dirname, "../..");
const PACKAGE_DIR = path.join(ROOT, "packages/spaces");
const DIST = path.join(PACKAGE_DIR, "dist");

const read = (rel) => fs.readFileSync(path.join(ROOT, rel), "utf-8");
const readJson = (rel) => JSON.parse(read(rel));
const exists = (rel) => fs.existsSync(path.join(ROOT, rel));

/** Every file under dist/, as posix paths relative to packages/spaces. */
function walk(dir, acc = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(full, acc);
    else acc.push(path.relative(PACKAGE_DIR, full).split(path.sep).join("/"));
  }
  return acc;
}

/** The built entry points and every `.d.ts`, from the manifest. */
function declaredArtifacts(pkg) {
  const files = [];
  for (const spec of pkg.files) {
    if (spec.endsWith("/")) continue;
    files.push(spec);
  }
  // `exports` targets are either a conditions object (`{types, import}`) or a
  // bare string (a stylesheet subpath such as `./styles.css`); flatten both.
  for (const target of Object.values(pkg.exports)) {
    const values =
      typeof target === "string" ? [target] : Object.values(target ?? {});
    for (const value of values) files.push(value.replace(/^\.\//, ""));
  }
  if (pkg.types) files.push(pkg.types.replace(/^\.\//, ""));
  if (pkg.module) files.push(pkg.module.replace(/^\.\//, ""));
  return [
    ...new Set(
      files.map((file) => (file.startsWith("dist/") ? file : `dist/${file}`)),
    ),
  ];
}

const pkg = readJson("packages/spaces/package.json");
const rootPkg = readJson("package.json");
const built = fs.existsSync(DIST);
if (!built) {
  console.warn(
    "[spaces-package] packages/spaces/dist is absent — skipping artifact assertions. " +
      "Run `npm run build -w @sprout-foundry/spaces` (or `make build-all`) first.",
  );
}

/**
 * The static import specifiers of a built JS file: `import ... from "..."`,
 * bare `import "..."` and `export ... from "..."`. A dynamic `import("...")`
 * is deliberately NOT matched — that is a lazy boundary, and a chunk reached
 * only through one is not in the importer's static graph. The `(?!\s*\()` on
 * the keyword keeps `import(` out even when the call's argument sits on the
 * next line.
 */
function staticSpecifiers(source) {
  const pattern =
    /\b(?:import|export)\b(?!\s*\()\s+(?:[^"'();]*?\bfrom\s+)?["']([^"']+)["']/g;
  return [...source.matchAll(pattern)].map((m) => m[1]);
}

/**
 * Every relative file statically reachable from a built entry, following the
 * `./chunks/...` specifiers transitively. This is what "importing the
 * package" means: the browser (or a bundler of the host) fetches this set
 * eagerly when the entry module is evaluated.
 */
function staticImportGraph(entryName, seen = new Set()) {
  const abs = path.join(PACKAGE_DIR, entryName);
  if (!fs.existsSync(abs) || fs.statSync(abs).isDirectory()) return seen;
  if (seen.has(entryName)) return seen;
  seen.add(entryName);
  for (const spec of staticSpecifiers(fs.readFileSync(abs, "utf-8"))) {
    if (spec.startsWith(".")) {
      // Normalize to posix so the keys match `walk()`'s chunk names (which
      // split on `path.sep`): on Windows `path.relative` yields backslashes,
      // and a `graph.has(file)` identity check against forward-slash names
      // would silently never match.
      const rel = path
        .relative(PACKAGE_DIR, path.resolve(path.dirname(abs), spec))
        .split(path.sep)
        .join("/");
      staticImportGraph(rel, seen);
    }
  }
  return seen;
}

/** Markers that identify editor (CodeMirror) code in a built chunk. */
const EDITOR_MARKERS = /@codemirror\/|CodeMirror|cm-editor/;
/** Markers that identify the WASM agent (its loader / instantiation). */
const WASM_MARKERS = /sprout\.wasm|wasm_exec|WebAssembly\.instantiate/;
/** Markers that identify the git stack (isomorphic-git / lightning-fs). */
const GIT_MARKERS = /isomorphic-git|lightning-fs/;

/** The package's one emitted stylesheet (`exports["./styles.css"]`). */
const STYLESHEET = "dist/spaces.css";

/** Read the emitted stylesheet, comment-stripped (the xterm license banner lives in a comment). */
function readSheet() {
  return stripCssComments(
    fs.readFileSync(path.join(PACKAGE_DIR, STYLESHEET), "utf-8"),
  );
}

/** Remove CSS comments (respecting strings) so a scan never parses comment prose as a selector. */
function stripCssComments(css) {
  let out = "";
  let i = 0;
  while (i < css.length) {
    const ch = css[i];
    if (ch === '"' || ch === "'") {
      const quote = ch;
      out += ch;
      i += 1;
      while (i < css.length && css[i] !== quote) {
        if (css[i] === "\\") {
          out += css[i];
          i += 1;
        }
        if (i < css.length) {
          out += css[i];
          i += 1;
        }
      }
      if (i < css.length) {
        out += css[i];
        i += 1;
      }
      continue;
    }
    if (ch === "/" && css[i + 1] === "*") {
      i += 2;
      while (i < css.length && !(css[i] === "*" && css[i + 1] === "/")) i += 1;
      i += 2;
      continue;
    }
    out += ch;
    i += 1;
  }
  return out;
}

/**
 * The selector-list preludes in a comment-free stylesheet, at every nesting
 * depth (so a `body` rule inside `@media` is seen). At-rule preludes
 * (`@media …`, `@keyframes …`) are dropped, and the whole body of an
 * `@keyframes` block is skipped — its stanzas (`from`, `to`, `0%`, `0%, 100%`)
 * are animation steps, not selectors that match host elements. The scan tracks
 * the open-block stack for the same reason the scoping pass does: a step list
 * can carry spaces and commas (`0%, 100%`) that a per-prelude regex misses.
 */
function selectorPreludes(css) {
  const preludes = [];
  const stack = [];
  let pending = "";
  let i = 0;
  while (i < css.length) {
    const ch = css[i];
    if (ch === '"' || ch === "'") {
      const quote = ch;
      pending += ch;
      i += 1;
      while (i < css.length && css[i] !== quote) {
        pending += css[i];
        if (css[i] === "\\") {
          i += 1;
          if (i < css.length) pending += css[i];
        }
        i += 1;
      }
      if (i < css.length) {
        pending += css[i];
        i += 1;
      }
      continue;
    }
    if (ch === "{") {
      const prelude = pending.trim();
      if (!prelude.startsWith("@") && !stack.includes("keyframes")) {
        for (const part of prelude.split(",")) {
          const selector = part.trim();
          if (selector) preludes.push(selector);
        }
      }
      stack.push(/^@keyframes/.test(prelude) ? "keyframes" : "rule");
      pending = "";
    } else if (ch === "}") {
      stack.pop();
      pending = "";
    } else {
      pending += ch;
    }
    i += 1;
  }
  return preludes;
}

/**
 * Selectors that would escape the workspace root and style the host page.
 *
 * The check is the same predicate the scoping pass uses (`isLeakingSelector`):
 * a selector leaks when it has no spaces-root class anchor and its first
 * compound is not class-scoped — i.e. it reaches host-owned elements by name
 * (`body`, `select`), by the universal `*`, or by a bare attribute
 * (`[data-theme=dark] .x`). Reusing one predicate (rather than a list of
 * literal anchors) is what makes this a proof: a new leak form the pass does
 * not scope is a leak this test reports.
 */
async function globalLeaks(css) {
  const { isLeakingSelector } = await loadScopeStylesheet();
  return selectorPreludes(css).filter(
    // `isLeakingSelector` is the pass's own predicate; a `:root` that somehow
    // survived the rewrite is a leak too (the pass rewrites every `:root` to
    // the spaces-root class), so flag it explicitly as a belt-and-braces.
    (selector) =>
      selector === ":root" ||
      selector.startsWith(":root") ||
      isLeakingSelector(selector),
  );
}

/**
 * Load the scoping pass the build runs. It is ESM and lives under
 * `packages/spaces/scripts/`, so it is imported by URL.
 */
async function loadScopeStylesheet() {
  return import(
    pathToFileURL(path.join(PACKAGE_DIR, "scripts/scope-stylesheet.mjs")).href
  );
}

/**
 * The scoped prelude of a one-rule stylesheet — a small harness for the
 * rewrite cases below.
 */
function scopeSelectorList(css) {
  return css.replace(/\{[^}]*\}$/, "");
}

// ── Stylesheet scoping pass (ws.5) ─────────────────────────────────────

describe("stylesheet scoping pass", () => {
  test("scopes a host-rooted selector instead of passing it through", async () => {
    // The enforcement must not treat "contains the spaces-root class" as
    // "already scoped": `body .sprout-spaces .panel` starts at a host
    // element and would style the host page. Only a selector whose FIRST
    // compound is the workspace root is already scoped.
    const { scopeStylesheet } = await loadScopeStylesheet();
    assert.equal(
      scopeSelectorList(
        scopeStylesheet("body .sprout-spaces .panel{color:red}"),
      ),
      ".sprout-spaces body .sprout-spaces .panel",
    );
  });

  test("leaves an already spaces-rooted selector byte-for-byte", async () => {
    const { scopeStylesheet } = await loadScopeStylesheet();
    for (const selector of [
      ".sprout-spaces .panel",
      ".sprout-spaces[data-theme=light] .x",
      ".sprout-spaces.extra",
    ]) {
      assert.equal(
        scopeSelectorList(scopeStylesheet(`${selector}{color:red}`)),
        selector,
      );
    }
  });

  test("rescopes :root token/theme blocks onto the workspace root", async () => {
    const { scopeStylesheet } = await loadScopeStylesheet();
    assert.equal(
      scopeSelectorList(scopeStylesheet(":root{--x:1}")),
      ".sprout-spaces",
    );
    assert.equal(
      scopeSelectorList(
        scopeStylesheet(":root[data-theme='light'] .logo{fill:red}"),
      ),
      ".sprout-spaces[data-theme='light'] .logo",
    );
    assert.equal(
      scopeSelectorList(scopeStylesheet(":root.phone-tab-bar-shown{--y:2}")),
      ".sprout-spaces.phone-tab-bar-shown",
    );
  });

  test("scopes bare element and universal selectors, keeps class-scoped ones", async () => {
    const { scopeStylesheet } = await loadScopeStylesheet();
    assert.equal(
      scopeSelectorList(scopeStylesheet("body{color:red}")),
      ".sprout-spaces body",
    );
    assert.equal(
      scopeSelectorList(scopeStylesheet("*{margin:0}")),
      ".sprout-spaces *",
    );
    assert.equal(
      scopeSelectorList(scopeStylesheet("select option{color:red}")),
      ".sprout-spaces select option",
    );
    assert.equal(
      scopeSelectorList(scopeStylesheet("select.styled-select{color:red}")),
      "select.styled-select",
    );
    assert.equal(
      scopeSelectorList(scopeStylesheet(".themed-dialog-body{color:red}")),
      ".themed-dialog-body",
    );
    // A bare attribute selector has no class anchor, so it too reaches
    // host-owned elements (a host root may carry `data-theme`) and is scoped.
    // The guard compounds onto the root: the workspace root is the element
    // that carries `data-theme`, so a descendant prefix would never match.
    assert.equal(
      scopeSelectorList(scopeStylesheet("[data-theme=dark] .x{color:red}")),
      ".sprout-spaces[data-theme=dark] .x",
    );
  });

  test("never scopes keyframe steps, including multi-step and whitespace forms", async () => {
    const { scopeStylesheet } = await loadScopeStylesheet();
    for (const source of [
      "@keyframes spin{from{opacity:0}to{opacity:1}50%{opacity:.5}}",
      "@keyframes a{0%, 100% {opacity:0}}",
      "@keyframes a{0%,\n100%{opacity:0}}",
      "@keyframes a{0%,80%,to{opacity:0}40%{opacity:.4}}",
      "@keyframes shake { 0%,\n100% { transform: translate(0) } }",
    ]) {
      assert.equal(
        scopeStylesheet(source),
        source,
        `keyframe body must pass through verbatim: ${source}`,
      );
    }
  });

  test("scopes a rule after a keyframes block (keyframe context does not leak)", async () => {
    const { scopeStylesheet } = await loadScopeStylesheet();
    assert.equal(
      scopeStylesheet("@keyframes a{0%, 100% {opacity:0}} body{color:red}"),
      "@keyframes a{0%, 100% {opacity:0}} .sprout-spaces body{color:red}",
    );
  });

  test("strips comments and never parses comment prose as a selector", async () => {
    const { scopeStylesheet } = await loadScopeStylesheet();
    const scoped = scopeStylesheet(
      "/* body { color: red } to deal */ .panel{color:red}",
    );
    assert.ok(
      !scoped.includes("body"),
      "comment prose is not parsed as a selector",
    );
    assert.equal(scoped, ".panel{color:red}");
  });
});

// ── Package manifest ───────────────────────────────────────────────────

describe("@sprout-foundry/spaces package.json", () => {
  test("is published publicly like @sprout-foundry/design", () => {
    const design = readJson("packages/design/package.json");
    assert.equal(pkg.name, "@sprout-foundry/spaces");
    assert.equal(pkg.publishConfig.access, "public");
    assert.equal(pkg.publishConfig.registry, undefined);
    assert.deepEqual(pkg.publishConfig, design.publishConfig);
    assert.equal(pkg.license, design.license);
    assert.equal(pkg.repository.type, design.repository.type);
    assert.equal(pkg.repository.url, design.repository.url);
  });

  test("is an ESM package with a build script", () => {
    assert.equal(pkg.type, "module");
    assert.match(pkg.scripts.build, /vite build/);
  });

  test("exports the entry with types, ESM only", () => {
    const entry = pkg.exports["."];
    assert.ok(entry, 'exports has a "." entry');
    assert.equal(entry.import, "./dist/index.js");
    assert.equal(entry.types, "./dist/index.d.ts");
    assert.equal(entry.require, undefined, "the package is ESM only");
  });

  test("bundles the internal packages from the workspace (dev dependencies only)", () => {
    for (const name of ["@sprout/events", "@sprout/ui"]) {
      assert.ok(
        pkg.devDependencies[name],
        `builds against ${name} from the workspace`,
      );
      assert.ok(
        !pkg.dependencies?.[name],
        `${name} is bundled, not installed by the host`,
      );
    }
  });
});

// ── Lockstep version ───────────────────────────────────────────────────

describe("version lockstep with the sprout release", () => {
  test("the package version equals the root sprout version", () => {
    assert.equal(
      pkg.version,
      rootPkg.version,
      "packages/spaces/package.json must track the root sprout version",
    );
  });

  test("npm workspaces resolve the package (glob covers packages/*)", () => {
    assert.ok(
      rootPkg.workspaces.includes("packages/*"),
      "the workspace glob covers the package",
    );
  });

  test("the lockfile records the package at the sprout version", () => {
    const lock = readJson("package-lock.json");
    const entry = lock.packages?.["packages/spaces"];
    assert.ok(entry, "package-lock.json has a packages/spaces entry");
    assert.equal(entry.name, pkg.name);
    assert.equal(entry.version, rootPkg.version);
    // The lockfile's own root entries drift independently of the workspace
    // entry, so pin all three locations the release bumps together.
    assert.equal(
      lock.version,
      rootPkg.version,
      "package-lock.json version must track the root sprout version",
    );
    assert.equal(
      lock.packages?.[""]?.version,
      rootPkg.version,
      'package-lock.json packages[""].version must track the root sprout version',
    );
  });
});

// ── Build wiring ───────────────────────────────────────────────────────

describe("build wiring", () => {
  test("the Makefile builds the package and depends on it from build-all", () => {
    const makefile = read("Makefile");
    assert.match(
      makefile,
      /^build-spaces-package:/m,
      "Makefile has a build-spaces-package target",
    );
    assert.match(
      makefile,
      /^build-all: .*\bbuild-spaces-package\b/m,
      "build-all depends on build-spaces-package",
    );
  });

  test("the package is built after its dependencies (events, ui, webui)", () => {
    const makefile = read("Makefile");
    const target = makefile.match(/^build-spaces-package:(.*)$/m);
    assert.ok(target, "build-spaces-package has a prerequisite list");
    assert.match(
      target[1],
      /^[ \t]*deploy-ui\b/,
      "build-spaces-package depends on deploy-ui (which builds @sprout/events and @sprout/ui first)",
    );
  });
});

// ── Source entry points ────────────────────────────────────────────────

describe("package sources", () => {
  test("the entry re-exports the public host entry point", () => {
    const source = read("packages/spaces/src/index.ts");
    assert.match(source, /export \* from '\.\/host';/);
  });

  test("the views entry point re-exports the public views module", () => {
    const source = read("packages/spaces/src/viewsChunk.ts");
    assert.match(source, /from '\.\.\/\.\.\/\.\.\/webui\/src\/views\/index'/);
  });

  test("the providers entry point re-exports the provider wrapper", () => {
    const source = read("packages/spaces/src/providersChunk.ts");
    assert.match(
      source,
      /from "\.\.\/\.\.\/\.\.\/webui\/src\/providers\/SproutProviders"/,
    );
    assert.match(source, /SproutProviders/);
  });

  test("the agent entry point imports no web UI or React module", () => {
    const sources = [
      "packages/spaces/src/agentChunk.ts",
      ...fs
        .readdirSync(path.join(ROOT, "packages/spaces/src/agent"))
        .filter((f) => f.endsWith(".ts") && !f.endsWith(".test.ts"))
        .map((f) => `packages/spaces/src/agent/${f}`),
    ];
    for (const file of sources) {
      const source = read(file);
      assert.doesNotMatch(
        source,
        /webui\/src|from ['"]react/,
        `${file} must not reach the web UI or React`,
      );
    }
  });

  test("the host entry point re-exports the public host module", () => {
    const source = read("packages/spaces/src/host.ts");
    assert.match(source, /from '\.\.\/\.\.\/\.\.\/webui\/src\/host\/index'/);
  });
});

// ── Build artifacts ────────────────────────────────────────────────────

describe(
  "build artifacts",
  { skip: !built && "packages/spaces/dist not built" },
  () => {
    test("the declared entry points and type declarations were emitted", () => {
      for (const file of declaredArtifacts(pkg)) {
        if (file === "dist/README.md") continue;
        assert.ok(
          fs.existsSync(path.join(PACKAGE_DIR, file)),
          `missing emitted artifact: ${file}`,
        );
      }
    });

    test("no unexpected files in dist/ (the publish allowlist is exact)", () => {
      // Every emitted file must be covered by the allowlist: the declared
      // artifacts, the chunks directory, the stylesheet, the WASM directory and
      // the README. An emitted file the allowlist does not cover would be
      // dropped by npm pack, so the artifact would ship an incomplete package.
      const allowed = new Set([
        ...declaredArtifacts(pkg),
        "dist/spaces.css",
        "dist/README.md",
      ]);
      const isAllowed = (file) =>
        allowed.has(file) ||
        file.startsWith("dist/chunks/") ||
        file.startsWith("dist/wasm/");
      const unexpected = walk(DIST).filter((file) => !isAllowed(file));
      assert.deepEqual(
        unexpected,
        [],
        `dist/ has files the allowlist does not cover: ${unexpected.join(", ")}`,
      );
      // The WASM directory must actually be emitted, not merely tolerated.
      assert.ok(
        fs.existsSync(path.join(DIST, "wasm")),
        "the build emits dist/wasm/",
      );

      // The wasm directory itself is exact: the manifest plus ONLY the files
      // the manifest names — no fixed-name fallbacks (the package would then
      // carry the ~62 MB binary twice) and no stale hashed asset left over
      // from a previous build.
      const wasmDir = path.join(DIST, "wasm");
      const manifest = JSON.parse(
        fs.readFileSync(path.join(wasmDir, "wasm-manifest.json"), "utf-8"),
      );
      const expectedWasmFiles = new Set([
        "wasm-manifest.json",
        ...Object.values(manifest.files ?? {}),
      ]);
      const emittedWasm = fs.readdirSync(wasmDir).sort();
      assert.deepEqual(
        emittedWasm,
        [...expectedWasmFiles].sort(),
        `dist/wasm/ must be exactly the manifest and the files it names: ${emittedWasm.join(", ")}`,
      );
      for (const fixed of ["sprout.wasm", "wasm_exec.js"]) {
        assert.ok(
          !emittedWasm.includes(fixed),
          `the package must not ship a fixed-name ${fixed} duplicate`,
        );
      }
    });

    test("the entry declares the host contract and the package version", () => {
      const types = fs.readFileSync(path.join(DIST, "index.d.ts"), "utf-8");
      assert.match(
        types,
        /SproutHost/,
        "the declaration names the host contract",
      );
      assert.match(
        types,
        /SPACES_PACKAGE_NAME/,
        "the declaration names the package identity",
      );
      assert.match(
        types,
        /SPACES_PACKAGE_VERSION/,
        "the declaration names the package version",
      );
    });

    test("the flat declaration resolves its own relative re-exports", () => {
      // The published entry is dist/index.d.ts and the declaration tree it was
      // flattened from lives under dist/chunks/declarations. A relative
      // specifier left pointing at a sibling that is no longer there (e.g.
      // './host') is a broken `exports.types`, so every relative import in the
      // entry must resolve on disk.
      const types = fs.readFileSync(path.join(DIST, "index.d.ts"), "utf-8");
      const specifiers = [
        ...types.matchAll(/(?:from|import\()\s*'(\.[^']+)'/g),
      ].map((m) => m[1]);
      for (const spec of specifiers) {
        const target = path.join(DIST, spec);
        assert.ok(
          fs.existsSync(target) || fs.existsSync(`${target}.d.ts`),
          `the entry's relative specifier does not resolve: ${spec}`,
        );
      }
    });

    test("the version constants are declared exactly once", () => {
      const types = fs.readFileSync(path.join(DIST, "index.d.ts"), "utf-8");
      const declarations = [
        ...types.matchAll(/declare const (SPACES_PACKAGE_\w+)/g),
      ].map((m) => m[1]);
      assert.deepEqual(
        [...declarations].sort(),
        ["SPACES_PACKAGE_NAME", "SPACES_PACKAGE_VERSION"],
        "each version constant is declared exactly once",
      );
    });

    test("the entry JS resolves its chunks relatively (no bare first-party imports)", () => {
      const entry = fs.readFileSync(path.join(DIST, "index.js"), "utf-8");
      const specifiers = [...entry.matchAll(/from\s+"([^"]+)"/g)].map(
        (m) => m[1],
      );
      assert.ok(specifiers.length > 0, "the entry imports at least one chunk");
      for (const spec of specifiers) {
        assert.ok(spec.startsWith("./"), `entry import is relative: ${spec}`);
      }
    });

    test("the agent entry is self-contained: it loads no chunk and no React", () => {
      const agent = fs.readFileSync(path.join(DIST, "agent.js"), "utf-8");
      assert.doesNotMatch(
        agent,
        /\bfrom\s+["']|\bimport\s*\(\s*["']/,
        "agent.js imports nothing",
      );
      assert.ok(
        agent.length < 64 * 1024,
        `the headless agent API must stay small, was ${agent.length} bytes`,
      );
      assert.ok(
        fs.existsSync(path.join(DIST, "agent.d.ts")),
        "agent.d.ts emitted",
      );
    });

    test("code-splitting: the entry is small and the views are their own chunks", () => {
      const entry = fs.statSync(path.join(DIST, "index.js")).size;
      const views = fs.statSync(path.join(DIST, "views.js")).size;
      const providers = fs.statSync(path.join(DIST, "providers.js")).size;
      assert.ok(
        entry < 16 * 1024,
        `the entry must stay small, was ${entry} bytes`,
      );
      assert.ok(
        views < 16 * 1024,
        `the views facade must stay small, was ${views} bytes`,
      );
      assert.ok(
        providers < 16 * 1024,
        `the providers facade must stay small, was ${providers} bytes`,
      );

      const chunks = walk(DIST).filter((file) =>
        /^dist\/chunks\/.*\.js$/.test(file),
      );
      assert.ok(
        chunks.length > 0,
        "the build emitted at least one lazily loaded chunk",
      );
      const heavy = chunks.some(
        (file) => fs.statSync(path.join(PACKAGE_DIR, file)).size > 64 * 1024,
      );
      assert.ok(
        heavy,
        "at least one chunk carries the heavy views (the split is real)",
      );
    });

    test("no unexpected files are emitted (dist is within the publish allowlist)", () => {
      const allowedExact = new Set(declaredArtifacts(pkg));
      const allowedPrefixes = pkg.files
        .filter((spec) => spec.endsWith("/"))
        .map((spec) => spec);
      const unexpected = walk(DIST).filter((file) => {
        if (allowedExact.has(file)) return false;
        return !allowedPrefixes.some((prefix) => file.startsWith(prefix));
      });
      assert.deepEqual(
        unexpected,
        [],
        `unexpected files in dist/: ${unexpected.join(", ")}`,
      );
    });

    test("the artifact ships no source maps or test files", () => {
      const offenders = walk(DIST).filter((file) =>
        /\.map$|\.test\.|\.spec\./.test(file),
      );
      assert.deepEqual(
        offenders,
        [],
        `unexpected files in dist/: ${offenders.join(", ")}`,
      );
    });

    test("the emitted stylesheet is at its declared stable path and carries the views styles", () => {
      // ws.5 (SP-160 §160a): the styles are a first-class, explicitly-named
      // artifact — `dist/spaces.css`, reachable as
      // `@sprout-foundry/spaces/styles.css` — not an incidental
      // `chunks/*.css` emitted because a `.css` import happened to be reachable.
      // Assert the content survived the library build and the scoping pass.
      assert.ok(
        fs.existsSync(path.join(DIST, "spaces.css")),
        "the build emits dist/spaces.css",
      );
      const css = readSheet();
      assert.ok(
        css.includes(".sprout-views-layout"),
        "the emitted stylesheet carries the layout styles",
      );
      assert.ok(
        css.includes(".themed-dialog-overlay"),
        "the emitted stylesheet carries the component styles",
      );
    });

    test("the stylesheet leaks no global CSS outside the workspace root", async () => {
      // ws.5 (SP-160 §160a): loading the stylesheet on a host page must not style
      // the host's DOM outside the mounted workspace. No selector may survive
      // that would match a host-owned element — the app's token block, its
      // theme guards, its element resets and its bare-attribute rules are all
      // re-scoped to the workspace root class the `SproutSpaces` root
      // renders. The predicate is the scoping pass's own, so a new leak form is
      // reported here rather than passing silently.
      const leaks = await globalLeaks(readSheet());
      assert.deepEqual(
        leaks,
        [],
        `the stylesheet leaks global selectors onto the host page: ${leaks.join(", ")}`,
      );
    });

    test("the stylesheet keeps the spaces-root scope the views mount into", () => {
      // The other side of the same property: scoping must not delete the
      // spaces-rooted rules. The views root class is still styled, and the
      // light-theme logo guards that used to be written on `:root` are now
      // guarded on the workspace root instead.
      const css = readSheet();
      assert.ok(
        css.includes(".sprout-views-layout"),
        "the spaces-rooted layout styles survive scoping",
      );
      assert.ok(
        /\.sprout-spaces\[data-theme=light\]/.test(css),
        "the light-theme guards are scoped to the workspace root",
      );
    });
  },
);

// ── Content-hashed WASM (SP-160 §160e, Acceptance criteria 6) ──────────

describe(
  "the package ships content-hashed WASM and a manifest",
  { skip: !built && "packages/spaces/dist not built" },
  () => {
    // "Upgrading the package changes the WASM asset URLs": the package emits
    // sprout.<hash>.wasm / wasm_exec.<hash>.js plus wasm-manifest.json under
    // dist/wasm/, the same shape the loader (webui/src/services/wasmShell.ts)
    // reads. The names are content-derived (the shared hashing helper in
    // scripts/build-webui-dist.mjs over the source bytes), so a changed binary
    // changes the URL a host resolves. `./wasm/` is a declared subpath export,
    // so a host serves the directory without guessing its path.
    const WASM_DIR = path.join(DIST, "wasm");
    const manifestPath = path.join(WASM_DIR, "wasm-manifest.json");

    test("dist/wasm/ is emitted with a manifest and the hashed assets", () => {
      assert.ok(
        fs.existsSync(manifestPath),
        "the build emits dist/wasm/wasm-manifest.json",
      );
      const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf-8"));
      assert.equal(
        manifest.version,
        1,
        "the manifest carries the loader's version",
      );

      for (const logical of ["sprout.wasm", "wasm_exec.js"]) {
        const hashed = manifest.files?.[logical];
        assert.ok(hashed, `the manifest names a hashed ${logical}`);
        assert.ok(
          fs.existsSync(path.join(WASM_DIR, hashed)),
          `the manifest's ${logical} → ${hashed} exists on disk`,
        );
      }
    });

    test("the manifest's names match the emitted files exactly", () => {
      const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf-8"));
      const emitted = fs.readdirSync(WASM_DIR);
      // Every name the manifest points at is present in the emitted directory.
      for (const name of Object.values(manifest.files ?? {})) {
        assert.ok(
          emitted.includes(name),
          `the manifest name ${name} is an emitted file`,
        );
      }
      assert.ok(
        emitted.includes("wasm-manifest.json"),
        "the manifest is emitted in dist/wasm/",
      );
    });

    test("the hashed names are derived from the source WASM content", async () => {
      // Recompute the hash from the source bytes with the SAME helper the build
      // uses: the emitted name is provably content-derived, not incidental.
      const { buildWasmManifest } = await import(
        pathToFileURL(path.join(ROOT, "scripts/build-webui-dist.mjs")).href
      );
      const sourceDir = path.join(ROOT, "webui/public/wasm");
      const entries = {};
      for (const logical of ["sprout.wasm", "wasm_exec.js"]) {
        const from = path.join(sourceDir, logical);
        if (fs.existsSync(from)) entries[logical] = fs.readFileSync(from);
      }
      assert.ok(
        entries["sprout.wasm"],
        "webui/public/wasm/sprout.wasm is present (run `make build-wasm`)",
      );
      const expected = buildWasmManifest(entries);
      const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf-8"));
      assert.equal(
        manifest.wasm,
        expected.wasm,
        "the emitted wasm name is the source content's hash",
      );
      assert.equal(
        manifest.wasmExec,
        expected.wasmExec,
        "the emitted wasmExec name is the source content's hash",
      );
    });

    test("the names are the standard hashed shape the loader resolves", () => {
      const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf-8"));
      assert.match(manifest.wasm, /^sprout\.[0-9a-f]{10}\.wasm$/);
      assert.match(manifest.wasmExec, /^wasm_exec\.[0-9a-f]{10}\.js$/);
    });

    test("the package declares the wasm/ directory as the publish allowlist entry", () => {
      // The emitted directory must be in `files` so a host installing the
      // package actually receives it (the artifact test's "no unexpected files"
      // check is the other half), and reachable through a subpath export so a
      // host can resolve its path without hard-coding the layout.
      assert.ok(
        pkg.files.includes("dist/wasm/"),
        "package.json files includes dist/wasm/",
      );
      assert.equal(
        pkg.exports["./wasm/"],
        "./dist/wasm/",
        "package.json exports a ./wasm/ subpath",
      );
    });

    test("the package ships exactly one WASM binary and one wasm_exec", () => {
      // The regression this guards: emitting both a content-hashed copy and a
      // fixed-name fallback ships the ~62 MB binary twice. A host serving
      // dist/wasm/ always has the manifest, so the loader resolves the hashed
      // name and the fixed-name copy is pure dead weight. Exactly one of each.
      const emitted = fs.readdirSync(WASM_DIR);
      const wasmFiles = emitted.filter((name) => name.endsWith(".wasm"));
      const execFiles = emitted.filter((name) =>
        /^wasm_exec.*\.js$/.test(name),
      );
      assert.deepEqual(
        wasmFiles,
        [JSON.parse(fs.readFileSync(manifestPath, "utf-8")).wasm],
        `exactly one WASM binary must ship, found: ${wasmFiles.join(", ")}`,
      );
      assert.deepEqual(
        execFiles,
        [JSON.parse(fs.readFileSync(manifestPath, "utf-8")).wasmExec],
        `exactly one wasm_exec must ship, found: ${execFiles.join(", ")}`,
      );
    });

    test("the WASM payload is within the single-copy size budget", () => {
      // The duplication guard. Measured on this artifact: the single hashed
      // sprout.wasm is ~62 MB (62,027,995 bytes ≈ 59.2 MiB); the de-duplicated
      // dist/wasm/ is that binary plus the ~33 KB wasm_exec and the ~200 B
      // manifest. Before de-duplication the payload was ~2× (a fixed-name copy
      // of the same ~62 MB binary).
      //
      // The reference is the measured single hashed wasm, not a hardcoded
      // absolute: budget = single-copy size × 1.5. That is a REAL guard — a
      // second ~equal copy lands at ~2× (fails), while a moderately larger
      // binary (up to +50 %) still passes with headroom, so a legitimate WASM
      // growth is not a spurious failure. The message names the measured values
      // so a regression is diagnosable.
      const wasmFiles = fs
        .readdirSync(WASM_DIR)
        .filter((name) => name.endsWith(".wasm"));
      assert.equal(
        wasmFiles.length,
        1,
        `the package must ship a single WASM binary, found: ${wasmFiles.join(", ")}`,
      );
      const singleWasmBytes = fs.statSync(
        path.join(WASM_DIR, wasmFiles[0]),
      ).size;
      const totalWasmBytes = wasmFiles.reduce(
        (sum, name) => sum + fs.statSync(path.join(WASM_DIR, name)).size,
        0,
      );
      const budget = singleWasmBytes * 1.5;
      assert.ok(
        totalWasmBytes <= budget,
        `the WASM payload is ${totalWasmBytes} bytes over ${wasmFiles.length} file(s); ` +
          `budget is ${budget} bytes (single hashed wasm is ${singleWasmBytes} bytes). ` +
          "A second WASM copy (the old fixed-name fallback) doubled this — the package ships one.",
      );

      // And the whole unpacked directory is roughly one WASM plus the small
      // js/manifest — not the ~2× payload a duplicate produces. Slack is a
      // fraction of the single copy (the js and manifest are ~33 KB), so this
      // scales with the binary rather than pinning an absolute ceiling.
      const totalDirBytes = fs
        .readdirSync(WASM_DIR)
        .reduce(
          (sum, name) => sum + fs.statSync(path.join(WASM_DIR, name)).size,
          0,
        );
      assert.ok(
        totalDirBytes <= singleWasmBytes * 1.05,
        `dist/wasm/ unpacks to ${totalDirBytes} bytes; expected one WASM plus the small ` +
          `js/manifest (≤ ${singleWasmBytes * 1.05} bytes, i.e. single wasm + 5% slack).`,
      );
    });
  },
);

// ── Lazy loading (SP-160 Acceptance criteria 5) ────────────────────────

describe(
  "lazy loading: the entry loads no editor or WASM code",
  { skip: !built && "packages/spaces/dist not built" },
  () => {
    // "Importing the package loads no editor or WASM code until a space opens":
    // importing is evaluating `dist/index.js`, which eager-fetches exactly the
    // static import graph below (transitively). Dynamic imports are the lazy
    // boundary — a chunk reached only through one is NOT in this set.
    const graph = staticImportGraph("dist/index.js");
    const contents = [...graph].map((file) => [
      file,
      fs.readFileSync(path.join(PACKAGE_DIR, file), "utf-8"),
    ]);

    // The chunks that carry the editor / WASM loader, identified across the whole
    // artifact. The size- and identity-based assertions below do not depend on
    // the markers surviving minification, so a re-bundled editor cannot slip past
    // by having its literals renamed.
    const allChunks = walk(DIST).filter(
      (file) => file.startsWith("dist/chunks/") && file.endsWith(".js"),
    );
    const chunkSources = allChunks.map((file) => [
      file,
      fs.readFileSync(path.join(PACKAGE_DIR, file), "utf-8"),
    ]);
    const heavyChunks = chunkSources
      .filter(
        ([, source]) =>
          EDITOR_MARKERS.test(source) || WASM_MARKERS.test(source),
      )
      .map(([file]) => file);

    test("the entry graph reaches files (the walk is real, not vacuous)", () => {
      assert.ok(
        graph.size >= 2,
        `the entry statically imports at least one chunk, reached ${graph.size}`,
      );
    });

    test("no file in the entry graph contains editor code", () => {
      const offenders = contents
        .filter(([, source]) => EDITOR_MARKERS.test(source))
        .map(([file]) => file);
      assert.deepEqual(
        offenders,
        [],
        `editor code is eagerly imported by the entry: ${offenders.join(", ")}`,
      );
    });

    test("no file in the entry graph contains the WASM loader", () => {
      const offenders = contents
        .filter(([, source]) => WASM_MARKERS.test(source))
        .map(([file]) => file);
      assert.deepEqual(
        offenders,
        [],
        `the WASM loader is eagerly imported by the entry: ${offenders.join(", ")}`,
      );
    });

    test("no file in the entry graph is a heavy chunk (a renamed editor cannot evade the marker scan)", () => {
      // Minification concatenates and renames modules, so a chunk that carries
      // the editor could in principle contain no `CodeMirror` literal. A size
      // ceiling is independent of naming: the editor bundle is hundreds of
      // kilobytes, so any eager file above this cap is a regression whatever it
      // is called. This is the assertion that does not depend on the markers.
      const CAP = 64 * 1024;
      const offenders = contents
        .map(([file]) => [file, fs.statSync(path.join(PACKAGE_DIR, file)).size])
        .filter(([, size]) => size > CAP)
        .map(([file, size]) => `${file} (${size} bytes)`);
      assert.deepEqual(
        offenders,
        [],
        `the entry eagerly loads a heavy chunk: ${offenders.join(", ")}`,
      );
    });

    test("the editor and WASM chunks exist but are NOT in the entry graph", () => {
      // The split must be real, not a deletion of the functionality: the editor
      // and the WASM agent are still built, in chunks the entry does not
      // statically import. Asserting the known-heavy chunks are absent from the
      // static graph checks the boundary by chunk identity, not by re-reading
      // markers the minifier could have renamed.
      assert.ok(
        heavyChunks.length > 0,
        "a chunk carries the editor or WASM loader",
      );
      const eagerlyReached = heavyChunks.filter((file) => graph.has(file));
      assert.deepEqual(
        eagerlyReached,
        [],
        `a heavy chunk is in the entry's static graph: ${eagerlyReached.join(", ")}`,
      );
    });

    test("the heavy chunks are loaded by the views/providers entries, not the package entry", () => {
      // The lazy boundary in this package is the entry point, not a dynamic
      // import: a host imports the `views` (or `providers`) entry when it mounts
      // a space, and that entry pulls the heavy chunks. Prove the split is real
      // by chunk identity — at least one heavy chunk is statically reachable from
      // the `views` entry and none from the package entry (asserted above).
      const viewsGraph = staticImportGraph("dist/views.js");
      const reachableFromViews = heavyChunks.filter((file) =>
        viewsGraph.has(file),
      );
      assert.ok(
        reachableFromViews.length > 0,
        `the views entry must load the heavy chunks (heavy: ${heavyChunks.join(", ")})`,
      );
    });
  },
);

// ── The light builder entry ─────────────────────────────────────────────

describe(
  "builder entry: chat + preview + layout without editor, terminal or git",
  { skip: !built && "packages/spaces/dist not built" },
  () => {
    // `@sprout-foundry/spaces/builder` is the light embed entry: the chat
    // view, the preview panes, the changes panel and the file tree, arranged
    // by `BuilderLayout`. It must never statically reach the editor
    // (CodeMirror), the terminal (xterm) or the git stack (isomorphic-git),
    // which the `views` entry carries. Dynamic imports are lazy boundaries,
    // so `staticImportGraph` is the right measure here.
    const graph = staticImportGraph("dist/builder.js");
    const contents = [...graph].map((file) => [
      file,
      fs.readFileSync(path.join(PACKAGE_DIR, file), "utf-8"),
    ]);

    test("the builder facade is a thin re-export (it does not bundle the views)", () => {
      const size = fs.statSync(path.join(PACKAGE_DIR, "dist/builder.js"))
        .size;
      assert.ok(size < 16 * 1024, `dist/builder.js is ${size} bytes`);
    });

    test("the builder graph reaches files (the walk is real, not vacuous)", () => {
      assert.ok(
        graph.size >= 2,
        `the builder statically imports at least one chunk, reached ${graph.size}`,
      );
    });

    test("no file in the builder graph contains editor code", () => {
      const offenders = contents
        .filter(([, source]) => /@codemirror\/|cm-editor/.test(source))
        .map(([file]) => file);
      assert.deepEqual(
        offenders,
        [],
        `editor code is eagerly imported by the builder: ${offenders.join(", ")}`,
      );
    });

    test("no file in the builder graph contains the WASM loader", () => {
      const offenders = contents
        .filter(([, source]) => WASM_MARKERS.test(source))
        .map(([file]) => file);
      assert.deepEqual(
        offenders,
        [],
        `the WASM loader is eagerly imported by the builder: ${offenders.join(", ")}`,
      );
    });

    test("no file in the builder graph contains the git stack", () => {
      const offenders = contents
        .filter(([, source]) => GIT_MARKERS.test(source))
        .map(([file]) => file);
      assert.deepEqual(
        offenders,
        [],
        `the git stack is eagerly imported by the builder: ${offenders.join(", ")}`,
      );
    });

    test("no file in the builder graph contains editor context code", () => {
      // The builder drops `SproutProviders` on purpose: the wrapper nests
      // `EditorManagerProvider` (buffer/pane state), so a graph assertion on
      // CodeMirror alone would pass while the builder still eagerly builds
      // the editor's state machinery. These are the provider-stack markers
      // the wrapper inlines.
      const offenders = contents
        .filter(([, source]) =>
          /BufferManagerContext|PaneManagerContext|EditorManagerContext|useUnsavedChangesWarning/.test(source),
        )
        .map(([file]) => file);
      assert.deepEqual(
        offenders,
        [],
        `editor context code is eagerly imported by the builder: ${offenders.join(", ")}`,
      );
    });

    test("no file in the builder graph contains Prettier", () => {
      const offenders = contents
        .filter(([, source]) => /prettier\/standalone|prettier\/plugins/.test(source))
        .map(([file]) => file);
      assert.deepEqual(
        offenders,
        [],
        `Prettier is eagerly imported by the builder: ${offenders.join(", ")}`,
      );
    });

    test("the builder entry exports the light views and the layout", () => {
      const source = fs.readFileSync(
        path.join(PACKAGE_DIR, "dist/builder.js"),
        "utf-8",
      );
      for (const name of [
        "BuilderLayout",
        "resolveBuilderArrangement",
        "DEFAULT_BUILDER_ARRANGEMENT",
        "DEFAULT_BUILDER_PROPS",
        "BUILDER_VIEWS_BY_KIND",
        "ChatView",
        "AgentChangesPanel",
        "FileTree",
        "PreviewPane",
        "PreviewPanel",
        "usePreviewStatus",
        "SpacesChatProvider",
        "useSpacesChat",
      ]) {
        assert.ok(source.includes(name), `builder.js does not export ${name}`);
      }
      // The provider wrapper is not on the builder surface: it nests the
      // editor context stack, so a host mounts `./providers` itself.
      assert.ok(
        !/export\s*\{[^}]*\bSproutProviders\b/.test(source),
        "builder.js must not export SproutProviders",
      );
      // The terminal, editor and git views belong to the `views` entry only.
      // Match export specifiers, not bare substrings: an identifier merely
      // containing "Editor" (e.g. a type) is not the editor view.
      for (const name of ["SpacesTerminalView", "SpacesGitView", "SpacesSearchView", "Editor"]) {
        assert.ok(
          !new RegExp(`export\\s*\\{[^}]*\\b${name}\\b`).test(source),
          `builder.js must not export the heavy view ${name}`,
        );
      }
    });

    test("the builder declaration is emitted alongside the facade", () => {
      assert.ok(
        fs.existsSync(path.join(PACKAGE_DIR, "dist/builder.d.ts")),
        "dist/builder.d.ts is missing",
      );
    });
  },
);

// ── No platform calls on import ────────────────────────────────────────

describe(
  "no platform calls on import",
  { skip: !built && "packages/spaces/dist not built" },
  () => {
    // Importing the package must not reach the bootstrap adapter (its module
    // scope fetches /api/bootstrap and installs an adapter) nor resolve platform
    // entitlements (the cloud host's /billing/status). Both used to sit in the
    // entry's static graph and run at module scope; the resolved data now arrives
    // through the host's transport instead, and entitlements resolve lazily.
    const graph = staticImportGraph("dist/index.js");
    const sources = [...graph].map((file) => [
      file,
      fs.readFileSync(path.join(PACKAGE_DIR, file), "utf-8"),
    ]);

    test("the entry graph reaches files (the walk is real, not vacuous)", () => {
      assert.ok(
        graph.size >= 2,
        `the entry statically imports at least one chunk, reached ${graph.size}`,
      );
    });

    test("no file in the entry graph carries the bootstrap-adapter fetch on import", () => {
      const offenders = sources
        .filter(
          ([, source]) =>
            /bootstrapAdapter/.test(source) || /\/api\/bootstrap/.test(source),
        )
        .map(([file]) => file);
      assert.deepEqual(
        offenders,
        [],
        `the bootstrap adapter is in the entry graph: ${offenders.join(", ")}`,
      );
    });

    test("importing the built entry performs no fetch", () => {
      // The behavioral guard: a child node process stubs global.fetch before
      // importing the built entry, then asserts no call was made at import time.
      // Out-of-process keeps the runner's own module cache and globals untouched,
      // and the assertion is exactly what a host observes. A module-scope
      // /api/bootstrap or /billing/status call would make `calls` non-empty.
      const probe = `
      const calls = [];
      globalThis.fetch = (...args) => { calls.push(args); return Promise.resolve({ ok: false }); };
      await import(${JSON.stringify(pathToFileURL(path.join(PACKAGE_DIR, "dist/index.js")).href)});
      await new Promise((resolve) => setTimeout(resolve, 300));
      process.stdout.write(String(calls.length));
    `;
      const result = spawnSync(
        process.execPath,
        ["--input-type=module", "-e", probe],
        {
          encoding: "utf-8",
          timeout: 30_000,
        },
      );
      assert.equal(
        result.status,
        0,
        `the entry import probe exited ${result.status}: ${result.stderr}`,
      );
      assert.equal(
        result.stdout.trim(),
        "0",
        "importing the package performed a fetch at module scope",
      );
    });
  },
);

describe(
  "source is not published",
  { skip: !built && "packages/spaces/dist not built" },
  () => {
    test("the publish allowlist never includes src/ or the vite config", () => {
      for (const spec of pkg.files) {
        assert.ok(
          !spec.startsWith("src"),
          `files must not publish source: ${spec}`,
        );
        assert.ok(
          !spec.includes("tsconfig") && !spec.includes("vite.config"),
          `files must not publish config: ${spec}`,
        );
      }
    });
  },
);

// ── Installable by a host ──────────────────────────────────────────────

describe("a host can install the published package", () => {
  test("no installed dependency uses a file: or link: specifier", () => {
    for (const field of [
      "dependencies",
      "peerDependencies",
      "optionalDependencies",
    ]) {
      for (const [name, spec] of Object.entries(pkg[field] ?? {})) {
        assert.ok(
          !/^(file|link):/.test(spec),
          `${field}.${name} is not installable from a registry: ${spec}`,
        );
      }
    }
  });

  test("react and react-dom are peer dependencies, never regular ones", () => {
    for (const name of ["react", "react-dom"]) {
      assert.ok(pkg.peerDependencies?.[name], `${name} is a peer dependency`);
      assert.ok(
        !pkg.dependencies?.[name],
        `${name} must not be a regular dependency`,
      );
    }
  });
});

describe(
  "the build keeps peer dependencies external",
  { skip: !built && "packages/spaces/dist not built" },
  () => {
    const scripts = () => walk(DIST).filter((file) => file.endsWith(".js"));

    test("no React internals are bundled into dist/", () => {
      const offenders = scripts().filter((file) => {
        const source = fs.readFileSync(path.join(PACKAGE_DIR, file), "utf-8");
        return /__SECRET_INTERNALS_DO_NOT_USE|ReactCurrentOwner|react\.production\.min/.test(
          source,
        );
      });
      assert.deepEqual(
        offenders,
        [],
        `React is bundled into: ${offenders.join(", ")}`,
      );
    });

    test("React is imported from the host by bare specifier", () => {
      const imports = scripts().flatMap((file) => {
        const source = fs.readFileSync(path.join(PACKAGE_DIR, file), "utf-8");
        return [
          ...source.matchAll(/from\s*["'](react(?:-dom)?(?:\/[^"']*)?)["']/g),
        ].map((m) => m[1]);
      });
      assert.ok(
        imports.includes("react"),
        "the build imports react from the host",
      );
    });

    test("declarations resolve entirely within the package", () => {
      // The published `types` entry must resolve for a host that has only the
      // package's `dist/`: no `../../../webui/...` path out of the package, no
      // nonexistent `@sprout-foundry/spaces-webui` namespace, and no bare
      // import of a package the host does not install (the bundled `@sprout/ui`
      // must be inlined). `react`/`react-dom` are the only allowed externals —
      // they are peer dependencies the host provides.
      const declarations = walk(DIST).filter((file) => file.endsWith(".d.ts"));
      assert.ok(declarations.length > 0, "the package emits declarations");
      const offenders = declarations.filter((file) => {
        const source = fs.readFileSync(path.join(PACKAGE_DIR, file), "utf-8");
        return /from\s*["'](?:(?:\.\.\/)+webui\/|@sprout-foundry\/workspace-webui)/.test(
          source,
        );
      });
      assert.deepEqual(
        offenders,
        [],
        `declarations reference files outside the package: ${offenders.join(", ")}`,
      );

      // Every bare import specifier that survives must be a peer (react).
      const bareOffenders = [];
      for (const file of declarations) {
        const source = fs.readFileSync(path.join(PACKAGE_DIR, file), "utf-8");
        for (const match of source.matchAll(/(?:^|[;}])\s*(?:import|export)\b[^;]*?\bfrom\s*["']([^"']+)["']/g)) {
          const spec = match[1];
          if (!/^react(-dom)?(\/|$)/.test(spec))
            bareOffenders.push(`${file}: ${spec}`);
        }
      }
      assert.deepEqual(
        bareOffenders,
        [],
        `declarations import a package a host does not install: ${bareOffenders.join(", ")}`,
      );
    });

    test("a scratch TypeScript project type-checks the package against dist/ alone", () => {
      // The end-to-end proof of self-containment: a host project that maps
      // `@sprout-foundry/spaces` to `packages/spaces/dist` (and has only
      // the repo's React types available — no `webui/src`) must type-check
      // importing the package's public surface. This is what a real host does.
      const scratch = fs.mkdtempSync(
        path.join(os.tmpdir(), "workspace-types-"),
      );
      try {
        fs.writeFileSync(
          path.join(scratch, "tsconfig.json"),
          JSON.stringify(
            {
              compilerOptions: {
                strict: true,
                noEmit: true,
                skipLibCheck: true,
                module: "ESNext",
                moduleResolution: "bundler",
                jsx: "react-jsx",
                lib: ["DOM", "DOM.Iterable", "ES2020"],
                target: "ES2020",
                baseUrl: scratch,
                paths: {
                  "@sprout-foundry/spaces": [path.join(DIST, "index.d.ts")],
                  react: [path.join(ROOT, "node_modules/react")],
                  "react/jsx-runtime": [
                    path.join(ROOT, "node_modules/react/jsx-runtime"),
                  ],
                },
              },
              include: ["index.ts"],
            },
            null,
            2,
          ),
        );
        fs.writeFileSync(
          path.join(scratch, "index.ts"),
          [
            "import {",
            "  localHost,",
            "  HostProvider,",
            "  useHost,",
            "  headlessHost,",
            "  type SproutHost,",
            "  type HostCapabilities,",
            "} from '@sprout-foundry/spaces';",
            "",
            "const host: SproutHost = localHost;",
            "const caps: HostCapabilities = host.capabilities;",
            "void headlessHost();",
            "export function useIt(): unknown {",
            "  return [HostProvider, useHost, caps];",
            "}",
            "",
          ].join("\n"),
        );

        // `node <typescript/bin/tsc>`: the `.bin/tsc` shim is a POSIX shell
        // script CreateProcess cannot execute on Windows (see
        // packages/spaces/scripts/bundle-dts.mjs).
        const require = createRequire(import.meta.url);
        const tsc = require.resolve("typescript/bin/tsc");
        const result = spawnSync(
          process.execPath,
          [tsc, "-p", path.join(scratch, "tsconfig.json")],
          {
            encoding: "utf-8",
          },
        );
        assert.equal(
          result.status,
          0,
          `a host importing the package's types failed to type-check:\n${result.stdout}${result.stderr}`,
        );
      } finally {
        fs.rmSync(scratch, { recursive: true, force: true });
      }
    });
  },
);

// ── Consumer smoke: the packed tarball in a real host app ──────────────

describe(
  "a host can consume the packed tarball",
  { skip: !built && "packages/spaces/dist not built" },
  () => {
    test("packing, installing into a scratch Vite React 18 app, type-checking and building all pass with a single React copy", () => {
      // The end-to-end proof a host actually consumes: `npm pack` the package,
      // stand the tarball up as an installed dependency of a scratch
      // TypeScript + Vite React 18 app outside the repo, and require
      // `tsc --noEmit` and `vite build` to pass with the app bundling exactly
      // one React copy. The heavy lifting lives in its own script (runnable on
      // its own: `node --test docs/__tests__/spaces-consumer.test.mjs`) so
      // the manifest of assertions here stays readable; this runs it and
      // surfaces its output when it fails.
      const consumerTest = path.join(
        "docs/__tests__/spaces-consumer.test.mjs",
      );
      const result = spawnSync(process.execPath, ["--test", consumerTest], {
        cwd: ROOT,
        encoding: "utf-8",
        maxBuffer: 64 * 1024 * 1024,
        timeout: 300_000,
      });
      assert.equal(
        result.status,
        0,
        `the packed package failed the consumer smoke test:\n${result.stdout}${result.stderr}`,
      );
      assert.match(
        result.stdout,
        /single React copy/,
        "the consumer test ran its React-copy assertion",
      );
    });
  },
);
