import { useEffect } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router';
import { useWebSocketBridge } from '@/api/websocketBridge';
import { usePageTitle } from '@/hooks/usePageTitle';
import CommandPalette from '@/components/command-palette/CommandPalette';
import PwaInstallPrompt from '@/components/pwa/PwaInstallPrompt';

const isAllowedResellerPath = (p: string) =>
  p === '/' || p === '/clients' || p === '/authentication' || p.startsWith('/portal');

export default function PanelLayout() {
  useWebSocketBridge();
  usePageTitle();
  const location = useLocation();
  const navigate = useNavigate();

  useEffect(() => {
    const isResellerBackend = typeof window !== 'undefined' && !!window.X_UI_IS_RESELLER;
    const isProductionBackend = typeof window !== 'undefined' && !!window.X_UI_CUR_VER;
    if (!isResellerBackend && isProductionBackend) {
      localStorage.removeItem('daltoon_current_admin');
      sessionStorage.removeItem('daltoon_is_reseller');
      sessionStorage.removeItem('daltoon_reseller_webpath');
      localStorage.removeItem('daltoon_reseller_webpath');
    }
  }, []);

  useEffect(() => {
    const isReseller =
      typeof window !== 'undefined' && typeof window.X_UI_BASE_PATH !== 'undefined'
        ? !!window.X_UI_IS_RESELLER
        : !!localStorage.getItem('daltoon_current_admin');
    if (isReseller) {
      try {
        const basePath = (typeof window !== 'undefined' && window.X_UI_BASE_PATH) || '/';
        const path = location.pathname;
        const normalizedBase = basePath.endsWith('/') ? basePath.slice(0, -1) : basePath;
        let internalPath = path;
        if (normalizedBase && internalPath.toLowerCase().startsWith(normalizedBase.toLowerCase())) {
          internalPath = internalPath.substring(normalizedBase.length);
        }
        if (!internalPath.startsWith('/')) internalPath = `/${internalPath}`;
        const cleanPath =
          internalPath.replace(/^\/panel\//, '/').replace(/^\/panel$/, '/').replace(/\/+$/, '') || '/';
        if (!isAllowedResellerPath(cleanPath)) {
          navigate('/', { replace: true });
        }
      } catch {
        // ignore navigation normalization errors
      }
    }
  }, [location.pathname, navigate]);

  return (
    <>
      <Outlet />
      <CommandPalette />
      <PwaInstallPrompt />
    </>
  );
}
