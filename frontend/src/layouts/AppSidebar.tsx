import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { ComponentType, CSSProperties } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Drawer, Layout, Menu, Tooltip } from 'antd';
import type { MenuProps } from 'antd';
import {
  ApartmentOutlined,
  CloseOutlined,
  CloudServerOutlined,
  ClusterOutlined,
  CodeOutlined,
  DatabaseOutlined,
  DesktopOutlined,
  DiscordOutlined,
  GithubOutlined,
  HeartOutlined,
  LogoutOutlined,
  MailOutlined,
  MenuOutlined,
  MoonFilled,
  MoonOutlined,
  PushpinFilled,
  PushpinOutlined,
  ReadOutlined,
  SafetyCertificateOutlined,
  SafetyOutlined,
  SearchOutlined,
  SettingOutlined,
  SunOutlined,
  TeamOutlined,
  TelegramFilled,
  WechatOutlined,
} from '@ant-design/icons';

import { endPanelSession } from '@/api/inboundInvalidation';
import { HttpUtil } from '@/utils';
import { getAdminTranslations } from '@/utils/adminI18n';
import { formatPanelVersion } from '@/lib/panel-version';
import { pauseAnimationsUntilLeave, themeModeKey, useTheme } from '@/hooks/useTheme';
import type { ThemeMode } from '@/hooks/useTheme';
import { useAllSettings } from '@/api/queries/useAllSettings';
import { useCommandPalette } from '@/components/command-palette/useCommandPalette';
import { PANEL_ROUTES } from '@/routes/panelRoutes';
import './AppSidebar.css';

const DONATE_URL = 'https://donate.mDaltoon.dev/';
const SHORTCUT_MODIFIER = /Mac|iPhone|iPad|iPod/.test(navigator.userAgent) ? '⌘' : 'Ctrl';
const DOCS_URL = 'https://docs.mDaltoon.dev/';
const REPO_URL = 'https://github.com/mdaltoon10/D-UI';
const LOGOUT_KEY = '__logout__';
const ADMIN_PARENT_KEY = 'admin-access-parent';
const RAIL_WIDTH = 72;
const SIDER_WIDTH = 220;
const SIDEBAR_PINNED_KEY = 'sidebar-pinned';

let hoveredAcrossRemounts = false;

const iconColorByKey: Record<string, string> = {
  '/': '#00b4d8',
  '/inbounds': '#06b6d4',
  '/clients': '#f59e0b',
  '/groups': '#14b8a6',
  '/nodes': '#8b5cf6',
  '/hosts': '#f97316',
  [ADMIN_PARENT_KEY]: '#00b4d8',
  '/authentication': '#00b4d8',
  '/outbound': '#a855f7',
  '/routing': '#c084fc',
  '/api-docs': '#14b8a6',
  '/settings': '#94a3b8',
  '/xray': '#38bdf8',
  [LOGOUT_KEY]: '#ef4444',
};

function getDeveloperByText(lng: string): string {
  const code = lng.toLowerCase();
  if (code.startsWith('fa')) return 'توسعه دهنده';
  if (code.startsWith('ar')) return 'تطوير بواسطة';
  if (code.startsWith('ru')) return 'Разработчик';
  if (code.startsWith('zh')) return '开发者';
  if (code.startsWith('tr')) return 'Geliştirici';
  if (code.startsWith('es')) return 'Desarrollador';
  if (code.startsWith('pt')) return 'Desenvolvedor';
  if (code.startsWith('vi')) return 'Nhà phát triển';
  if (code.startsWith('ja')) return '開発者';
  if (code.startsWith('uk')) return 'Розробник';
  if (code.startsWith('id')) return 'Pengembang';
  return 'Developer By';
}

function DonateButton({ ariaLabel }: { ariaLabel: string }) {
  return (
    <a
      href={DONATE_URL}
      target="_blank"
      rel="noopener noreferrer"
      className="sidebar-donate"
      aria-label={ariaLabel}
      title={ariaLabel}
    >
      <HeartOutlined aria-hidden />
    </a>
  );
}

