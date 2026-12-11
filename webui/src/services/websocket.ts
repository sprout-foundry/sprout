import type { WsEvent } from '@sprout/events';
import { capability } from '../config/mode';
import { getActiveHost } from '../host/accessor';
import { backendURLs } from '../host/agentBackend';
import { debugLog } from '../utils/log';
import { getAdapter } from './apiAdapter';
import { appendClientIdToUrl, getProxyBase } from './clientSession';
import { notificationBus } from './notificationBus';
import { TRANSPORT_WAKE_EVENT } from './transportWake';

export type { WsEvent };
export { TRANSPORT_WAKE_EVENT };

/**
 * Whether the events socket attaches to the chat on screen when it connects.
 * True when the agent runs on a daemon but the chat sessions live in the
 * host's store: the page's session switches never reach the daemon, so the
 * socket itself must tell it which chat to deliver. A daemon that owns its
 * sessions (the local app) learns the chat from the switch call and is left
 * as it was.
 */
export function attachesToChatOnScreen(): boolean {
  const host = getActiveHost();
  return Boolean(host?.capabilities.chatSessions) && host?.transport.agent?.kind === 'daemon';
}

type EventCallback = (event: WsEvent) => void;

/**
 * Whether the agent runs in the page, and how far it has started.
 *
 * - `none`: the agent is behind the socket (a daemon or the platform), so the
 *   socket's state is the connection state.
 * - `starting`: the in-browser agent is being wired (its adapter is not
 *   installed yet), so nothing is reachable: not connected, whatever the
 *   socket does.
 * - `ready`: the in-browser agent is wired. Its calls are answered by the
 *   installed adapter and its events are delivered in the page, so the
 *   project folder is connected whether or not an events socket is open.
 */
export type LocalAgentState = 'none' | 'starting' | 'ready';

/** How many recent seqs per chat are remembered for duplicate detection. */
const SEEN_SEQ_WINDOW = 4096;

/**
 * Event types excluded from the sprout:wsevent DOM bridge. These arrive at
 * token/byte-level frequency; every DOM-bridge consumer only cares about
 * lifecycle events, so dispatching them to `window` was pure overhead —
 * one CustomEvent allocation + dispatch per chunk on the main thread.
 * Add a type here only if a listener actually needs it (and check the
 * listener filters first).
 */
const DOM_BRIDGE_SUPPRESSED_TYPES: ReadonlySet<string> = new Set([
  'stream_chunk',
  'command_output',
  'query_progress',
  'subagent_activity',
  'connection_status',
]);

class WebSocketService {
  private static instance: WebSocketService;
  private ws: WebSocket | null = null;
  private callbacks: EventCallback[] = [];
  private reconnectAttempts = 0;
  private maxReconnectAttempts = 30;
  private reconnectDelay = 2000;
  private pingInterval: NodeJS.Timeout | null = null;
  private lastPongTime = Date.now();
  private pongWatchdogInterval: NodeJS.Timeout | null = null;
  private maxPongAge = 60000;
  private intentionalClose = false;
  private reconnectTimeout: NodeJS.Timeout | null = null;
  private wasConnectedBefore = false;
  private onReconnectCallback: (() => void) | null = null;
  private pendingQueue: WsEvent[] = [];
  private maxQueueSize = 100;
  private isReplayingQueue = false;
  private activeChatId: string | null = null;
  private chatSeq = new Map<string, number>();
  private seenSeqs = new Map<string, Set<number>>();
  private connecting = false;
  private localAgent: LocalAgentState = 'none';

