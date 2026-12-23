import { TRANSPORT_WAKE_EVENT, WebSocketService } from './websocket';
import { makeTestHost } from '../host/testHost';
import type { SproutHost } from '../host/types';

// ---------------------------------------------------------------------------
// Mock config/mode so the capability fallback reads a per-test mode-aware
// default (no adapter here). host.8 removed `isCloud`/`mode` from the module;
// the capability fallback no longer reads the build mode either, so this mock
// only supplies `capability`.
// ---------------------------------------------------------------------------
const { cloudModeRef } = vi.hoisted(() => ({ cloudModeRef: { value: false } }));
vi.mock('../config/mode', () => ({
  capability: (_key, localDefault, cloudDefault) => (cloudModeRef.value ? cloudDefault : localDefault),
}));

// ---------------------------------------------------------------------------
// Mock the non-React host accessor so a test can drive the capability through
// an active host (the host-or-fallback read the service performs at freeze()).
// ---------------------------------------------------------------------------
const activeHostRef = vi.hoisted(() => ({ value: null }));
vi.mock('../host/accessor', () => ({
  getActiveHost: () => activeHostRef.value,
  setActiveHost: (host: SproutHost) => {
    activeHostRef.value = host;
  },
  HOST_UPDATED_EVENT: 'sprout:host-updated',
}));

// Mock the modules that websocket.ts depends on
vi.mock('../utils/log', () => ({
  debugLog: vi.fn(),
}));

vi.mock('./clientSession', () => ({
  appendClientIdToUrl: vi.fn((url) => url + '?client=test'),
  clientFetch: vi.fn(),
  getProxyBase: vi.fn(() => ''),
}));

vi.mock('./notificationBus', () => ({
  notificationBus: { notify: vi.fn() },
}));

vi.mock('./apiAdapter', () => ({
  getAdapter: vi.fn(() => null),
}));

// ESM imports — vitest resolves these from the mocked modules
import { debugLog } from '../utils/log';
import { appendClientIdToUrl, clientFetch, getProxyBase } from './clientSession';
import { notificationBus } from './notificationBus';

// Mock WebSocket
const mockSend = vi.fn();
// The open handler reports this window's focus before anything else, so tests
// that count sends account for this frame.
const FOCUS_REPORT = JSON.stringify({ type: 'heartbeat', data: { foreground: false } });
const mockClose = vi.fn();
let mockOnOpen = null;
let mockOnClose = null;
let mockOnError = null;
let mockOnMessage = null;
let mockReadyState = 3; // Start as CLOSED
let webSocketConstructorCallCount = 0;

class MockWebSocket {
  static OPEN = 1;
  static CONNECTING = 0;
  static CLOSING = 2;
  static CLOSED = 3;

  get readyState() {
    return mockReadyState;
  }

  send = mockSend;
  close = mockClose;

  set onopen(cb) {
    mockOnOpen = cb;
  }
  get onopen() {
    return mockOnOpen;
  }

  set onclose(cb) {
    mockOnClose = cb;
  }
  get onclose() {
    return mockOnClose;
  }

  set onerror(cb) {
    mockOnError = cb;
  }
  get onerror() {
    return mockOnError;
  }

  set onmessage(cb) {
    mockOnMessage = cb;
  }
  get onmessage() {
    return mockOnMessage;
  }

  constructor(url) {
    this.url = url;
    webSocketConstructorCallCount++;
  }
}

// @ts-ignore - Mock global WebSocket
global.WebSocket = MockWebSocket;

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  vi.spyOn(Math, 'random').mockReturnValue(0.5);

  // No active host by default — the host-or-fallback reads fall back to the
  // mode-aware capability default (overridable per test below).
  activeHostRef.value = null;
  cloudModeRef.value = false;

  // Reset WebSocket mock state
  mockReadyState = MockWebSocket.CLOSED;
  mockOnOpen = null;
  mockOnClose = null;
  mockOnError = null;
  mockOnMessage = null;
  webSocketConstructorCallCount = 0;

  // Reset singleton instance between tests
  // @ts-ignore
  WebSocketService.instance = null;

  // Default mock for appendClientId
  appendClientIdToUrl.mockImplementation((url) => url + '?client=test');

  // Default mock for getProxyBase (empty = no proxy)
  getProxyBase.mockReturnValue('');

  // Default mock for clientFetch: backend is NOT processing (no reattach needed)
  clientFetch.mockImplementation(() =>
    Promise.resolve({
      ok: true,
      status: 200,
      json: () => Promise.resolve({ active: false }),
      headers: new Headers(),
    } as Response),
  );
});

afterEach(() => {
  vi.useRealTimers();
  vi.spyOn(Math, 'random').mockRestore();
});