function DocsButton({ ariaLabel }: { ariaLabel: string }) {
  return (
    <a
      href={DOCS_URL}
      target="_blank"
      rel="noopener noreferrer"
      className="sidebar-docs"
      aria-label={ariaLabel}
      title={ariaLabel}
    >
      <ReadOutlined aria-hidden />
    </a>
  );
}

function VersionBadge({ version, collapsed }: { version: string; collapsed?: boolean }) {
  if (!version) return null;
  const label = formatPanelVersion(version);
  return (
    <a
      href={REPO_URL}
      target="_blank"
      rel="noopener noreferrer"
      className={`sider-version${collapsed ? ' is-collapsed' : ''}`}
      aria-label={`GitHub Daltoon-UI ${label}`}
      title={`GitHub Daltoon-UI ${label}`}
    >
      <GithubOutlined aria-hidden />
      {!collapsed && <span className="sider-version-text">{label}</span>}
    </a>
  );
}

function ThemeCycleButton({
  id,
  mode,
  isDark,
  isUltra,
  onCycle,
  ariaLabel,
}: {
  id: string;
  mode: ThemeMode;
  isDark: boolean;
  isUltra: boolean;
  onCycle: () => void;
  ariaLabel: string;
}) {
  const icon =
    mode === 'system' ? (
      <DesktopOutlined aria-hidden />
    ) : !isDark ? (
      <SunOutlined aria-hidden />
    ) : !isUltra ? (
      <MoonOutlined aria-hidden />
    ) : (
      <MoonFilled aria-hidden />
    );
  return (
    <button
      id={id}
      type="button"
      className="sidebar-theme-cycle"
      aria-label={ariaLabel}
      title={ariaLabel}
      onClick={onCycle}
    >
      {icon}
    </button>
  );
}

function readSidebarPinned() {
  try {
    return localStorage.getItem(SIDEBAR_PINNED_KEY) === 'true';
  } catch {
    return false;
  }
}

function saveSidebarPinned(pinned: boolean) {
  try {
    localStorage.setItem(SIDEBAR_PINNED_KEY, String(pinned));
  } catch {
    // ignore storage errors
  }
}

export interface AppSidebarProps {
  confirmLeave?: (action: () => void | Promise<void>) => void;
}