  private constructor() {
    // A real tab close / navigation fires `pagehide` (a background does not).
    // Tell the server to cancel any in-flight query now rather than letting it
    // run out the heartbeat timeout. Best-effort: the send may not flush during
    // unload, in which case the server's heartbeat still cancels it (the client
    // isn't marked paused on a close).
    // Targets the LOCAL sprout server; in cloud mode the platform hub
    // tolerates the unknown frame (no error, no disconnect), so it is a no-op.
    if (typeof window !== 'undefined') {
      window.addEventListener('pagehide', () => {
        this.sendControl('session_close');
      });
      // A dropped socket waits out an exponential backoff (up to 30 s). When
      // the tab is shown again, the network returns or the host says the
      // machine is back, a reconnect can succeed now.
      const wake = () => this.reconnectNow();
      window.addEventListener('online', wake);
      window.addEventListener(TRANSPORT_WAKE_EVENT, wake);
      document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'visible') wake();
      });
    }
  }

  /** Reconnect a dropped socket now, skipping the rest of its backoff. Does
   *  nothing for a socket that is open, connecting, closed on purpose or
   *  never connected. */
  reconnectNow(): void {
    if (this.intentionalClose || !this.wasConnectedBefore || this.connecting) return;
    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) return;
    if (this.reconnectTimeout) {
      clearTimeout(this.reconnectTimeout);
      this.reconnectTimeout = null;
    }
    this.connect();
  }

  /** Send a small control frame if the socket is open. Used for lifecycle
   *  signals (pause / session_close) that the server acts on immediately.
   *  Frames are lifecycle signals for the local server; unknown types are
   *  safely ignored by the platform hub in cloud mode. */
  private sendControl(type: string): void {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      try {
        this.ws.send(JSON.stringify({ type }));
      } catch {
        // best-effort during teardown
      }
    }
  }

  /** Report this window's focus to the server. Several windows of one client
   *  share an event bus, and a question to the user (ask_user) is only shown
   *  on the window that is on screen — see the server's window_focus.go. A
   *  window that comes forward says so here and starts receiving questions. */
  reportFocus(): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return;
    try {
      this.ws.send(JSON.stringify({ type: 'heartbeat', data: { foreground: document.hasFocus() } }));
    } catch {
      // best-effort: the next focus change or reconnect reports again
    }
  }

  static getInstance(): WebSocketService {
    if (!WebSocketService.instance) {
      WebSocketService.instance = new WebSocketService();
    }
    return WebSocketService.instance;
  }

  private startPingInterval() {
    this.stopPingInterval();
    // Send ping every 30 seconds to keep connection alive
    this.pingInterval = setInterval(() => {
      if (this.ws && this.ws.readyState === WebSocket.OPEN) {
        this.ws.send(JSON.stringify({ type: 'ping' }));
      }
    }, 30000);
  }

  private stopPingInterval() {
    if (this.pingInterval) {
      clearInterval(this.pingInterval);
      this.pingInterval = null;
    }
  }

  private handlePong() {
    this.lastPongTime = Date.now();
    debugLog('Pong received');
  }

  private startPongWatchdog() {
    this.stopPongWatchdog();
    // Check every 30s whether we've received a pong within maxPongAge.
    // If the server stops responding to pings but the TCP connection stays
    // alive (half-open, common during Chrome tab pause), this detects the
    // dead connection and forces a reconnect.
    this.pongWatchdogInterval = setInterval(() => {
      if (Date.now() - this.lastPongTime > this.maxPongAge) {
        debugLog('Pong watchdog: no pong received in', this.maxPongAge, 'ms — connection appears dead, reconnecting');
        if (!this.intentionalClose) {
          this.resetAndReconnect();
        }
      }
    }, 30000);
  }

  private stopPongWatchdog() {
    if (this.pongWatchdogInterval) {
      clearInterval(this.pongWatchdogInterval);
      this.pongWatchdogInterval = null;
    }
  }

  async connect() {
    // Guard against concurrent connect() calls — if we're already in the
    // middle of connecting, skip to avoid creating a second WebSocket.
    if (this.connecting) {
      debugLog('[WebSocket] connect() already in progress, skipping');
      return;
    }
    this.connecting = true;

    // Reset reconnect attempts to allow fresh reconnection cycle.
    // This ensures that calling connect() after a prior disconnect()
    // (which sets reconnectAttempts to maxReconnectAttempts to prevent
    // auto-reconnect) will allow auto-reconnect to work again.
    this.reconnectAttempts = 0;
    // Explicitly reset intentional close flag when the application
    // requests a new connection, so auto-reconnect works after connect().
    this.intentionalClose = false;
    // Reset pong timestamp so the watchdog doesn't immediately trigger
    // during the brief window between connect() and onopen.
    this.lastPongTime = Date.now();

    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      this.connecting = false;
      return;
    }

    if (this.reconnectTimeout) {
      clearTimeout(this.reconnectTimeout);
      this.reconnectTimeout = null;
    }

    // ── Reattach on reconnect ────────────────────────────────────────────
    // A reconnect for a chat we have seen sequenced events for asks the
    // server to replay what was published after the last one. The server
    // keeps a chat's run buffer through the run and for a while after it
    // ends, so this also recovers the tail of a run that finished while the
    // socket was down; an empty buffer just yields the restored frame.
    let reattachChatId: string | null = null;
    let reattachAfterSeq: number | undefined = undefined;

    if (this.wasConnectedBefore && this.activeChatId) {
      const lastSeq = this.chatSeq.get(this.activeChatId);
      if (lastSeq !== undefined) {
        reattachChatId = this.activeChatId;
        reattachAfterSeq = lastSeq;
        debugLog('[WebSocket] Reattach reconnect for chat', reattachChatId, 'after_seq', reattachAfterSeq);
      }
    }
    // A daemon that does not own the chat store never hears which chat the
    // page has open (the session calls go to the host's store), so it routes
    // a run started elsewhere — by the host, or another tab — to nobody.
    // Attaching to the chat on screen scopes the socket to it: the daemon
    // replays the chat's retained run events, then streams its live ones.
    if (reattachChatId === null && this.activeChatId && attachesToChatOnScreen()) {
      reattachChatId = this.activeChatId;
      reattachAfterSeq = this.chatSeq.get(this.activeChatId) ?? 0;
      debugLog('[WebSocket] Attaching to chat on screen', reattachChatId, 'after_seq', reattachAfterSeq);
    }

    // Resolve the WebSocket URL, most specific first: an explicit build-time
    // VITE_WS_URL, then the active backend's socket (a daemon backend's own
    // `wsURL` when the host named one, else the host transport's), then the
    // installed adapter's URL, then the same-origin /ws path — through the SSH
    // proxy base when the page is served behind the local reverse proxy.
    const adapter = getAdapter();
    const adapterWsUrl = adapter?.getWebSocketURL();
    const hostWsUrl = backendURLs(getActiveHost()).wsURL || '';
    let wsUrl =
      import.meta.env.VITE_WS_URL ||
      hostWsUrl ||
      adapterWsUrl ||
      (() => {
        const proxyBase = getProxyBase();
        const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
        return `${protocol}//${window.location.host}${proxyBase}/ws`;
      })();

    // Append reattach query params if needed
    if (reattachChatId) {
      const url = new URL(wsUrl, window.location.origin);
      url.searchParams.set('reattach', reattachChatId);
      if (reattachAfterSeq !== undefined) {
        url.searchParams.set('after_seq', String(reattachAfterSeq));
      }
      if (url.origin === window.location.origin) {
        wsUrl = `${url.pathname}${url.search}${url.hash}`;
      } else {
        wsUrl = url.toString();
      }
    }

    debugLog('Connecting to WebSocket:', wsUrl);

    try {
      this.ws = new WebSocket(appendClientIdToUrl(wsUrl));
    } catch (err) {
      // new WebSocket() can throw synchronously (malformed URL, CSP
      // violation). Without this guard, `connecting` stays true forever,
      // blocking every subsequent connect() attempt at the top-of-method
      // early return — the client can never recover.
      this.connecting = false;
      debugLog('[WebSocket] Failed to construct WebSocket:', err);
      if (!this.intentionalClose && this.reconnectAttempts < this.maxReconnectAttempts) {
        this.reconnectAttempts++;
        const backoffDelay = Math.min(
          this.reconnectDelay * Math.pow(2, this.reconnectAttempts - 1) + Math.random() * 1000,
          30000,
        );
        this.reconnectTimeout = setTimeout(() => {
          this.reconnectTimeout = null;
          this.connect();
        }, backoffDelay);
      }
      return;
    }

    this.ws.onopen = () => {
      this.connecting = false;
      const isReconnect = this.wasConnectedBefore;
      this.wasConnectedBefore = true;
      debugLog('WebSocket connected', isReconnect ? '(reconnect)' : '(initial)');
      this.reconnectAttempts = 0;
      this.lastPongTime = Date.now();
      this.startPingInterval();
      this.startPongWatchdog();

      // Tell the server whether this window is the one on screen, so a
      // question meant for the user does not surface behind another window.
      this.reportFocus();

      // Replay queued messages on reconnect (but not on initial connection)
      if (isReconnect && this.pendingQueue.length > 0) {
        this.isReplayingQueue = true;
        try {
          const queuedCount = this.pendingQueue.length;
          debugLog(`Replaying ${queuedCount} queued message(s) after reconnect`);
          this.pendingQueue.forEach((event) => {
            try {
              this.ws?.send(JSON.stringify(event));
            } catch (err) {
              debugLog('[WebSocket] Failed to replay queued message:', err);
            }
          });
          // Clear the queue after replay attempt (best-effort)
          this.pendingQueue = [];
        } finally {
          this.isReplayingQueue = false;
        }
      }

      // Fire the reconnect callback so the application can sync state
      // (e.g., request fresh stats, check for stuck processing state).
      // This MUST fire before the connection_status notification so that
      // any state restoration (like isProcessing) happens before UI updates.
      if (isReconnect && this.onReconnectCallback) {
        this.onReconnectCallback();
      }

      this.notifySocketStatus({
        type: 'connection_status',
        data: { connected: true, reconnected: isReconnect, queuedMessageCount: this.pendingQueue.length },
      });
    };

    this.ws.onclose = (event) => {
      this.connecting = false;
      debugLog('WebSocket disconnected:', event);
      this.stopPingInterval();
      this.stopPongWatchdog();
      const willReconnect = !this.intentionalClose && this.reconnectAttempts < this.maxReconnectAttempts;
      this.notifySocketStatus({
        type: 'connection_status',
        data: { connected: false, reconnecting: willReconnect, queuedMessageCount: this.pendingQueue.length },
      });

      // Only reconnect if not intentionally closed and not already reconnecting
      if (!this.intentionalClose && this.reconnectAttempts < this.maxReconnectAttempts) {
        this.reconnectAttempts++;
        // Use exponential backoff with jitter: base * (2 ^ (attempt - 1)) + random(0-1000ms), capped at 30s
        const backoffDelay = Math.min(
          this.reconnectDelay * Math.pow(2, this.reconnectAttempts - 1) + Math.random() * 1000,
          30000,
        );
        this.reconnectTimeout = setTimeout(() => {
          debugLog(`Attempting to reconnect (${this.reconnectAttempts}/${this.maxReconnectAttempts})`);
          this.reconnectTimeout = null;
          this.connect();
        }, backoffDelay);
      }
    };

    this.ws.onerror = (error) => {
      this.connecting = false;
      // Only notify on the very first connection error. Don't spam toasts during
      // reconnect cycles — onerror can fire transiently and up to 30 times.
      // When the agent runs in the page, the socket is optional (the host may
      // serve none), so its failure is not a connection error worth a toast.
      if (!this.wasConnectedBefore && this.localAgent === 'none') {
        notificationBus.notify('error', 'Connection Error', 'WebSocket error: ' + String(error));
      }
      // Note: onerror does not necessarily mean the connection is dead.
      // It can fire for transient errors. The onclose handler is the proper
      // place to handle reconnection logic.
    };

    this.ws.onmessage = (event) => {
      try {
        const data = JSON.parse(event.data);

        // Handle session_conflict: the backend detected another active WebSocket
        // for this user/client and is waiting for a session_takeover confirmation.
        // Auto-respond so the connection proceeds without a 60s hang.
        // Only the LOCAL sprout server ever emits session_conflict (the platform
        // hub never does), so this branch is local-only in practice.
        if (data.type === 'session_conflict') {
          debugLog('[WebSocket] Session conflict detected, sending takeover confirmation');
          if (this.ws && this.ws.readyState === WebSocket.OPEN) {
            try {
              this.ws.send(JSON.stringify({ type: 'session_takeover' }));
            } catch (err) {
              debugLog('[WebSocket] Failed to send session_takeover:', err);
            }
          }
          // Do NOT notifyCallbacks — this is a transport-level handshake, not an app event.
          return;
        }

        // Handle session_displaced: another session has taken over this connection.
        // Stop reconnecting — the new connection is authoritative.
        if (data.type === 'session_displaced') {
          debugLog('[WebSocket] Session displaced by another connection:', data.data?.message);
          this.intentionalClose = true;
          this.stopPingInterval();
          this.stopPongWatchdog();
          // Neutralize handlers so the server's subsequent close of this
          // connection doesn't fire onclose and race with a future connect().
          if (this.ws) {
            this.ws.onclose = null;
            this.ws.onerror = null;
          }
          this.notifyCallbacks({
            type: 'session_displaced',
            data: data.data || {},
          });
          return;
        }

        // Handle pong responses from server
        if (data.type === 'pong') {
          this.handlePong();
          return;
        }

        // Handle server ping requests
        if (data.type === 'ping') {
          // Respond to server ping with pong
          if (this.ws && this.ws.readyState === WebSocket.OPEN) {
            this.ws.send(JSON.stringify({ type: 'pong' }));
          }
          return;
        }

        if (data.type === 'chat_run_restored') this.handleRunRestored(data);

        // Track __seq per chat for reattach support; drop frames already
        // applied (a reattach replay overlapping the live stream).
        if (!this.trackSeq(data)) {
          debugLog('[WebSocket] Dropping duplicate event', data.type);
          return;
        }

        this.notifyCallbacks(data);
      } catch (error) {
        debugLog('[WebSocket] Failed to parse message:', error);
        notificationBus.notify('error', 'WebSocket Error', 'Failed to parse message: ' + String(error));
      }
    };
  }

  /** Disconnect the WebSocket and clear the outbound message queue.
   *  Use this when the user explicitly disconnects or the application is
   *  shutting down. Clears the message queue since there's no expectation
   *  of reconnecting. */
  disconnect() {
    this.intentionalClose = true;
    this.connecting = false;
    this.wasConnectedBefore = false;
    this.pendingQueue = []; // Clear queue on explicit disconnect
    if (this.reconnectTimeout) {
      clearTimeout(this.reconnectTimeout);
      this.reconnectTimeout = null;
    }
    this.stopPingInterval();
    this.stopPongWatchdog();
    if (this.ws) {
      this.ws.onclose = null;
      this.ws.onerror = null;
      this.reconnectAttempts = this.maxReconnectAttempts; // Prevent auto-reconnect
      this.ws.close();
      this.ws = null;
    }
  }

  /** Proactively disconnect before tab freeze. Sends a clean close frame so the
   *  server can properly detach from backend sessions. Unlike disconnect(), this
   *  does NOT reset wasConnectedBefore so that resume() → resetAndReconnect()
   *  → connect() will still recognise the next open as a reconnection and fire
   *  the onReconnect callback (for state sync, stuck-processing guard, etc.).
   *  The outbound message queue is intentionally preserved so queued messages
   *  can be replayed after resume(). */
  freeze() {
    // Tell the server we're backgrounding (not closing) so it keeps any
    // in-flight query running and reattaches when we return, rather than
    // cancelling it on heartbeat staleness. Sent before the close below.
    // Only a shell with a local terminal dead-letters this frame: in a hosted
    // shell the platform hub ignores it (lifecycle-only WS) and the in-browser
    // WASM agent keeps running by construction — skip the dead-letter.
    const localTerminal =
      getActiveHost()?.capabilities.localTerminal ?? capability('supportsLocalTerminal', true, false);
    if (localTerminal) {
      this.sendControl('pause');
    }
    this.intentionalClose = true;
    this.connecting = false;
    // Intentionally do NOT reset wasConnectedBefore — see comment above.
    if (this.reconnectTimeout) {
      clearTimeout(this.reconnectTimeout);
      this.reconnectTimeout = null;
    }
    this.stopPingInterval();
    this.stopPongWatchdog();
    if (this.ws) {
      this.ws.onclose = null;
      this.ws.onerror = null;
      this.reconnectAttempts = this.maxReconnectAttempts; // Prevent auto-reconnect
      this.ws.close();
      this.ws = null;
    }
  }

  /** Resume after tab unfreeze. Triggers immediate reconnection. */
  resume() {
    this.resetAndReconnect();
  }

  /** Reset all reconnection state and trigger an immediate reconnect attempt.
   *  Used by visibility change and page freeze handlers to cleanly reconnect
   *  after the browser has throttled/killed WebSocket connections.
   *  Unlike disconnect() + connect(), this does NOT mark the close as
   *  intentional, so auto-reconnect continues to work if the first attempt fails. */
  resetAndReconnect() {
    if (this.reconnectTimeout) {
      clearTimeout(this.reconnectTimeout);
      this.reconnectTimeout = null;
    }
    this.stopPingInterval();
    this.stopPongWatchdog();
    if (this.ws) {
      this.ws.onclose = null; // Neutralize old handler to prevent double-connect
      this.ws.onerror = null;
      this.ws.close();
      this.ws = null;
    }
    // Reset state for fresh reconnection
    this.connecting = false;
    this.reconnectAttempts = 0;
    this.intentionalClose = false;
    // Connect immediately (fire-and-forget — errors are handled by connect()
    // itself and by the reconnect loop)
    this.connect().catch(() => undefined);
  }

  onEvent(callback: EventCallback) {
    if (!this.callbacks.includes(callback)) {
      this.callbacks.push(callback);
    }
  }

  removeEvent(callback: EventCallback) {
    this.callbacks = this.callbacks.filter((cb) => cb !== callback);
  }

  /** Register a callback that fires when the connection is successfully
   *  restored after a prior disconnect/reconnect cycle (i.e. not the very
   *  first connection). Pass null to unregister. */
  onReconnect(callback: (() => void) | null) {
    this.onReconnectCallback = callback;
  }

  /**
   * Delivers an event produced in the page to every listener, as if it had
   * arrived from the server. The hosted editor's agent runs in the browser,
   * so its events never cross the socket.
   */
  deliverLocal(event: WsEvent): void {
    this.notifyCallbacks(event);
  }

  /**
   * Record how far the in-browser agent has started (see
   * {@link LocalAgentState}) and tell listeners when that changes whether the
   * project folder is connected. A daemon-backed project folder never calls this, so its
   * connection state stays the socket's.
   */
  setLocalAgentState(state: LocalAgentState): void {
    if (state === this.localAgent) return;
    const wasConnected = this.isConnected();
    this.localAgent = state;
    const connected = this.isConnected();
    if (connected !== wasConnected) {
      this.notifyCallbacks({ type: 'connection_status', data: { connected } });
    }
  }

  /**
   * Report a socket open/close, unless the agent runs in the page: then the
   * connection state follows the agent (setLocalAgentState), and an events
   * socket coming or going does not change whether the agent is reachable.
   */
  private notifySocketStatus(event: WsEvent): void {
    if (this.localAgent !== 'none') return;
    this.notifyCallbacks(event);
  }

  private notifyCallbacks(event: WsEvent) {
    this.callbacks.forEach((callback) => callback(event));
    // Bridge server events onto the DOM so decoupled components
    // (BackgroundTasks badge, attachable-session lists) can react without
    // registering a direct callback with this service. Detail shape:
    // { type: string, data: ... } — same envelope as the WS frame.
    //
    // High-frequency event types are excluded: their only DOM-bridge
    // consumers filter down to lifecycle events anyway, and dispatching a
    // CustomEvent per token/terminal byte flooded the main thread during
    // streaming (allocation + dispatch per chunk on top of the per-chunk
    // callback fan-out).
    if (!DOM_BRIDGE_SUPPRESSED_TYPES.has(event.type)) {
      try {
        window.dispatchEvent(new CustomEvent('sprout:wsevent', { detail: event }));
      } catch {
        // Non-browser (tests, SSR) — ignore.
      }
    }
  }

  /** Add a message to the pending queue, dropping the oldest if at capacity. */
  private enqueueMessage(event: WsEvent) {
    if (this.pendingQueue.length >= this.maxQueueSize) {
      this.pendingQueue.shift();
      debugLog(`[WebSocket] Queue full (${this.maxQueueSize} messages). Dropped oldest message.`);
    }
    this.pendingQueue.push(event);
    debugLog(`[WebSocket] Queued message (type: ${event.type}). Queue size: ${this.pendingQueue.length}`);
  }

  sendEvent(event: WsEvent) {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      try {
        this.ws.send(JSON.stringify(event));
      } catch (err) {
        debugLog('[WebSocket] Send failed, queuing message:', err);
        this.enqueueMessage(event);
      }
    } else {
      this.enqueueMessage(event);
    }
  }

  isConnected(): boolean {
    if (this.localAgent !== 'none') return this.localAgent === 'ready';
    return this.ws !== null && this.ws.readyState === WebSocket.OPEN;
  }

  /** Returns the current number of messages in the outbound queue. */
  getQueuedMessageCount(): number {
    return this.pendingQueue.length;
  }

  /** Force-sends all queued messages if the WebSocket is connected.
   *  Returns the number of messages that were sent. Returns 0 if not connected. */
  flushQueuedMessages(): number {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return 0;
    }
    if (this.isReplayingQueue) {
      return 0;
    }
    const count = this.pendingQueue.length;
    if (count > 0) {
      debugLog(`Flushing ${count} queued message(s)`);
      this.pendingQueue.forEach((event) => {
        try {
          this.ws?.send(JSON.stringify(event));
        } catch (err) {
          debugLog('[WebSocket] Failed to flush queued message:', err);
        }
      });
      this.pendingQueue = [];
    }
    return count;
  }

  /** Set the current active chat ID. Used for reattach tracking on reconnect. */
  setActiveChatId(chatId: string | null): void {
    const changed = chatId !== this.activeChatId;
    this.activeChatId = chatId;
    // Re-attach to the newly shown chat (see connect()): only where the
    // daemon cannot learn it from a session switch, and only once a socket
    // exists to move.
    if (changed && chatId && this.ws && attachesToChatOnScreen()) {
      this.resetAndReconnect();
    }
  }

  /** The chat the UI is showing, as last set by {@link setActiveChatId}. */
  getActiveChatId(): string | null {
    return this.activeChatId;
  }

  /** How far the in-page agent has started ('none' when it runs behind the socket). */
  getLocalAgentState(): LocalAgentState {
    return this.localAgent;
  }

  /**
   * Record an event's seq as applied and report whether it is new. Events
   * without a seq are always new. Replays of server snapshots use this to
   * skip events the live stream already delivered.
   */
  markApplied(event: WsEvent, fallbackChatId?: string | null): boolean {
    return this.trackSeq(event, fallbackChatId);
  }

  /** Get the last seen __seq for a specific chat. */
  getLastSeq(chatId: string): number | undefined {
    return this.chatSeq.get(chatId);
  }

  /** Get the last seen __seq for the currently active chat (if any). */
  getActiveChatSeq(): number | undefined {
    return this.activeChatId ? this.chatSeq.get(this.activeChatId) : undefined;
  }

  /**
   * Track the server's per-chat `__seq` (stamped into the event data) for
   * reattach, and report whether the event is new: false when this seq was
   * already seen for the chat. Seqs are recorded per chat in a bounded
   * window; events without a seq are always new.
   */
  private trackSeq(event: WsEvent, fallbackChatId: string | null = this.activeChatId): boolean {
    const data = (event.data ?? null) as Record<string, unknown> | null;
    const raw = data?.__seq ?? (event as WsEvent & { __seq?: unknown }).__seq;
    const seq = typeof raw === 'number' ? raw : Number.NaN;
    if (!Number.isFinite(seq)) return true;
    const chatId = typeof data?.chat_id === 'string' ? data.chat_id : fallbackChatId;
    if (!chatId) return true;
    let seen = this.seenSeqs.get(chatId);
    if (!seen) {
      seen = new Set();
      this.seenSeqs.set(chatId, seen);
    }
    if (seen.has(seq)) return false;
    seen.add(seq);
    if (seen.size > SEEN_SEQ_WINDOW) {
      const oldest = seen.values().next().value;
      if (oldest !== undefined) seen.delete(oldest);
    }
    const current = this.chatSeq.get(chatId);
    if (current === undefined || seq > current) {
      this.chatSeq.set(chatId, seq);
    }
    return true;
  }

  /**
   * A reattach replay is starting. When the server's newest seq for the
   * chat is below what we hold, its buffer was recreated (daemon restart):
   * forget the old seqs so the new run's events are not taken for
   * duplicates.
   */
  private handleRunRestored(event: WsEvent): void {
    const data = (event.data ?? {}) as { chat_id?: unknown; last_seq?: unknown };
    if (typeof data.chat_id !== 'string' || typeof data.last_seq !== 'number') return;
    const held = this.chatSeq.get(data.chat_id);
    if (held !== undefined && data.last_seq < held) {
      this.chatSeq.delete(data.chat_id);
      this.seenSeqs.delete(data.chat_id);
    }
  }
}

export { WebSocketService };