function triggerWebSocketOpen(): Promise<void> {
  // connect() is now async (reattach fetch). Await the onopen handler
  // to ensure the WebSocket constructor has been called.
  return new Promise((resolve) => {
    if (mockOnOpen) {
      const result = mockOnOpen();
      // If onopen returns a Promise (due to async connect), wait for it
      if (result instanceof Promise) {
        result.then(() => resolve()).catch(() => resolve());
      } else {
        resolve();
      }
    } else {
      resolve();
    }
  });
}

function triggerWebSocketClose(event = { code: 1000, reason: 'Normal closure' }) {
  if (mockOnClose) {
    mockOnClose(event);
  }
}

function triggerWebSocketError(event) {
  if (mockOnError) {
    mockOnError(event);
  }
}

function triggerWebSocketMessage(data) {
  if (mockOnMessage) {
    mockOnMessage({ data: JSON.stringify(data) });
  }
}

// ---------------------------------------------------------------------------
// Test Groups
// ---------------------------------------------------------------------------

describe('WebSocketService - Queue Behavior', () => {
  it('queues messages when WebSocket is not OPEN', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    // WebSocket is CONNECTING, not OPEN yet
    mockReadyState = MockWebSocket.CONNECTING;

    const event = { type: 'test', data: 'hello' };
    ws.sendEvent(event);

    // Message should be queued, not sent
    expect(mockSend).not.toHaveBeenCalled();
    expect(ws.getQueuedMessageCount()).toBe(1);
  });

  it('sends messages immediately when WebSocket is OPEN', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    // Set WebSocket to OPEN
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    const event = { type: 'test', data: 'hello' };
    ws.sendEvent(event);

    // Message should be sent immediately
    expect(mockSend).toHaveBeenCalledWith(JSON.stringify(event));
    expect(ws.getQueuedMessageCount()).toBe(0);
  });

  it('getQueuedMessageCount returns correct count', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.CONNECTING;

    // Queue 3 messages
    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });
    ws.sendEvent({ type: 'msg3' });

    expect(ws.getQueuedMessageCount()).toBe(3);

    // Queue 2 more
    ws.sendEvent({ type: 'msg4' });
    ws.sendEvent({ type: 'msg5' });

    expect(ws.getQueuedMessageCount()).toBe(5);
  });

  it('drops oldest message when queue exceeds maxQueueSize (100)', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.CLOSED;

    // Queue 101 messages (max is 100)
    for (let i = 0; i < 101; i++) {
      ws.sendEvent({ type: `msg${i}`, data: i });
    }

    // Should have max 100 messages
    expect(ws.getQueuedMessageCount()).toBe(100);

    // The first message (msg0) should have been dropped
    expect(debugLog).toHaveBeenCalledWith(
      expect.stringContaining('Queue full (100 messages). Dropped oldest message.'),
    );
  });

  it('clears queue on disconnect()', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.CLOSED;

    // Queue some messages
    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });
    ws.sendEvent({ type: 'msg3' });

    expect(ws.getQueuedMessageCount()).toBe(3);

    ws.disconnect();

    // Queue should be cleared
    expect(ws.getQueuedMessageCount()).toBe(0);
  });

  it('preserves queue when connection drops unexpectedly (onclose without intentionalClose)', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // Now disconnect from server side (not intentional)
    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });

    expect(ws.getQueuedMessageCount()).toBe(0); // Messages sent since OPEN

    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose({ code: 1006, reason: 'Abnormal closure' });

    // Queue some messages while disconnected
    ws.sendEvent({ type: 'msg3' });
    ws.sendEvent({ type: 'msg4' });

    expect(ws.getQueuedMessageCount()).toBe(2);

    // Advance timers to trigger reconnect
    vi.advanceTimersByTime(2100);

    // Queue should still have messages (preserved)
    expect(ws.getQueuedMessageCount()).toBe(2);
  });
});

