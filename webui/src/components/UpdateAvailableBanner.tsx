import { X } from 'lucide-react';
import React, { useState, useEffect, useCallback, useRef } from 'react';
import { fetchRuntimeConfig } from '../bootstrapAdapter';
import type { RuntimeConfig } from '../types/runtimeConfig';
import './UpdateAvailableBanner.css';

const DISMISSAL_KEY = 'sprout:update-banner-dismissed';

/**
 * Dismissible "new release available" banner, fed by the daemon's cached
 * (at-most-daily) GitHub release check via the bootstrap payload. Shows
 * at most once per browser profile per newer version; dismissal persists
 * in localStorage keyed by the latest version so a subsequent release
 * notifies again.
 */
const UpdateAvailableBanner: React.FC = () => {
  const [update, setUpdate] = useState<NonNullable<RuntimeConfig['update']>>();
  // Ref mirror of `update` so the document listener (bound once) can read
  // the current value without re-binding on every render.
  const updateRef = useRef(update);
  updateRef.current = update;

  useEffect(() => {
    let cancelled = false;
    fetchRuntimeConfig()
      .then((config) => {
        if (cancelled || !config.update) return;
        if (localStorage.getItem(`${DISMISSAL_KEY}:${config.update.latest}`)) return;
        setUpdate(config.update);
      })
      .catch(() => {
        // Bootstrap failures leave the banner hidden; the app-level
        // bootstrap path already surfaces connectivity problems.
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const handleDismiss = useCallback(() => {
    const current = updateRef.current;
    if (current) {
      localStorage.setItem(`${DISMISSAL_KEY}:${current.latest}`, Date.now().toString());
    }
    setUpdate(undefined);
  }, []);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      if (!updateRef.current) return;
      // Let whatever surface holds focus (editor, popover, palette) win the
      // Escape — the banner only reacts when nothing focused swallows it.
      if (
        event.target instanceof Element &&
        event.target.closest('input, textarea, select, [contenteditable], [role="dialog"], [role="listbox"]')
      ) {
        return;
      }
      handleDismiss();
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [handleDismiss]);

  if (!update) return null;

  return (
    <div className="update-banner" role="status">
      <span className="update-banner-text">
        Sprout {update.latest} is available (running {update.current}).
      </span>
      <button className="update-banner-dismiss" onClick={handleDismiss} aria-label="Dismiss update notification">
        <X size={14} />
      </button>
    </div>
  );
};

export default UpdateAvailableBanner;
