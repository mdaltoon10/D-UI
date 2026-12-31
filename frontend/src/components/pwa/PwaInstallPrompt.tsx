import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CloseOutlined, DownloadOutlined } from '@ant-design/icons';
import './PwaInstallPrompt.css';

const DISMISS_KEY = 'd-ui:pwa-install-dismissed';
const ICON_VERSION = 'd-ui-2';

function isStandaloneMode(): boolean {
  if (typeof window === 'undefined') return false;
  const nav = window.navigator as Navigator & { standalone?: boolean };
  return (
    nav.standalone === true ||
    window.matchMedia?.('(display-mode: standalone)').matches === true
  );
}

function isIOSBrowser(): boolean {
  if (typeof window === 'undefined') return false;
  const ua = window.navigator.userAgent || '';
  return /iPhone|iPad|iPod/i.test(ua);
}

function resolveBasePath(): string {
  if (typeof window === 'undefined') return '/';
  const raw = window.X_UI_BASE_PATH || '/';
  const withLead = raw.startsWith('/') ? raw : `/${raw}`;
  return withLead.endsWith('/') ? withLead : `${withLead}/`;
}

export default function PwaInstallPrompt() {
  const { i18n } = useTranslation();
  const isFa = i18n.language?.toLowerCase().startsWith('fa');

  const [visible, setVisible] = useState(false);
  const [deferredPrompt, setDeferredPrompt] = useState<BeforeInstallPromptEvent | null>(null);
  const [showHint, setShowHint] = useState(false);

  useEffect(() => {
    if (isStandaloneMode()) return;

    let dismissed = false;
    try {
      dismissed = sessionStorage.getItem(DISMISS_KEY) === '1';
    } catch {
      dismissed = false;
    }
    if (dismissed) return;

    if (window.__DUI_INSTALL_PROMPT__) {
      setDeferredPrompt(window.__DUI_INSTALL_PROMPT__);
    }
    setVisible(true);

    const onPromptReady = () => {
      if (window.__DUI_INSTALL_PROMPT__) {
        setDeferredPrompt(window.__DUI_INSTALL_PROMPT__);
        setShowHint(false);
      }
    };

    const onBeforeInstall = (event: Event) => {
      event.preventDefault();
      const promptEvent = event as BeforeInstallPromptEvent;
      window.__DUI_INSTALL_PROMPT__ = promptEvent;
      setDeferredPrompt(promptEvent);
      setShowHint(false);
      setVisible(true);
    };

    const onInstalled = () => {
      window.__DUI_INSTALL_PROMPT__ = null;
      setDeferredPrompt(null);
      setVisible(false);
    };

    window.addEventListener('dui:install-prompt-ready', onPromptReady);
    window.addEventListener('beforeinstallprompt', onBeforeInstall);
    window.addEventListener('dui:app-installed', onInstalled);
    window.addEventListener('appinstalled', onInstalled);

    return () => {
      window.removeEventListener('dui:install-prompt-ready', onPromptReady);
      window.removeEventListener('beforeinstallprompt', onBeforeInstall);
      window.removeEventListener('dui:app-installed', onInstalled);
      window.removeEventListener('appinstalled', onInstalled);
    };
  }, []);

  if (!visible || isStandaloneMode()) return null;

  const iconSrc = `${resolveBasePath()}icons/d-ui-192.png?v=${ICON_VERSION}`;
  const hostLabel = typeof window !== 'undefined' ? window.location.host : 'd-ui';

  const handleDismiss = () => {
    setVisible(false);
    try {
      sessionStorage.setItem(DISMISS_KEY, '1');
    } catch {
      // ignore storage errors
    }
  };

  const handleInstall = async () => {
    const promptEvent = deferredPrompt || window.__DUI_INSTALL_PROMPT__ || null;
    if (promptEvent) {
      try {
        await promptEvent.prompt();
        const choice = await promptEvent.userChoice;
        if (choice.outcome === 'accepted') {
          window.__DUI_INSTALL_PROMPT__ = null;
          setDeferredPrompt(null);
          setVisible(false);
          return;
        }
      } catch {
        setShowHint(true);
        return;
      }
      window.__DUI_INSTALL_PROMPT__ = null;
      setDeferredPrompt(null);
      setShowHint(true);
      return;
    }
    setShowHint(true);
  };

  const hintText = isIOSBrowser()
    ? isFa
      ? 'دکمه Share را بزنید و Add to Home Screen را انتخاب کنید'
      : 'Tap Share → Add to Home Screen'
    : isFa
      ? 'از منوی مرورگر (⋮) گزینه Install app / Add to Home screen را بزنید'
      : 'Open browser menu (⋮) → Install app / Add to Home screen';

  return (
    <div
      className="dui-pwa-banner"
      role="region"
      aria-label={isFa ? 'نصب اپلیکیشن d-ui' : 'Install d-ui'}
    >
      <div className="dui-pwa-banner__row">
        <img src={iconSrc} alt="d-ui" className="dui-pwa-banner__icon" width={40} height={40} />
        <div className="dui-pwa-banner__meta">
          <div className="dui-pwa-banner__title">{isFa ? 'نصب d-ui' : 'Install d-ui'}</div>
          <div className="dui-pwa-banner__host" dir="ltr">
            {hostLabel}
          </div>
        </div>
        <button type="button" className="dui-pwa-banner__install" onClick={handleInstall}>
          <DownloadOutlined />
          <span>{isFa ? 'نصب' : 'Install'}</span>
        </button>
        <button
          type="button"
          className="dui-pwa-banner__close"
          onClick={handleDismiss}
          aria-label={isFa ? 'بستن' : 'Dismiss'}
        >
          <CloseOutlined />
        </button>
      </div>
      {showHint && <div className="dui-pwa-banner__hint">{hintText}</div>}
    </div>
  );
}