describe('WebSocketService - Replay on Reconnect', () => {
  it('replays queued messages in order on reconnect (wasConnectedBefore=true)', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // Disconnect and queue messages
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    const events = [
      { type: 'first', data: 1 },
      { type: 'second', data: 2 },
      { type: 'third', data: 3 },
    ];

    events.forEach((e) => ws.sendEvent(e));
    expect(ws.getQueuedMessageCount()).toBe(3);

    // Trigger reconnect
    mockReadyState = MockWebSocket.OPEN;
    mockSend.mockClear();
    triggerWebSocketOpen();

    // The open handler reports this window's focus first, then replays the
    // queued messages in order.
    expect(mockSend).toHaveBeenCalledTimes(4);
    expect(mockSend).toHaveBeenNthCalledWith(1, FOCUS_REPORT);
    expect(mockSend).toHaveBeenNthCalledWith(2, JSON.stringify(events[0]));
    expect(mockSend).toHaveBeenNthCalledWith(3, JSON.stringify(events[1]));
    expect(mockSend).toHaveBeenNthCalledWith(4, JSON.stringify(events[2]));

    // Queue should be cleared after replay
    expect(ws.getQueuedMessageCount()).toBe(0);
  });

  it('does NOT replay messages on initial connection (wasConnectedBefore=false)', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    // Queue messages before initial open
    mockReadyState = MockWebSocket.CONNECTING;
    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });

    mockSend.mockClear();

    // Initial open
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    // Messages should NOT be sent on initial connection; only the focus report
    // goes out.
    expect(mockSend).toHaveBeenCalledTimes(1);
    expect(mockSend).toHaveBeenCalledWith(FOCUS_REPORT);
    expect(ws.getQueuedMessageCount()).toBe(2);
  });

  it('reports queuedMessageCount as 0 in connection_status after successful replay', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // Disconnect and queue messages
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });

    let connectionStatus = null;
    ws.onEvent((event) => {
      if (event.type === 'connection_status') {
        connectionStatus = event;
      }
    });

    // Reconnect
    mockReadyState = MockWebSocket.OPEN;
    mockSend.mockClear();
    triggerWebSocketOpen();

    expect(connectionStatus).toBeTruthy();
    expect(connectionStatus.data).toMatchObject({
      connected: true,
      reconnected: true,
      queuedMessageCount: 0, // Queue cleared after replay
    });
  });

  it('reports queuedMessageCount correctly in disconnect connection_status', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // Queue messages before disconnect
    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });

    let connectionStatus = null;
    ws.onEvent((event) => {
      if (event.type === 'connection_status') {
        connectionStatus = event;
      }
    });

    // Disconnect
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    expect(connectionStatus).toBeTruthy();
    expect(connectionStatus.data).toMatchObject({
      connected: false,
      reconnecting: true,
      queuedMessageCount: 0, // All messages sent before disconnect
    });

    // Now test with queued messages
    ws.sendEvent({ type: 'msg3' });
    ws.sendEvent({ type: 'msg4' });

    connectionStatus = null;
    triggerWebSocketClose();

    expect(connectionStatus).toBeTruthy();
    expect(connectionStatus.data).toMatchObject({
      connected: false,
      queuedMessageCount: 2, // Messages queued while disconnected
    });
  });
});

describe('WebSocketService - Exponential Backoff', () => {
  it('first retry delay is approximately base delay (2000ms + jitter)', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    const initialConstructorCount = webSocketConstructorCallCount;
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // Force disconnect
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    // First reconnect attempt scheduled
    vi.advanceTimersByTime(2500); // 2000 + 500 (jitter with random=0.5)

    // New WebSocket should have been created
    expect(webSocketConstructorCallCount).toBeGreaterThan(initialConstructorCount);
  });

  it('second retry delay is approximately 2x base (4000ms + jitter)', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // First disconnect
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    // First reconnect attempt
    vi.advanceTimersByTime(2500);
    const countAfterFirstReconnect = webSocketConstructorCallCount;
    triggerWebSocketOpen();
    mockReadyState = MockWebSocket.OPEN;

    // Second disconnect
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    // Second reconnect attempt - should be longer
    vi.advanceTimersByTime(4500); // 4000 + 500 (jitter)

    // New WebSocket should have been created
    expect(webSocketConstructorCallCount).toBeGreaterThan(countAfterFirstReconnect);
  });

  it('fifth retry delay is approximately 2^4 * base = 32000ms capped at 30000', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    const initialConstructorCount = webSocketConstructorCallCount;
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // Trigger 5 reconnect attempts
    for (let i = 0; i < 5; i++) {
      mockReadyState = MockWebSocket.CLOSED;
      triggerWebSocketClose();

      // Advance past the reconnect delay
      vi.advanceTimersByTime(31000); // Cap is 30000 + 500 jitter
      triggerWebSocketOpen();
      mockReadyState = MockWebSocket.OPEN;
    }

    // Should have attempted to reconnect 5 times
    expect(webSocketConstructorCallCount).toBeGreaterThanOrEqual(initialConstructorCount + 5);
  });

  it('keeps growing the delay while reconnects keep failing', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();
    vi.advanceTimersByTime(2500); // first retry: 2000 + jitter
    const afterFirst = webSocketConstructorCallCount;

    // The retry is refused (closes without opening): the next waits twice as long.
    triggerWebSocketClose();
    vi.advanceTimersByTime(2500);
    expect(webSocketConstructorCallCount).toBe(afterFirst);
    vi.advanceTimersByTime(2000); // 4000 + jitter
    expect(webSocketConstructorCallCount).toBe(afterFirst + 1);

    // And again: 8000 + jitter.
    triggerWebSocketClose();
    vi.advanceTimersByTime(4500);
    expect(webSocketConstructorCallCount).toBe(afterFirst + 1);
    vi.advanceTimersByTime(4000);
    expect(webSocketConstructorCallCount).toBe(afterFirst + 2);
  });

  it('verifies reconnect timer fires and calls connect()', () => {
    const ws = WebSocketService.getInstance();

    const connectSpy = vi.spyOn(ws, 'connect');

    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // Disconnect
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    connectSpy.mockClear();

    // Advance to trigger reconnect
    vi.advanceTimersByTime(2500);

    expect(connectSpy).toHaveBeenCalled();
  });
});

