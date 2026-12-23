import { X, Download } from 'lucide-react';
import React, { useState, useEffect, useCallback } from 'react';
import { productName } from '../host/branding';
import { useHost } from '../host/useHost';
import './InstallPromptBanner.css';
import { copy, formatCopy } from '../config/copy';

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

const DISMISSAL_KEY = 'sprout:install-prompt-dismissed';

/**
 * PWA install prompt banner for the editor.
 *
 * Listens for the browser's `beforeinstallprompt` event and shows a
 * dismissible banner prompting the user to install the app. The app root
 * renders it in every mode; the browser decides whether to offer an install
 * (it fires the event only where the page is installable).
 *
 * The banner is shown at most once per session after dismissal (persisted
 * in localStorage).
 */
const InstallPromptBanner: React.FC = () => {
  const host = useHost();
  const name = productName(host);
  const [deferredPrompt, setDeferredPrompt] = useState<BeforeInstallPromptEvent | null>(null);
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    const dismissed = localStorage.getItem(DISMISSAL_KEY);
    if (dismissed) return;

    const handler = (e: Event) => {
      e.preventDefault();
      setDeferredPrompt(e as BeforeInstallPromptEvent);
      setVisible(true);
    };

    window.addEventListener('beforeinstallprompt', handler);
    return () => window.removeEventListener('beforeinstallprompt', handler);
  }, []);

  const handleInstall = useCallback(async () => {
    if (!deferredPrompt) return;
    await deferredPrompt.prompt();
    const choice = await deferredPrompt.userChoice;
    if (choice.outcome === 'accepted') {
      localStorage.setItem(DISMISSAL_KEY, Date.now().toString());
    }
    setDeferredPrompt(null);
    setVisible(false);
  }, [deferredPrompt]);

  const handleDismiss = useCallback(() => {
    localStorage.setItem(DISMISSAL_KEY, Date.now().toString());
    setVisible(false);
  }, []);

  if (!visible || !deferredPrompt) return null;

  return (
    <div className="install-prompt-banner" role="banner">
      <Download size={16} className="install-prompt-icon" />
      <span className="install-prompt-text">{formatCopy('install.name.offline.access', { name })}</span>
      <button className="install-prompt-btn install-prompt-btn-primary" onClick={handleInstall}>
        {copy('install')}
      </button>
      <button
        className="install-prompt-btn install-prompt-btn-dismiss"
        onClick={handleDismiss}
        aria-label={copy('dismiss')}
      >
        <X size={14} />
      </button>
    </div>
  );
};

export default InstallPromptBanner;
