/// <reference types="vitest/globals" />
import { defineConfig } from 'vite';
import path from 'path';

// On Android/Termux, @swc/core native bindings are unavailable (no linux-arm64-gnu
// binary for the android kernel). Fall back to the Babel-based React plugin.
const useSwc = process.platform !== 'android' && !process.env.TERMUX_VERSION;
// eslint-disable-next-line @typescript-eslint/no-require-imports
const reactPlugin = useSwc ? require('@vitejs/plugin-react-swc').default : require('@vitejs/plugin-react').default;

// https://vite.dev/config/
export default defineConfig(({ mode, command }) => {
  // Production optimizations key off the build command, NOT the mode label.
  // Cloud/local builds run `vite build --mode cloud|localbuild` — a mode name
  // is a config-selection label, not a production signal, so
  // `mode === 'production'` would silently disable treeshake/debugger-dropping
  // for exactly the shipped bundles. Vite keeps NODE_ENV=production for
  // `build` whatever the mode, so `command === 'build'` is the reliable test.
  const isProd = command === 'build';

  // Cloud-mode builds are served by the platform under /webui/ (Mode C
  // browser IDE). The platform's root catch-all is the dashboard SPA, so
  // root-absolute asset URLs (/assets/*) from this build would be answered
  // with the dashboard's index.html (text/html) and the browser would
  // reject the module scripts — blank page. Local E2E builds already pass
  // --base=/webui/ explicitly (platform/scripts/run-e2e-tests.sh), and the
  // release bundle builder (scripts/build-webui-dist.mjs --mode cloud, used
  // by .github/workflows/release.yml) passes --mode cloud for the same
  // reason; this default makes plain `vite build --mode cloud` (platform
  // CI's build:cloud) correct too. An explicit --base flag still wins.
  const isCloud = mode === 'cloud';

  // Track R (--native-fs): set by scripts/build-webui-dist.mjs when invoked
  // with --native-fs. When exactly '1', the WASM/OPFS-backed FS leaf modules
  // are aliased to type-compatible stubs (src/services/nativeFsStubs/) so the
  // whole FS subsystem is hard-excluded from the bundle — the native shell
  // provides those capabilities natively. Default builds, `vite dev`, and
  // vitest never set the flag, so they see no aliases and no behavior change.
  // Rollback = rebuild without the flag.
  const isNativeFs = process.env.VITE_SPROUT_NATIVE_FS === '1';
  const nativeFsStubsDir = path.resolve(__dirname, './src/services/nativeFsStubs');
  // More-specific aliases (stub regexes) are placed BEFORE the `@` alias.
  // All current importers use relative specifiers, so the relative-form
  // entries are what actually perform the exclusion; the @/services/ entry
  // covers alias-form specifiers.
  const nativeFsStubAliases: { find: RegExp; replacement: string }[] = isNativeFs
    ? [
        {
          find: /^@\/services\/(fileAccess|repoVfsBridge|opfsReplica|wasmShell)(?:\.js)?$/,
          replacement: `${nativeFsStubsDir}/$1`,
        },
        {
          find: /^\.\/(fileAccess|repoVfsBridge|opfsReplica|wasmShell)(?:\.js)?$/,
          replacement: `${nativeFsStubsDir}/$1`,
        },
        {
          find: /^(?:\.\.\/)+services\/(fileAccess|repoVfsBridge|opfsReplica|wasmShell)(?:\.js)?$/,
          replacement: `${nativeFsStubsDir}/$1`,
        },
      ]
    : [];

  // Track R (--native-terminal, R-3): set by scripts/build-webui-dist.mjs
  // when invoked with --native-terminal. When exactly '1', the terminal
  // transport module (services/terminalWebSocket) is aliased to its
  // type-compatible no-op stand-in (src/services/nativeTerminalStubs/) so
  // the PTY/WASM terminal transport is hard-excluded from the bundle —
  // the native shell provides the terminal natively. Default builds,
  // `vite dev`, and vitest never set the flag, so they see no aliases and
  // no behavior change. Rollback = rebuild without the flag. (Mirrors the
  // --native-fs seam above; the two flag sets are additive — a
  // --native-fs --native-terminal build activates both alias sets.)
  const isNativeTerminal = process.env.VITE_SPROUT_NATIVE_TERMINAL === '1';
  const nativeTerminalStubsDir = path.resolve(__dirname, './src/services/nativeTerminalStubs');
  // More-specific aliases (stub regexes) are placed BEFORE the `@` alias
  // (same ordering rule as the native-fs set). All current importers use
  // relative specifiers, so the relative-form entries are what actually
  // perform the exclusion; the @/services/ entry covers alias-form
  // specifiers.
  const nativeTerminalStubAliases: { find: RegExp; replacement: string }[] = isNativeTerminal
    ? [
        {
          find: /^@\/services\/(terminalWebSocket)(?:\.js)?$/,
          replacement: `${nativeTerminalStubsDir}/$1`,
        },
        {
          find: /^\.\/(terminalWebSocket)(?:\.js)?$/,
          replacement: `${nativeTerminalStubsDir}/$1`,
        },
        {
          find: /^(?:\.\.\/)+services\/(terminalWebSocket)(?:\.js)?$/,
          replacement: `${nativeTerminalStubsDir}/$1`,
        },
      ]
    : [];

  // Track R (--native-chat, R-4): set by scripts/build-webui-dist.mjs when
  // invoked with --native-chat. When exactly '1', the chat transport module
  // (services/api/chatApi) is aliased to its type-compatible no-op stand-in
  // (src/services/nativeChatStubs/) so the fetch/SSE agent-turn chat
  // transport is hard-excluded from the bundle — the native shell provides
  // chat natively. Default builds, `vite dev`, and vitest never set the flag,
  // so they see no aliases and no behavior change. Rollback = rebuild without
  // the flag. (Mirrors the --native-terminal seam above; the three flag sets
  // are additive — a --native-fs --native-terminal --native-chat build
  // activates all three alias sets.)
  const isNativeChat = process.env.VITE_SPROUT_NATIVE_CHAT === '1';
  const nativeChatStubsDir = path.resolve(__dirname, './src/services/nativeChatStubs');
  // More-specific aliases (stub regexes) are placed BEFORE the `@` alias
  // (same ordering rule as the native-terminal set). The real module lives at
  // services/api/chatApi (NOT at the services root), so the relative-form
  // entries must handle BOTH `./api/chatApi` (importers inside services/) and
  // `(?:../)+api/chatApi` / `(?:../)+services/api/chatApi` (importers in
  // components/ and hooks/); the @/services/ entry covers alias-form
  // specifiers.
  const nativeChatStubAliases: { find: RegExp; replacement: string }[] = isNativeChat
    ? [
        {
          find: /^@\/services\/api\/(chatApi)(?:\.js)?$/,
          replacement: `${nativeChatStubsDir}/$1`,
        },
        {
          find: /^\.\/(api\/)?(chatApi)(?:\.js)?$/,
          replacement: `${nativeChatStubsDir}/$2`,
        },
        {
          find: /^(?:\.\.\/)+(?:services\/)?api\/(chatApi)(?:\.js)?$/,
          replacement: `${nativeChatStubsDir}/$1`,
        },
      ]
    : [];

  // Track R (--native-git, R-4): set by scripts/build-webui-dist.mjs when
  // invoked with --native-git. When exactly '1', the git client API module
  // (services/api/gitApi) is aliased to its type-compatible no-op stand-in
  // (src/services/nativeGitStubs/) so the git client API + boot wiring is
  // hard-excluded from the bundle — the native shell provides git natively.
  // Default builds, `vite dev`, and vitest never set the flag, so they see
  // no aliases and no behavior change. Rollback = rebuild without the flag.
  // (Mirrors the --native-chat seam above; the four flag sets are additive —
  // a --native-fs --native-terminal --native-chat --native-git build
  // activates all four alias sets.)
  //
  // DECISION (documented in docs/adr-0008-webui-native-seams.md, git seam):
  // ONLY the client API surface (services/api/gitApi.ts) is aliased at this
  // layer. We do NOT alias services/gitClient.ts or services/browserGit.ts.
  // Per the decoupling audit §1.4, browserGit's working tree IS the WASM VFS
  // (via the configureBrowserGit readVfsFiles/writeVfsFiles callbacks wired in
  // useAppInitialization), and gitClient shares the lightning-fs IndexedDB
  // namespace with browserGit. A deeper alias into those shared, VFS-backed
  // modules is unsafe for a *seam* (it would fight the native-FS backing the
  // working tree). The seam therefore lives at the client API surface
  // (services/api/gitApi) + the compile-time short-circuits of the boot
  // wiring (useAppInitialization), matching the audit's intent for a seam
  // (not a full swap).
  const isNativeGit = process.env.VITE_SPROUT_NATIVE_GIT === '1';
  const nativeGitStubsDir = path.resolve(__dirname, './src/services/nativeGitStubs');
  // More-specific aliases (stub regexes) are placed BEFORE the `@` alias
  // (same ordering rule as the native-chat set). The real module lives at
  // services/api/gitApi (NOT at the services root), so the relative-form
  // entries must handle BOTH `./api/gitApi` (importers inside services/) and
  // `(?:../)+api/gitApi` / `(?:../)+services/api/gitApi` (importers in
  // components/ and hooks/); the @/services/ entry covers alias-form
  // specifiers.
  const nativeGitStubAliases: { find: RegExp; replacement: string }[] = isNativeGit
    ? [
        {
          find: /^@\/services\/api\/(gitApi)(?:\.js)?$/,
          replacement: `${nativeGitStubsDir}/$1`,
        },
        {
          find: /^\.\/(api\/)?(gitApi)(?:\.js)?$/,
          replacement: `${nativeGitStubsDir}/$2`,
        },
        {
          find: /^(?:\.\.\/)+(?:services\/)?api\/(gitApi)(?:\.js)?$/,
          replacement: `${nativeGitStubsDir}/$1`,
        },
      ]
    : [];

  // SP-040-2a: Safe defaults for VITE_ vars used by RuntimeConfig bootstrap.
  // These are overridden at build time by .env files or CI environment vars.
  //
  // VITE_API_BASE_URL / VITE_WS_URL default to empty so the runtime falls
  // back to the same-origin relative URLs (services/websocket.ts:152-159
  // and services/clientSession.ts). Sprout picks a free port when 56000 is
  // in use (56001, 56003, ...), so baking an absolute ws://localhost:56000
  // here would lock the WebUI to one port and silently fail on the others.
  // The Vite dev server's /ws proxy entry routes the relative URL to the
  // configured backend in dev mode.
  const runtimeDefaults: Record<string, string> = {
    VITE_API_BASE_URL: process.env.VITE_API_BASE_URL || '',
    VITE_WS_URL: process.env.VITE_WS_URL || '',
    VITE_AUTH_MODE: process.env.VITE_AUTH_MODE || 'none',
    VITE_APP_MODE: process.env.VITE_APP_MODE || 'local',
  };

  // Convert to define format for Vite (only set if not already defined by .env)
  const defineEntries: Record<string, string> = {};
  for (const [key, value] of Object.entries(runtimeDefaults)) {
    const envKey = `import.meta.env.${key}`;
    if (!process.env[key]) {
      defineEntries[envKey] = JSON.stringify(value);
    }
  }

  return {
    define: defineEntries,
    plugins: [reactPlugin()],

    // Base URL for production builds. Cloud builds are mounted at /webui/
    // (see isCloud above); local/desktop builds are served from the root.
    base: isCloud ? '/webui/' : '/',

    // Resolve aliases
    resolve: {
      alias: [
        // Track R (--native-fs) seam: when VITE_SPROUT_NATIVE_FS=1, the four
        // FS leaf modules resolve to their nativeFsStubs/ stand-ins instead
        // of the real modules, hard-excluding the WASM/OPFS FS subsystem.
        // Empty array (no-ops) in every other build — see isNativeFs above.
        ...nativeFsStubAliases,
        // Track R (--native-terminal) seam: when VITE_SPROUT_NATIVE_TERMINAL=1,
        // the terminal transport module resolves to its nativeTerminalStubs/
        // no-op stand-in instead of the real module, hard-excluding the
        // PTY/WASM terminal transport. Empty array (no-ops) in every other
        // build — see isNativeTerminal above.
        ...nativeTerminalStubAliases,
        // Track R (--native-chat) seam: when VITE_SPROUT_NATIVE_CHAT=1,
        // the chat transport module (services/api/chatApi) resolves to its
        // nativeChatStubs/ no-op stand-in instead of the real module,
        // hard-excluding the fetch/SSE agent-turn chat transport. Empty
        // array (no-ops) in every other build — see isNativeChat above.
        ...nativeChatStubAliases,
        // Track R (--native-git) seam: when VITE_SPROUT_NATIVE_GIT=1,
        // the git client API module (services/api/gitApi) resolves to its
        // nativeGitStubs/ no-op stand-in instead of the real module,
        // hard-excluding the git client API + boot wiring. Empty array
        // (no-ops) in every other build — see isNativeGit above.
        ...nativeGitStubAliases,
        { find: '@', replacement: path.resolve(__dirname, './src') },
      ],
      // React resolves to a single version across the whole workspace: the
      // root package.json `overrides` pins react/react-dom to 18.3.1, so the
      // previous hard-pin React aliases (which fought a duplicate React 19
      // hoisted at the monorepo root) are no longer needed. `dedupe` keeps a
      // single copy of React and CodeMirror if anything ever tries to nest one.
      dedupe: [
        'react',
        'react-dom',
        '@codemirror/view',
        '@codemirror/state',
        '@codemirror/language',
        '@codemirror/commands',
        '@codemirror/autocomplete',
        '@codemirror/search',
        '@codemirror/lint',
      ],
    },

    // Build configuration
    build: {
      outDir: 'dist',
      sourcemap: false,
      rollupOptions: {
        // E-M3 component entries: standalone editor + terminal shells
        // (no React app bundle). Built alongside index.html; the native
        // app hosts these in scoped WKWebViews (D5 strategy).
        input: {
          main: 'index.html',
          editor: 'editor.html',
          terminal: 'terminal.html',
        },
        // Bundle hygiene: production drops console.{log,debug,info,warn,error}
        // and `debugger` so the shipped JS never contains the ~100 dev-time
        // log calls scattered through src/. Configured at the Rollup level
        // via Vite's esbuild minify pass.
        treeshake: isProd ? { moduleSideEffects: 'no-external' } : undefined,
        output: {
          // Function-form manualChunks so we can split @codemirror/lang-*
          // and @codemirror/legacy-modes/* (51 separate modules) into a
          // sibling chunk without hand-listing every one. The previous
          // object-form left them baked into the main index bundle.
          manualChunks(id) {
            // Per-vendor chunks for big dependencies. order matters: the
            // most-specific match (e.g. lang/legacy-modes) must come
            // before the more-general @codemirror catch-all.
            //
            // @lezer/* belongs with core @codemirror (NOT with lang-*).
            // @codemirror/language depends on @lezer/common and
            // @lezer/highlight; if @lezer lives in codemirror-langs while
            // @codemirror/language lives in codemirror, the chunks import
            // each other and Rollup emits a TDZ-failing circular bundle
            // (`Cannot access 'SO' before initialization`). Keep the
            // dependency graph one-way: langs → codemirror → (nothing).
            if (id.includes('node_modules/@codemirror/lang-')) return 'codemirror-langs';
            if (id.includes('node_modules/@codemirror/legacy-modes')) return 'codemirror-langs';
            if (id.includes('node_modules/@lezer/')) return 'codemirror';
            if (id.includes('node_modules/@codemirror/')) return 'codemirror';
            if (id.includes('node_modules/react') || id.includes('node_modules/scheduler')) return 'react';
            // CommonJS interop helpers (vite's commonjs plugin runtime):
            // without their own chunk they land in the react chunk, and
            // every module that only needs an interop helper (browserGit
            // on the standalone pages) then pulls the whole React runtime.
            if (id.includes('commonjsHelpers') || id.includes('__vite-browser-external')) return 'chunk-helpers';
            return undefined;
          },
        },
      },
    },

    // esbuild config — strip debugger from production bundles.
    // Console temporarily KEPT for cloud-mode WASM debugging.
    esbuild: isProd ? { drop: ['debugger'] } : undefined,

    // Development server
    server: {
      port: 3000,
      proxy: {
        '/api': {
          target: process.env.SPROUT_DEV_BACKEND_URL || 'http://localhost:56000',
          changeOrigin: true,
          secure: false,
        },
        '/ws': {
          target: process.env.SPROUT_DEV_BACKEND_URL || 'http://localhost:56000',
          ws: true,
          changeOrigin: true,
        },
        '/terminal': {
          target: process.env.SPROUT_DEV_BACKEND_URL || 'http://localhost:56000',
          ws: true,
          changeOrigin: true,
        },
      },
    },

    // Test configuration (for vitest)
    test: {
      globals: true,
      environment: 'jsdom',
      setupFiles: ['./src/vitest.setup.ts'],
      include: [
        'src/**/*.{test,spec}.{js,mjs,cjs,ts,mts,cts,jsx,tsx}',
        // Only .test.* files under test/webui are vitest unit tests.
        // test/webui/*.spec.ts are Playwright E2E specs (run by the
        // webui-e2e workflow) — importing them into vitest OOMs the
        // worker because they pull in @playwright/test + chromium
        // fixtures while collecting zero vitest tests.
        '../test/webui/**/*.test.{js,mjs,cjs,ts,mts,cts,jsx,tsx}',
      ],
      // SP-104: Cap the worker pool. The default forks all CPU cores;
      // each jsdom worker is ~1–4 GB RSS. Vitest 4 uses top-level
      // maxWorkers / execArgv (poolOptions.forks was removed).
      pool: 'forks',
      maxWorkers: process.env.VITEST_MAX_FORKS ? parseInt(process.env.VITEST_MAX_FORKS, 10) : 4,
      // jsdom workers accumulate RSS across the ~50 files each fork
      // runs (CodeMirror/xterm DOM state is not fully released between
      // files). Node's default 4 GB heap cap OOMs a worker mid-suite;
      // raise it so the full suite completes. NODE_OPTIONS does not
      // propagate to fork workers — this execArgv does.
      execArgv: ['--max-old-space-size=8192'],
      coverage: {
        provider: 'v8',
        reporter: ['text', 'json', 'html'],
        exclude: ['node_modules/', 'src/vitest.setup.ts', '**/*.d.ts'],
      },
    },

    // Optimize dependencies
    optimizeDeps: {
      include: [
        'react',
        'react-dom',
        '@codemirror/language',
        // buffer is a direct dependency (added for isomorphic-git browser polyfill).
        // Include it here so Vite pre-bundles it even when node_modules/buffer is missing
        // (stale workspace install); otherwise Rollup externalizes it as
        // __vite-browser-external which has no Buffer export.
        'buffer',
      ],
      // Exclude React-consuming packages from esbuild pre-bundling.
      // esbuild's optimizer resolves their `import 'react'` from their
      // OWN node_modules location (the monorepo root / packages/ui,
      // which has React 19) and bakes it into the optimized bundle,
      // bypassing resolve.alias. Excluding them sends these packages
      // through vite's normal transform pipeline where the React-18
      // alias applies, so the whole tree shares one React.
      //
      // NOTE: react-markdown is intentionally NOT excluded. Its transitive
      // CJS deps (style-to-js, debug, extend) fail Vite's on-demand
      // optimizer with "does not provide an export named 'default'".
      // The dedupe config above ensures a single React version.
      exclude: ['@codemirror/legacy-modes', 'lucide-react', '@sprout/ui', 'react-virtuoso'],
    },
  };
});