describe('WebSocketService - reconnect on wake', () => {
  function dropped() {
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();
    const connectSpy = vi.spyOn(ws, 'connect');
    return { ws, connectSpy };
  }

  it('reconnects at once when the host says the machine is back', () => {
    const { connectSpy } = dropped();
    window.dispatchEvent(new Event(TRANSPORT_WAKE_EVENT));
    expect(connectSpy).toHaveBeenCalledTimes(1);
  });

  it('reconnects at once when the tab is shown again or the network returns', () => {
    const { connectSpy } = dropped();
    document.dispatchEvent(new Event('visibilitychange'));
    window.dispatchEvent(new Event('online'));
    expect(connectSpy).toHaveBeenCalled();
  });

  it('leaves an open socket and a socket closed on purpose alone', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    const connectSpy = vi.spyOn(ws, 'connect');
    ws.reconnectNow();
    expect(connectSpy).not.toHaveBeenCalled();

    ws.disconnect();
    mockReadyState = MockWebSocket.CLOSED;
    ws.reconnectNow();
    expect(connectSpy).not.toHaveBeenCalled();
  });
});

describe('WebSocketService - flushQueuedMessages', () => {
  it('flushQueuedMessages sends all queued messages when connected', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection
    mockSend.mockClear();

    // Queue messages (simulate reconnect scenario)
    mockReadyState = MockWebSocket.CLOSED;
    ws.sendEvent({ type: 'msg1', data: 1 });
    ws.sendEvent({ type: 'msg2', data: 2 });
    ws.sendEvent({ type: 'msg3', data: 3 });

    expect(ws.getQueuedMessageCount()).toBe(3);

    // Now connect (but don't trigger onopen to avoid auto-replay)
    mockReadyState = MockWebSocket.OPEN;

    // Manually flush
    const sentCount = ws.flushQueuedMessages();

    expect(sentCount).toBe(3);
    expect(mockSend).toHaveBeenCalledTimes(3);
    expect(mockSend).toHaveBeenCalledWith(JSON.stringify({ type: 'msg1', data: 1 }));
    expect(mockSend).toHaveBeenCalledWith(JSON.stringify({ type: 'msg2', data: 2 }));
    expect(mockSend).toHaveBeenCalledWith(JSON.stringify({ type: 'msg3', data: 3 }));

    // Queue should be empty
    expect(ws.getQueuedMessageCount()).toBe(0);
  });

  it('flushQueuedMessages returns 0 when not connected', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.CLOSED;

    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });

    expect(ws.getQueuedMessageCount()).toBe(2);

    // Not connected - flush should do nothing
    const sentCount = ws.flushQueuedMessages();

    expect(sentCount).toBe(0);
    expect(mockSend).not.toHaveBeenCalled();
    expect(ws.getQueuedMessageCount()).toBe(2); // Queue unchanged
  });

  it('flushQueuedMessages clears the queue after sending', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    // Queue messages
    mockReadyState = MockWebSocket.CLOSED;
    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });

    expect(ws.getQueuedMessageCount()).toBe(2);

    // Connect and flush
    mockReadyState = MockWebSocket.OPEN;
    ws.flushQueuedMessages();

    expect(ws.getQueuedMessageCount()).toBe(0);
  });
});

describe('WebSocketService - host transport URL', () => {
  it('connects to the active host transport.wsURL when set', () => {
    activeHostRef.value = { transport: { apiBaseURL: '', wsURL: 'wss://host.test/ws', authMode: 'bearer' } };
    const ws = WebSocketService.getInstance();
    ws.connect();
    // appendClientIdToUrl is mocked to append '?client=test'.
    expect(WebSocketService.instance.ws.url).toBe('wss://host.test/ws?client=test');
  });

  it('falls back to the same-origin /ws path when the host wsURL is the same-origin sentinel', () => {
    activeHostRef.value = { transport: { apiBaseURL: '', wsURL: '', authMode: 'none' } };
    const ws = WebSocketService.getInstance();
    ws.connect();
    expect(WebSocketService.instance.ws.url).toBe('ws://localhost:3000/ws?client=test');
  });

  it('the local build (no host) is unchanged: same-origin /ws through the proxy base', () => {
    activeHostRef.value = null;
    getProxyBase.mockReturnValue('/ssh/mac-mini%3A%3A%24HOME');
    const ws = WebSocketService.getInstance();
    ws.connect();
    expect(WebSocketService.instance.ws.url).toBe('ws://localhost:3000/ssh/mac-mini%3A%3A%24HOME/ws?client=test');
  });
});

