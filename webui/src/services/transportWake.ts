/**
 * Window event a host dispatches when the machine behind the events socket
 * is back (a paused dev space it woke): the socket reconnects at once
 * instead of waiting out its backoff.
 */
export const TRANSPORT_WAKE_EVENT = 'sprout:transport-wake';
