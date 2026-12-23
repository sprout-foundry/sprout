/**
 * Cleanup registry for the LSP client service.
 *
 * The chat graph reaches the websocket event reducer, which tears down
 * cached LSP clients when the project folder changes — but statically
 * importing the service would drag the whole CodeMirror graph (and the
 * heavy LSP machinery) in behind it. The service registers its cleanup
 * here — it is only ever loaded when the editor exists — and the event
 * handler calls it through this module. An unregistered cleanup is a
 * no-op, which is correct when no LSP clients could exist.
 */
let cleanupFn: (() => void) | null = null;

export function registerLspCleanup(fn: () => void): void {
  cleanupFn = fn;
}

export function runLspCleanup(): void {
  cleanupFn?.();
}