describe('WebSocketService - Connection Status Events', () => {
  it('connection_status on close includes queuedMessageCount', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // Queue messages while connected
    ws.sendEvent({ type: 'msg1' });

    // Disconnect and queue more
    mockReadyState = MockWebSocket.CLOSED;
    ws.sendEvent({ type: 'msg2' });
    ws.sendEvent({ type: 'msg3' });

    let connectionStatus = null;
    ws.onEvent((event) => {
      if (event.type === 'connection_status') {
        connectionStatus = event;
      }
    });

    triggerWebSocketClose();

    expect(connectionStatus).toBeTruthy();
    expect(connectionStatus.data).toMatchObject({
      connected: false,
      reconnecting: true,
      queuedMessageCount: 2,
    });
  });

  it('connection_status on open includes queuedMessageCount (0 after replay)', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    // Disconnect
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    // Queue messages
    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });
    ws.sendEvent({ type: 'msg3' });

    let connectionStatus = null;
    ws.onEvent((event) => {
      if (event.type === 'connection_status') {
        connectionStatus = event;
      }
    });

    // Reconnect (replay happens here)
    mockReadyState = MockWebSocket.OPEN;
    mockSend.mockClear();
    triggerWebSocketOpen();

    expect(connectionStatus).toBeTruthy();
    expect(connectionStatus.data).toMatchObject({
      connected: true,
      reconnected: true,
      queuedMessageCount: 0, // After replay
    });

    // Verify messages were actually replayed (plus the focus report)
    expect(mockSend).toHaveBeenCalledTimes(4);
    expect(mockSend).toHaveBeenNthCalledWith(1, FOCUS_REPORT);
  });

  it('connection_status on initial open includes queuedMessageCount', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    // Queue messages before initial open
    mockReadyState = MockWebSocket.CONNECTING;
    ws.sendEvent({ type: 'msg1' });
    ws.sendEvent({ type: 'msg2' });

    let connectionStatus = null;
    ws.onEvent((event) => {
      if (event.type === 'connection_status') {
        connectionStatus = event;
      }
    });

    // Initial open (no replay)
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    expect(connectionStatus).toBeTruthy();
    expect(connectionStatus.data).toMatchObject({
      connected: true,
      reconnected: false,
      queuedMessageCount: 2, // Not replayed on initial connection
    });
  });
});

describe('WebSocketService - Miscellaneous Queue Tests', () => {
  it('handles mixed sending (some queued, some immediate)', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockSend.mockClear(); // drop the focus report sent on open

    // Send while connected - immediate
    ws.sendEvent({ type: 'immediate1' });
    expect(mockSend).toHaveBeenCalledTimes(1);

    // Disconnect
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    // Queue while disconnected
    ws.sendEvent({ type: 'queued1' });
    ws.sendEvent({ type: 'queued2' });

    expect(ws.getQueuedMessageCount()).toBe(2);

    // Reconnect
    mockReadyState = MockWebSocket.OPEN;
    mockSend.mockClear();
    triggerWebSocketOpen();

    // Queued messages should be sent, after the focus report
    expect(mockSend).toHaveBeenCalledTimes(3);
    expect(mockSend).toHaveBeenNthCalledWith(1, FOCUS_REPORT);

    // Send again while connected - immediate
    ws.sendEvent({ type: 'immediate2' });
    expect(mockSend).toHaveBeenCalledTimes(4);
  });

  it('handles empty queue flush', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockSend.mockClear();

    const sentCount = ws.flushQueuedMessages();

    expect(sentCount).toBe(0);
    expect(mockSend).not.toHaveBeenCalled();
  });

  it('handles queue overflow gracefully', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.CLOSED;

    // Queue exactly 100 messages
    for (let i = 0; i < 100; i++) {
      ws.sendEvent({ type: `msg${i}` });
    }

    expect(ws.getQueuedMessageCount()).toBe(100);

    // Add one more - should drop oldest
    ws.sendEvent({ type: 'msg101' });

    expect(ws.getQueuedMessageCount()).toBe(100);
    expect(debugLog).toHaveBeenCalledWith(
      expect.stringContaining('Queue full (100 messages). Dropped oldest message.'),
    );
  });
});