export default function AppSidebar({ confirmLeave }: AppSidebarProps = {}) {
  const { t, i18n } = useTranslation();
  const { mode, isDark, isUltra, cycleTheme: advanceTheme } = useTheme();
  const { open: openCommandPalette } = useCommandPalette();
  const navigate = useNavigate();
  const { pathname, hash } = useLocation();
  const { allSetting } = useAllSettings();
  const showSubFormats = !!(allSetting.subJsonEnable || allSetting.subClashEnable);
  const showSubBalancers = !!allSetting.subJsonEnable;
  const adminTranslations = useMemo(() => getAdminTranslations(i18n.language), [i18n.language]);

  const [hovered, setHovered] = useState(() => hoveredAcrossRemounts);
  const [pinned, setPinned] = useState(readSidebarPinned);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const drawerTriggerRef = useRef<HTMLButtonElement>(null);
  const drawerCloseRef = useRef<HTMLButtonElement>(null);
  const restoreDrawerFocus = useRef(false);

  const dismissDrawer = () => {
    restoreDrawerFocus.current = true;
    setDrawerOpen(false);
  };
  const afterDrawerChange = (open: boolean) => {
    if (open) {
      if (document.activeElement?.contains(drawerCloseRef.current)) {
        drawerCloseRef.current?.focus({ preventScroll: true });
      }
    } else if (restoreDrawerFocus.current) {
      restoreDrawerFocus.current = false;
      drawerTriggerRef.current?.focus({ preventScroll: true });
    }
  };

  const railCollapsed = !hovered && !pinned;
  const railStyle = useMemo(
    () => ({ '--sider-rail': `${pinned ? SIDER_WIDTH : RAIL_WIDTH}px` }) as CSSProperties,
    [pinned],
  );
  const rootRef = useRef<HTMLDivElement>(null);
  const updateHovered = useCallback((value: boolean) => {
    hoveredAcrossRemounts = value;
    setHovered(value);
  }, []);
  const togglePinned = useCallback(() => {
    const next = !pinned;
    saveSidebarPinned(next);
    setPinned(next);
  }, [pinned]);
  useEffect(() => {
    const timer = window.setTimeout(() => {
      const el = rootRef.current;
      if (el) updateHovered(el.matches(':hover'));
    }, 150);
    return () => window.clearTimeout(timer);
  }, [updateHovered]);

  const isReseller = useMemo(() => {
    if (typeof window !== 'undefined' && typeof window.X_UI_BASE_PATH !== 'undefined') {
      return Boolean(window.X_UI_IS_RESELLER);
    }
    try {
      return !!localStorage.getItem('daltoon_current_admin');
    } catch {
      return false;
    }
  }, []);

  const currentAdmin = useMemo(() => {
    try {
      const raw = localStorage.getItem('daltoon_current_admin');
      if (!raw) return null;
      return JSON.parse(raw) as { username?: string; remark?: string; webPath?: string };
    } catch {
      return null;
    }
  }, []);

  const brandName = useMemo(() => {
    if (currentAdmin?.remark) return currentAdmin.remark;
    if (currentAdmin?.username) return currentAdmin.username;
    if (isReseller && window.X_UI_RESELLER_USER) return window.X_UI_RESELLER_USER;
    return 'Daltoon-UI';
  }, [currentAdmin, isReseller]);

  const collapsedBrand = useMemo(() => {
    if (brandName === 'Daltoon-UI') return 'D';
    return brandName.length > 2 ? brandName.substring(0, 2).toUpperCase() : brandName;
  }, [brandName]);

  const currentTheme: 'light' | 'dark' = isDark ? 'dark' : 'light';
  const panelVersion = window.X_UI_CUR_VER || '';

  const tabs = useMemo<{ key: string; icon: ComponentType<{ style?: CSSProperties }>; title: string }[]>(() => {
    if (isReseller) {
      const resellerRoutes = PANEL_ROUTES.filter((r) => r.path === '/' || r.path === '/clients');
      return [
        ...resellerRoutes.map((route) => ({
          key: route.path,
          icon: route.icon as ComponentType<{ style?: CSSProperties }>,
          title: t(route.titleKey),
        })),
        {
          key: '/authentication',
          icon: SafetyCertificateOutlined as ComponentType<{ style?: CSSProperties }>,
          title: adminTranslations.authentication,
        },
        {
          key: LOGOUT_KEY,
          icon: LogoutOutlined as ComponentType<{ style?: CSSProperties }>,
          title: t('logout'),
        },
      ];
    }

    const ownerItems: { key: string; icon: ComponentType<{ style?: CSSProperties }>; title: string }[] = [];
    for (const route of PANEL_ROUTES) {
      if (
        route.path === '/admins' ||
        route.path === '/admin-access' ||
        route.path === '/clients-admin' ||
        route.path === '/authentication' ||
        route.path === '/sponsors'
      ) {
        continue;
      }
      ownerItems.push({
        key: route.path,
        icon: route.icon as ComponentType<{ style?: CSSProperties }>,
        title: t(route.titleKey),
      });
      if (route.path === '/hosts') {
        ownerItems.push({
          key: ADMIN_PARENT_KEY,
          icon: SafetyCertificateOutlined as ComponentType<{ style?: CSSProperties }>,
          title: adminTranslations.adminAccess,
        });
      }
    }
    ownerItems.push({
      key: LOGOUT_KEY,
      icon: LogoutOutlined as ComponentType<{ style?: CSSProperties }>,
      title: t('logout'),
    });
    return ownerItems;
  }, [t, isReseller, adminTranslations]);

  const navItems = useMemo(() => tabs.filter((tab) => tab.key !== LOGOUT_KEY), [tabs]);
  const utilItems = useMemo(() => tabs.filter((tab) => tab.key === LOGOUT_KEY), [tabs]);

  const settingsChildren = useMemo<NonNullable<MenuProps['items']>>(() => {
    const children: NonNullable<MenuProps['items']> = [
      {
        key: '/settings#general',
        icon: <SettingOutlined style={{ color: '#00b4d8' }} aria-hidden />,
        label: t('pages.settings.panelSettings'),
      },
      {
        key: '/settings#security',
        icon: <SafetyOutlined style={{ color: '#f43f5e' }} aria-hidden />,
        label: t('pages.settings.securitySettings'),
      },
      {
        key: '/settings#telegram',
        icon: <TelegramFilled style={{ color: '#0ea5e9' }} aria-hidden />,
        label: t('pages.settings.TGBotSettings'),
      },
      {
        key: '/settings#email',
        icon: <MailOutlined style={{ color: '#f59e0b' }} aria-hidden />,
        label: t('pages.settings.emailSettings'),
      },
      {
        key: '/settings#discord',
        icon: <DiscordOutlined style={{ color: '#6366f1' }} aria-hidden />,
        label: t('pages.settings.discordSettings'),
      },
      {
        key: '/settings#wechat',
        icon: <WechatOutlined style={{ color: '#22c55e' }} aria-hidden />,
        label: t('pages.settings.wechatSettings'),
      },
      {
        key: '/settings#subscription',
        icon: <CloudServerOutlined style={{ color: '#8b5cf6' }} aria-hidden />,
        label: t('pages.settings.subSettings'),
      },
    ];
    if (showSubFormats) {
      children.push({
        key: '/settings#subscription-formats',
        icon: <CodeOutlined style={{ color: '#ec4899' }} aria-hidden />,
        label: t('menu.subFormats'),
      });
    }
    if (showSubBalancers) {
      children.push({
        key: '/settings#subscription-balancers',
        icon: <ApartmentOutlined style={{ color: '#14b8a6' }} aria-hidden />,
        label: t('pages.settings.subBalancers.menu'),
      });
    }
    return children;
  }, [t, showSubFormats, showSubBalancers]);

  const xrayChildren = useMemo<NonNullable<MenuProps['items']>>(
    () => [
      {
        key: '/xray#basic',
        icon: <SettingOutlined style={{ color: '#38bdf8' }} aria-hidden />,
        label: t('pages.xray.basicTemplate'),
      },
      {
        key: '/xray#balancer',
        icon: <ClusterOutlined style={{ color: '#a855f7' }} aria-hidden />,
        label: t('pages.xray.Balancers'),
      },
      {
        key: '/xray#dns',
        icon: <DatabaseOutlined style={{ color: '#00b4d8' }} aria-hidden />,
        label: 'DNS',
      },
      {
        key: '/xray#advanced',
        icon: <CodeOutlined style={{ color: '#f97316' }} aria-hidden />,
        label: t('pages.xray.advancedTemplate'),
      },
    ],
    [t],
  );

  const adminChildren = useMemo<NonNullable<MenuProps['items']>>(
    () => [
      {
        key: '/admin-access',
        icon: <TeamOutlined style={{ color: '#00b4d8' }} aria-hidden />,
        label: adminTranslations.adminsList,
      },
      {
        key: '/clients-admin',
        icon: <SafetyOutlined style={{ color: '#ec4899' }} aria-hidden />,
        label: adminTranslations.clientsAdmin,
      },
    ],
    [adminTranslations],
  );

  const settingsActive = pathname === '/settings';
  const xrayActive = pathname === '/xray';
  const adminActive = pathname === '/admin-access' || pathname === '/admins' || pathname === '/clients-admin';
  const selectedKey = settingsActive
    ? `/settings${hash || '#general'}`
    : xrayActive
      ? `/xray${hash || '#basic'}`
      : adminActive
        ? pathname.includes('/clients-admin')
          ? '/clients-admin'
          : '/admin-access'
        : pathname === ''
          ? '/'
          : pathname;
  const openSubmenu = settingsActive
    ? '/settings'
    : xrayActive
      ? '/xray'
      : adminActive
        ? ADMIN_PARENT_KEY
        : null;

  const [openKeys, setOpenKeys] = useState<string[]>(() => (openSubmenu ? [openSubmenu] : []));
  const [prevOpenSubmenu, setPrevOpenSubmenu] = useState(openSubmenu);
  if (openSubmenu !== prevOpenSubmenu) {
    setPrevOpenSubmenu(openSubmenu);
    if (openSubmenu && !openKeys.includes(openSubmenu)) {
      setOpenKeys([...openKeys, openSubmenu]);
    }
  }

  const toMenuItems = useCallback(
    (items: typeof tabs): MenuProps['items'] =>
      items.map((tab) => {
        const Icon = tab.icon;
        const iconColor = iconColorByKey[tab.key] || '#00b4d8';
        const labelNode = tab.title;

        if (tab.key === '/settings') {
          return {
            key: tab.key,
            icon: <Icon style={{ color: iconColor }} aria-hidden />,
            label: labelNode,
            children: settingsChildren,
          };
        }
        if (tab.key === '/xray') {
          return {
            key: tab.key,
            icon: <Icon style={{ color: iconColor }} aria-hidden />,
            label: labelNode,
            children: xrayChildren,
          };
        }
        if (tab.key === ADMIN_PARENT_KEY) {
          return {
            key: tab.key,
            icon: <Icon style={{ color: iconColor }} aria-hidden />,
            label: labelNode,
            children: adminChildren,
          };
        }
        if (tab.key === LOGOUT_KEY) {
          return {
            key: tab.key,
            icon: <Icon style={{ color: iconColor }} aria-hidden />,
            label: <span style={{ color: '#ef4444' }}>{tab.title}</span>,
            title: '',
          };
        }
        return {
          key: tab.key,
          icon: <Icon style={{ color: iconColor }} aria-hidden />,
          label: labelNode,
          title: '',
        };
      }),
    [settingsChildren, xrayChildren, adminChildren],
  );

  const openLink = useCallback(
    (key: string) => {
      if (key === LOGOUT_KEY) {
        const logout = async () => {
          let webPath: string | null = window.X_UI_RESELLER_WEB_PATH || null;
          if (!webPath && isReseller) {
            try {
              const raw = localStorage.getItem('daltoon_current_admin');
              if (raw) {
                const parsed = JSON.parse(raw) as { webPath?: string };
                if (parsed?.webPath) webPath = parsed.webPath;
              }
            } catch {
              // ignore parse error
            }
          }

          let logoutRedirect = window.X_UI_BASE_PATH || '/';
          const cleanBase = logoutRedirect.endsWith('/') ? logoutRedirect : `${logoutRedirect}/`;
          if (isReseller && webPath) {
            const cleanBaseLower = cleanBase.toLowerCase();
            const webPathLower = String(webPath).toLowerCase();
            const rootBase = cleanBaseLower.includes(`/${webPathLower}/`)
              ? `${cleanBase.substring(0, cleanBaseLower.indexOf(`/${webPathLower}/`))}/`
              : cleanBase;
            logoutRedirect = `${rootBase}portal/${webPath}`;
          } else {
            logoutRedirect = cleanBase;
          }

          localStorage.removeItem('daltoon_current_admin');
          sessionStorage.removeItem('daltoon_is_reseller');
          sessionStorage.removeItem('daltoon_reseller_webpath');
          localStorage.removeItem('daltoon_reseller_webpath');

          endPanelSession();
          try {
            await HttpUtil.post('/logout');
          } catch {
            // ignore network error on logout
          }
          window.location.replace(logoutRedirect);
        };
        if (confirmLeave) {
          confirmLeave(logout);
        } else {
          void logout();
        }
        return;
      }
      navigate(key);
    },
    [confirmLeave, isReseller, navigate],
  );

  const onMenuClick = useCallback<NonNullable<MenuProps['onClick']>>(
    ({ key }) => {
      openLink(String(key));
    },
    [openLink],
  );

  const cycleTheme = useCallback(
    (id: string) => {
      pauseAnimationsUntilLeave(id);
      advanceTheme();
    },
    [advanceTheme],
  );

  const themeLabel = `${t('menu.theme')}: ${t(themeModeKey(mode, isUltra))}`;

  return (
    <div
      ref={rootRef}
      className={`ant-sidebar${pinned ? ' sidebar-pinned' : ''}`}
      style={railStyle}
      onMouseEnter={() => updateHovered(true)}
      onMouseLeave={() => updateHovered(false)}
    >
      <Layout.Sider
        theme={currentTheme}
        width={SIDER_WIDTH}
        collapsedWidth={RAIL_WIDTH}
        collapsed={railCollapsed}
      >
        <div className={`sider-brand${railCollapsed ? ' sider-brand-collapsed' : ''}`}>
          <div className="brand-block">
            <span className="brand-text">{railCollapsed ? collapsedBrand : brandName}</span>
          </div>
          {!railCollapsed && (
            <div className="brand-actions">
              <button
                type="button"
                className="sidebar-pin"
                aria-label={t('menu.pinSidebar')}
                aria-pressed={pinned}
                title={t(pinned ? 'menu.unpinSidebar' : 'menu.pinSidebar')}
                onClick={togglePinned}
              >
                {pinned ? <PushpinFilled aria-hidden /> : <PushpinOutlined aria-hidden />}
              </button>
              <DocsButton ariaLabel={t('menu.docs') || 'Documentation'} />
              <DonateButton ariaLabel={t('menu.donate') || 'Donate'} />
              <ThemeCycleButton
                id="theme-cycle"
                mode={mode}
                isDark={isDark}
                isUltra={isUltra}
                onCycle={() => cycleTheme('theme-cycle')}
                ariaLabel={themeLabel}
              />
            </div>
          )}
        </div>
        <Tooltip
          title={
            railCollapsed ? t('commandPalette.title') || 'Command Palette (Ctrl + K)' : undefined
          }
          placement="right"
        >
          <button
            type="button"
            className={`sidebar-command-trigger${railCollapsed ? ' collapsed' : ''}`}
            onClick={openCommandPalette}
            aria-label={t('commandPalette.title') || 'Command Palette (Ctrl + K)'}
          >
            <span className="sidebar-command-left">
              <SearchOutlined aria-hidden className="sidebar-command-icon" />
              <span className="sidebar-command-text">
                {t('commandPalette.search') || 'Search...'}
              </span>
            </span>
            <span className="sidebar-command-kbd">
              <span className="kbd-cmd">{SHORTCUT_MODIFIER}</span>
              <span className="kbd-key">K</span>
            </span>
          </button>
        </Tooltip>
        <Menu
          theme={currentTheme}
          mode="inline"
          selectedKeys={[selectedKey]}
          openKeys={railCollapsed ? undefined : openKeys}
          onOpenChange={(keys) => {
            if (!railCollapsed) setOpenKeys(keys as string[]);
          }}
          className="sider-nav"
          items={toMenuItems(navItems)}
          onClick={onMenuClick}
        />
        <Menu
          theme={currentTheme}
          mode="inline"
          selectedKeys={[selectedKey]}
          className="sider-utility"
          items={toMenuItems(utilItems)}
          onClick={onMenuClick}
        />
        <div className="sider-footer">
          {!railCollapsed && (
            <div className="developer-footer">
              <span>{getDeveloperByText(i18n.language || 'en-US')} </span>
              <a href="https://t.me/mDaltoon" target="_blank" rel="noopener noreferrer">
                mDaltoon
              </a>
            </div>
          )}
          <VersionBadge version={panelVersion} collapsed={railCollapsed} />
        </div>
      </Layout.Sider>

      <Drawer
        placement="left"
        closable={false}
        open={drawerOpen}
        aria-label={t('commandPalette.navigation')}
        focusable={{ focusTriggerAfterClose: false }}
        afterOpenChange={afterDrawerChange}
        rootClassName={`pasarguard-drawer ${currentTheme}`}
        size="min(84vw, 320px)"
        styles={{
          wrapper: { padding: 0 },
          body: {
            padding: 0,
            display: 'flex',
            flexDirection: 'column',
            height: '100%',
            background: isDark ? '#0d0f14' : '#ffffff',
          },
          header: { display: 'none' },
        }}
        onClose={dismissDrawer}
      >
        <div className="drawer-header">
          <div className="brand-block">
            <span className="drawer-brand">{brandName}</span>
          </div>
          <div className="drawer-header-actions">
            <DocsButton ariaLabel={t('menu.docs') || 'Documentation'} />
            <DonateButton ariaLabel={t('menu.donate') || 'Donate'} />
            <ThemeCycleButton
              id="theme-cycle-drawer"
              mode={mode}
              isDark={isDark}
              isUltra={isUltra}
              onCycle={() => cycleTheme('theme-cycle-drawer')}
              ariaLabel={themeLabel}
            />
            <button
              ref={drawerCloseRef}
              className="drawer-close"
              type="button"
              aria-label={t('close')}
              onClick={dismissDrawer}
            >
              <CloseOutlined aria-hidden />
            </button>
          </div>
        </div>
        <button
          type="button"
          className="sidebar-command-trigger"
          onClick={() => {
            setDrawerOpen(false);
            openCommandPalette();
          }}
          aria-label={t('commandPalette.title') || 'Command Palette (Ctrl + K)'}
        >
          <span className="sidebar-command-left">
            <SearchOutlined aria-hidden className="sidebar-command-icon" />
            <span className="sidebar-command-text">
              {t('commandPalette.search') || 'Search...'}
            </span>
          </span>
          <span className="sidebar-command-kbd">
            <span className="kbd-cmd">{SHORTCUT_MODIFIER}</span>
            <span className="kbd-key">K</span>
          </span>
        </button>
        <div className="drawer-menu-container">
          <Menu
            theme={currentTheme}
            mode="inline"
            selectedKeys={[selectedKey]}
            openKeys={openKeys}
            onOpenChange={(keys) => setOpenKeys(keys as string[])}
            className="drawer-menu drawer-nav"
            items={toMenuItems(navItems)}
            onClick={(info) => {
              onMenuClick(info);
              setDrawerOpen(false);
            }}
          />
          <Menu
            theme={currentTheme}
            mode="inline"
            selectedKeys={[selectedKey]}
            className="drawer-menu drawer-utility"
            items={toMenuItems(utilItems)}
            onClick={(info) => {
              onMenuClick(info);
              setDrawerOpen(false);
            }}
          />
        </div>
        <div className="drawer-footer">
          <div className="developer-footer">
            <span>{getDeveloperByText(i18n.language || 'en-US')} </span>
            <a href="https://t.me/mDaltoon" target="_blank" rel="noopener noreferrer">
              mDaltoon
            </a>
          </div>
          <VersionBadge version={panelVersion} />
        </div>
      </Drawer>

      {!drawerOpen && (
        <button
          ref={drawerTriggerRef}
          className="drawer-handle"
          type="button"
          aria-label={t('menu.openMenu') || 'Menu'}
          onClick={() => setDrawerOpen(true)}
        >
          <MenuOutlined aria-hidden />
        </button>
      )}
    </div>
  );
}