describe('WebSocketService - freeze() and resume() queue preservation', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(Math, 'random').mockReturnValue(0.5);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('preserves queue across freeze() then resume() with replay', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    // Initial connection
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    // Disconnect and queue messages
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    ws.sendEvent({ type: 'frozen_msg1' });
    ws.sendEvent({ type: 'frozen_msg2' });

    expect(ws.getQueuedMessageCount()).toBe(2);

    // Freeze should preserve queue
    ws.freeze();

    expect(ws.getQueuedMessageCount()).toBe(2);
    expect(ws.isConnected()).toBe(false);

    // Resume triggers reconnect
    mockReadyState = MockWebSocket.OPEN;
    ws.resume();
    triggerWebSocketOpen();

    // Messages should be replayed after resume → reconnect
    expect(mockSend).toHaveBeenCalled();
    expect(ws.getQueuedMessageCount()).toBe(0);
  });
});

// ---------------------------------------------------------------------------
// Reattach tests
// ---------------------------------------------------------------------------

describe('WebSocketService - __seq tracking', () => {
  it('tracks __seq per chat from incoming events', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    // Set active chat
    ws.setActiveChatId('chat-1');

    // Simulate events with __seq
    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-1' }, __seq: 5 });
    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-1' }, __seq: 10 });
    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-1' }, __seq: 8 }); // out of order, should be ignored

    expect(ws.getLastSeq('chat-1')).toBe(10);
    expect(ws.getActiveChatSeq()).toBe(10);
  });

  it('tracks __seq for different chats independently', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    ws.setActiveChatId('chat-1');

    // Events for chat-1
    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-1' }, __seq: 3 });
    // Events for chat-2 (via explicit chat_id in data)
    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-2' }, __seq: 7 });

    expect(ws.getLastSeq('chat-1')).toBe(3);
    expect(ws.getLastSeq('chat-2')).toBe(7);
  });

  it('falls back to activeChatId when data has no chat_id', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    ws.setActiveChatId('chat-1');

    // Event without chat_id in data — should fall back to activeChatId
    triggerWebSocketMessage({ type: 'stream_chunk', data: { content: 'hello' }, __seq: 4 });

    expect(ws.getLastSeq('chat-1')).toBe(4);
    expect(ws.getActiveChatSeq()).toBe(4);
  });

  it('ignores non-number __seq values', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    ws.setActiveChatId('chat-1');

    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-1' }, __seq: 'not-a-number' });
    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-1' } }); // no __seq at all

    expect(ws.getLastSeq('chat-1')).toBeUndefined();
    expect(ws.getActiveChatSeq()).toBeUndefined();
  });

  it('getActiveChatSeq returns undefined when activeChatId is null', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    // Don't set activeChatId
    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-1' }, __seq: 5 });

    expect(ws.getLastSeq('chat-1')).toBe(5);
    expect(ws.getActiveChatSeq()).toBeUndefined();
  });
});

describe('WebSocketService - reattach on reconnect', () => {
  // Disable fake timers for these tests — we need real Promise resolution
  // for the async clientFetch() inside connect().
  beforeEach(() => {
    vi.useRealTimers();
    // vi.clearAllMocks() in the outer beforeEach resets clientFetch mock.
    // Re-establish the default mock (backend NOT processing).
    clientFetch.mockImplementation(() =>
      Promise.resolve({
        ok: true,
        status: 200,
        json: () => Promise.resolve({ active: false }),
        headers: new Headers(),
      } as Response),
    );
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  async function connectAndAwaitReconnect(ws: WebSocketService) {
    const connectPromise = ws.connect();
    // Flush microtasks for the clientFetch Promise to resolve, then await connect
    await Promise.resolve();
    await Promise.resolve();
    await connectPromise;
  }

  it('adds reattach params on reconnect when a seq is known', async () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen(); // Initial connection

    ws.setActiveChatId('chat-abc');
    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-abc', __seq: 42 } });
    expect(ws.getLastSeq('chat-abc')).toBe(42);

    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    mockSend.mockClear();
    await connectAndAwaitReconnect(ws);
    mockReadyState = MockWebSocket.OPEN;
    await triggerWebSocketOpen();

    // No status round-trip: the server's run buffer decides what to replay.
    expect(clientFetch).not.toHaveBeenCalled();
    expect(appendClientIdToUrl).toHaveBeenCalledWith(expect.stringContaining('reattach=chat-abc'));
    expect(appendClientIdToUrl).toHaveBeenCalledWith(expect.stringContaining('after_seq=42'));
  });

  it('skips reattach when activeChatId is null', async () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    // Do NOT set activeChatId (stays null)
    triggerWebSocketMessage({ type: 'stream_chunk', data: { chat_id: 'chat-abc' }, __seq: 10 });

    // Disconnect
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    // Reconnect — keep readyState CLOSED so connect() runs
    await connectAndAwaitReconnect(ws);
    mockReadyState = MockWebSocket.OPEN;
    await triggerWebSocketOpen();

    // clientFetch should NOT have been called (no active chat)
    expect(clientFetch).not.toHaveBeenCalled();
    expect(appendClientIdToUrl).not.toHaveBeenCalledWith(expect.stringContaining('reattach='));
  });

  it('skips reattach when no last seq is known for the chat', async () => {
    const ws = WebSocketService.getInstance();
    ws.connect();

    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    ws.setActiveChatId('chat-xyz');
    // No events with __seq for this chat, so no seq is tracked

    // Disconnect
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose();

    // Reconnect — keep readyState CLOSED so connect() runs
    await connectAndAwaitReconnect(ws);
    mockReadyState = MockWebSocket.OPEN;
    await triggerWebSocketOpen();

    // clientFetch should NOT have been called (no last seq)
    expect(clientFetch).not.toHaveBeenCalled();
  });

  it('does not add reattach params on initial connection (wasConnectedBefore=false)', async () => {
    const ws = WebSocketService.getInstance();

    ws.setActiveChatId('chat-abc');

    // Initial connect (wasConnectedBefore is false)
    mockReadyState = MockWebSocket.OPEN;
    ws.connect();
    triggerWebSocketOpen();

    // clientFetch should NOT have been called on initial connect
    expect(clientFetch).not.toHaveBeenCalled();
    expect(appendClientIdToUrl).not.toHaveBeenCalledWith(expect.stringContaining('reattach='));
  });
});

describe('WebSocketService - lifecycle signals (pause / session_close)', () => {
  it('sends a pause control frame on freeze()', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockSend.mockClear();

    ws.freeze();

    expect(mockSend).toHaveBeenCalledWith(JSON.stringify({ type: 'pause' }));
  });

  it('sends a session_close control frame on pagehide', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockSend.mockClear();

    window.dispatchEvent(new Event('pagehide'));

    expect(mockSend).toHaveBeenCalledWith(JSON.stringify({ type: 'session_close' }));
  });
});

describe('WebSocketService - control frames in cloud mode (INT-3)', () => {
  beforeEach(() => {
    cloudModeRef.value = true;
  });

  afterEach(() => {
    cloudModeRef.value = false;
  });

  it('does NOT send a pause frame on freeze() in cloud mode', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockSend.mockClear();

    ws.freeze();

    // freeze() should NOT send pause in cloud mode
    expect(mockSend).not.toHaveBeenCalledWith(JSON.stringify({ type: 'pause' }));
    // but freeze() still closes the connection
    expect(ws.isConnected()).toBe(false);
  });

  it('still sends session_close on pagehide in cloud mode (best-effort, unchanged)', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockSend.mockClear();

    window.dispatchEvent(new Event('pagehide'));

    // session_close is fire-and-forget; platform hub tolerates it (no error)
    expect(mockSend).toHaveBeenCalledWith(JSON.stringify({ type: 'session_close' }));
  });
});

describe('WebSocketService - freeze() pause gated on the host localTerminal capability', () => {
  it('sends the pause dead-letter when the active host has a local terminal', () => {
    activeHostRef.value = makeTestHost({ localTerminal: true });
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockSend.mockClear();

    ws.freeze();

    expect(mockSend).toHaveBeenCalledWith(JSON.stringify({ type: 'pause' }));
  });

  it('skips the pause dead-letter when the active host has no local terminal', () => {
    activeHostRef.value = makeTestHost({ localTerminal: false });
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockSend.mockClear();

    ws.freeze();

    expect(mockSend).not.toHaveBeenCalledWith(JSON.stringify({ type: 'pause' }));
    // freeze() still closes the connection either way
    expect(ws.isConnected()).toBe(false);
  });

  it('falls back to the mode-aware capability when no host is active (local build sends pause)', () => {
    // No active host (reset in beforeEach) and cloud mode off → the local
    // capability default (true) governs, so the pause dead-letter is sent.
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();
    mockSend.mockClear();

    ws.freeze();

    expect(mockSend).toHaveBeenCalledWith(JSON.stringify({ type: 'pause' }));
  });
});

// ---------------------------------------------------------------------------
// DOM bridge suppression (high-frequency event types)
// ---------------------------------------------------------------------------

describe('WebSocketService - DOM bridge suppression', () => {
  let dispatched;
  let handler;

  beforeEach(() => {
    dispatched = [];
    handler = (e) => dispatched.push(e.detail?.type);
    window.addEventListener('sprout:wsevent', handler);
  });

  afterEach(() => {
    window.removeEventListener('sprout:wsevent', handler);
  });

  it('bridges lifecycle events to the DOM', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    triggerWebSocketMessage({ type: 'agent_session_update', data: {} });

    expect(dispatched).toContain('agent_session_update');
  });

  it('suppresses per-token events (stream_chunk, command_output, query_progress) on the DOM bridge', () => {
    const ws = WebSocketService.getInstance();
    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    triggerWebSocketOpen();

    triggerWebSocketMessage({ type: 'stream_chunk', data: { chunk: 'x' } });
    triggerWebSocketMessage({ type: 'command_output', data: { chunk: 'y' } });
    triggerWebSocketMessage({ type: 'query_progress', data: {} });

    // The per-callback fan-out still delivers the events (tracked via __seq etc.),
    // but none of them reach the window bridge.
    expect(dispatched).not.toContain('stream_chunk');
    expect(dispatched).not.toContain('command_output');
    expect(dispatched).not.toContain('query_progress');
  });
});

describe('WebSocketService - deliverLocal', () => {
  it('hands an in-page event to every listener, like a server event', () => {
    const ws = WebSocketService.getInstance();
    const first = vi.fn();
    const second = vi.fn();
    ws.onEvent(first);
    ws.onEvent(second);
    const event = { type: 'tool_end', data: { tool_name: 'edit_file', status: 'completed' } };
    ws.deliverLocal(event as never);
    expect(first).toHaveBeenCalledWith(event);
    expect(second).toHaveBeenCalledWith(event);
    ws.removeEvent(first);
    ws.removeEvent(second);
  });
});

describe('WebSocketService - in-browser agent connection state', () => {
  function statusEvents(ws: WebSocketService): unknown[] {
    const seen: unknown[] = [];
    ws.onEvent((event) => {
      if (event.type === 'connection_status') seen.push(event.data);
    });
    return seen;
  }

  it('is connected once the in-browser agent is ready, with no socket open', () => {
    const ws = WebSocketService.getInstance();
    const seen = statusEvents(ws);

    ws.setLocalAgentState('starting');
    expect(ws.isConnected()).toBe(false);
    expect(seen).toEqual([]);

    ws.setLocalAgentState('ready');
    expect(ws.isConnected()).toBe(true);
    expect(seen).toEqual([{ connected: true }]);
  });

  it('does not report connected while the agent is starting, even if the socket opens', async () => {
    const ws = WebSocketService.getInstance();
    const seen = statusEvents(ws);
    ws.setLocalAgentState('starting');

    ws.connect();
    mockReadyState = MockWebSocket.OPEN;
    await triggerWebSocketOpen();

    expect(ws.isConnected()).toBe(false);
    expect(seen).toEqual([]);
  });

  it('stays connected when the events socket closes while the agent is ready', () => {
    const ws = WebSocketService.getInstance();
    ws.setLocalAgentState('ready');
    const seen = statusEvents(ws);

    ws.connect();
    mockReadyState = MockWebSocket.CLOSED;
    triggerWebSocketClose({ code: 1006, reason: 'Abnormal closure' });

    expect(ws.isConnected()).toBe(true);
    expect(seen).toEqual([]);
  });

  it.each(['starting', 'ready'] as const)(
    'shows no connection-error toast when the socket fails (agent %s)',
    (state) => {
      const ws = WebSocketService.getInstance();
      ws.setLocalAgentState(state);

      ws.connect();
      triggerWebSocketError(new Event('error'));

      expect(notificationBus.notify).not.toHaveBeenCalled();
    },
  );

  it('still shows the connection-error toast for a socket-backed agent', () => {
    const ws = WebSocketService.getInstance();

    ws.connect();
    triggerWebSocketError(new Event('error'));

    expect(notificationBus.notify).toHaveBeenCalledWith('error', 'Connection Error', expect.any(String));
  });

  it('returns to the socket state when the agent is no longer in the page', () => {
    const ws = WebSocketService.getInstance();
    ws.setLocalAgentState('ready');
    const seen = statusEvents(ws);

    ws.setLocalAgentState('none');

    expect(ws.isConnected()).toBe(false);
    expect(seen).toEqual([{ connected: false }]);
  });
});

describe('WebSocketService - daemon agent backend', () => {
  it("connects to the daemon backend's own socket, not the host transport's", () => {
    // The platform's transport.wsURL is the platform's socket, which does not
    // carry the project folder's agent events; the daemon backend names its own.
    activeHostRef.value = {
      transport: {
        apiBaseURL: 'https://platform.test',
        wsURL: 'wss://platform.test/ws',
        authMode: 'bearer',
        agent: {
          kind: 'daemon',
          apiBaseURL: '/workspace/ws-1/proxy',
          wsURL: 'wss://platform.test/workspace/ws-1/proxy/ws',
        },
      },
    };
    const ws = WebSocketService.getInstance();
    ws.connect();
    expect(WebSocketService.instance.ws.url).toBe('wss://platform.test/workspace/ws-1/proxy/ws?client=test');
  });
});
