import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Button,
  ConfigProvider,
  Form,
  Input,
  Layout,
  Menu,
  Popover,
  Space,
  Spin,
  message,
} from 'antd';
import {
  ArrowLeftOutlined,
  ArrowRightOutlined,
  DesktopOutlined,
  KeyOutlined,
  LeftOutlined,
  LockOutlined,
  MoonFilled,
  MoonOutlined,
  RightOutlined,
  SafetyOutlined,
  SunOutlined,
  TranslationOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { FormProvider, useForm } from 'react-hook-form';

import { HttpUtil, LanguageManager } from '@/utils';
import { FormField, rhfZodValidate } from '@/components/form/rhf';
import { setMessageInstance } from '@/utils/messageBus';
import { pauseAnimationsUntilLeave, themeModeKey, useTheme } from '@/hooks/useTheme';
import { LoginFormSchema, TwoFactorCodeSchema, type LoginFormValues } from '@/schemas/login';
import './LoginPage.css';

const HEADLINE_INTERVAL_MS = 2000;

type LoginForm = LoginFormValues;
type PortalView = 'choose' | 'owner' | 'reseller';

const basePath = window.X_UI_BASE_PATH || '/';
const loadedInResellerContext = Boolean(window.X_UI_IS_RESELLER);

function computeRootBase(rawBase: string): string {
  const clean = rawBase.endsWith('/') ? rawBase : `${rawBase}/`;
  const lower = clean.toLowerCase();
  if (lower.endsWith('/portal/')) {
    return clean.slice(0, -'portal/'.length) || '/';
  }
  const resellerWebPath = window.X_UI_RESELLER_WEB_PATH;
  if (resellerWebPath) {
    const slug = `/${resellerWebPath.toLowerCase()}/`;
    const idx = lower.indexOf(slug);
    if (idx >= 0) {
      return `${clean.slice(0, idx)}/` || '/';
    }
  }
  return clean;
}

const rootBase = computeRootBase(basePath);

function isPortalPathname(pathname: string): boolean {
  const path = pathname.toLowerCase();
  return path.endsWith('/portal') || path.endsWith('/portal/') || path.includes('/portal/');
}

function detectInitialPortalView(): PortalView {
  if (isPortalPathname(window.location.pathname) || loadedInResellerContext) {
    return 'reseller';
  }
  return 'choose';
}

export default function LoginPage() {
  const { t, i18n } = useTranslation();
  const { mode, isDark, isUltra, cycleTheme: advanceTheme, antdThemeConfig } = useTheme();
  const [messageApi, messageContextHolder] = message.useMessage();

  const isFa = useMemo(() => i18n.language?.startsWith('fa'), [i18n.language]);
  const isRtl = useMemo(() => {
    const dir = typeof document !== 'undefined' ? document.documentElement.dir : '';
    return dir === 'rtl' || Boolean(i18n.language?.startsWith('fa')) || Boolean(i18n.language?.startsWith('ar'));
  }, [i18n.language]);

  const [portalView, setPortalView] = useState<PortalView>(detectInitialPortalView);
  const isResellerPortal = portalView === 'reseller';

  const selectPortalView = useCallback((next: PortalView) => {
    if (next === 'owner') {
      localStorage.removeItem('daltoon_current_admin');
      sessionStorage.removeItem('daltoon_is_reseller');
      sessionStorage.removeItem('daltoon_reseller_webpath');
      localStorage.removeItem('daltoon_reseller_webpath');
      if (loadedInResellerContext) {
        window.location.href = rootBase;
        return;
      }
      if (window.location.pathname !== rootBase) {
        window.history.replaceState({ portalView: 'owner' }, '', rootBase);
      }
      setPortalView('owner');
      return;
    }

    if (next === 'reseller') {
      const targetPath = `${rootBase}portal`;
      if (window.location.pathname !== targetPath) {
        window.history.pushState({ portalView: 'reseller' }, '', targetPath);
      }
      setPortalView('reseller');
      return;
    }

    if (loadedInResellerContext) {
      window.location.href = rootBase;
      return;
    }
    if (window.location.pathname !== rootBase) {
      window.history.replaceState({ portalView: 'choose' }, '', rootBase);
    }
    setPortalView('choose');
  }, []);

  useEffect(() => {
    const onPopState = () => {
      if (loadedInResellerContext && !isPortalPathname(window.location.pathname)) {
        window.location.href = rootBase;
        return;
      }
      if (isPortalPathname(window.location.pathname)) {
        setPortalView('reseller');
      } else {
        setPortalView('choose');
      }
    };
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, []);

  useEffect(() => {
    setMessageInstance(messageApi);
  }, [messageApi]);

  const [fetched, setFetched] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [twoFactorEnable, setTwoFactorEnable] = useState(false);
  const [headlineIndex, setHeadlineIndex] = useState(0);
  const methods = useForm<LoginForm>({
    defaultValues: { username: '', password: '', twoFactorCode: '' },
  });
  const [lang, setLang] = useState<string>(() => LanguageManager.getLanguage());

  const headlineWords = useMemo(
    () => [t('pages.login.hello'), t('pages.login.title')],
    [t],
  );

  useEffect(() => {
    const timer = window.setInterval(() => {
      setHeadlineIndex((i) => (i + 1) % headlineWords.length);
    }, HEADLINE_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [headlineWords.length]);

  useEffect(() => {
    methods.reset({ username: '', password: '', twoFactorCode: '' });
  }, [portalView, methods]);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const msg = await HttpUtil.post('/getTwoFactorEnable');
        if (cancelled) return;
        if (msg.success) setTwoFactorEnable(!!msg.obj);
      } catch {
        // ignore network errors during initial fetch
      } finally {
        if (!cancelled) setFetched(true);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const onSubmit = useCallback(
    async (values: LoginForm) => {
      setSubmitting(true);
      try {
        const username = values.username.trim();
        const payload = isResellerPortal
          ? {
              username,
              password: values.password,
              isResellerPortal: true,
              portalWebPath: 'portal',
            }
          : {
              ...values,
              username,
              isResellerPortal: false,
            };
        const msg = await HttpUtil.post('/login', payload);
        if (msg.success) {
          const obj = msg.obj as {
            isReseller?: boolean;
            username?: string;
            remark?: string;
          } | null;
          if (obj?.isReseller) {
            localStorage.setItem(
              'daltoon_current_admin',
              JSON.stringify({
                username: obj.username,
                remark: obj.remark,
                webPath: 'portal',
              }),
            );
            window.location.href = `${rootBase}portal/panel/`;
          } else {
            localStorage.removeItem('daltoon_current_admin');
            window.location.href = `${rootBase}panel/`;
          }
        }
      } finally {
        setSubmitting(false);
      }
    },
    [isResellerPortal],
  );

  const onLangChange = useCallback((next: string) => {
    setLang(next);
    LanguageManager.setLanguage(next);
  }, []);

  const cycleTheme = useCallback(() => {
    pauseAnimationsUntilLeave('login-theme-cycle');
    advanceTheme();
  }, [advanceTheme]);

  const pageClass = useMemo(() => {
    const classes = ['login-app'];
    if (isDark) classes.push('is-dark');
    if (isUltra) classes.push('is-ultra');
    return classes.join(' ');
  }, [isDark, isUltra]);

  const langMenuItems = useMemo(
    () =>
      (LanguageManager.supportedLanguages as { value: string; name: string; icon: string }[]).map(
        (l) => ({
          key: l.value,
          label: (
            <Space size={8}>
              <span aria-hidden="true">{l.icon}</span>
              <span>{l.name}</span>
            </Space>
          ),
        }),
      ),
    [],
  );

  const themeIcon =
    mode === 'system' ? (
      <DesktopOutlined aria-hidden />
    ) : !isDark ? (
      <SunOutlined aria-hidden />
    ) : !isUltra ? (
      <MoonOutlined aria-hidden />
    ) : (
      <MoonFilled aria-hidden />
    );
  const themeLabel = `${t('menu.theme')}: ${t(themeModeKey(mode, isUltra))}`;
  const BackIcon = isRtl ? ArrowRightOutlined : ArrowLeftOutlined;
  const ChoiceChevron = isRtl ? LeftOutlined : RightOutlined;

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContextHolder}
      <Layout className={pageClass}>
        <Layout.Content className="login-content">
          <div className="login-toolbar">
            <Button
              id="login-theme-cycle"
              shape="circle"
              size="large"
              className="toolbar-btn"
              aria-label={themeLabel}
              title={themeLabel}
              icon={themeIcon}
              onClick={cycleTheme}
            />
            <Popover
              rootClassName={isDark ? 'dark' : 'light'}
              placement="bottomRight"
              trigger="click"
              styles={{ content: { padding: 4 } }}
              content={
                <Menu
                  mode="vertical"
                  selectable
                  selectedKeys={[lang]}
                  items={langMenuItems}
                  onClick={({ key }) => onLangChange(key)}
                  style={{ border: 'none', minWidth: 160 }}
                />
              }
            >
              <Button
                shape="circle"
                size="large"
                className="toolbar-btn"
                aria-label={t('pages.settings.language')}
                icon={<TranslationOutlined aria-hidden />}
              />
            </Popover>
          </div>

          <div className="login-wrapper">
            {!fetched ? (
              <div className="login-loading">
                <Spin size="large" />
              </div>
            ) : portalView === 'choose' ? (
              <div className="login-card login-chooser-card">
                <div className="brand">
                  <span className="brand-name">Daltoon-UI</span>
                  <span className="brand-accent" aria-hidden="true" />
                </div>
                <h2 className="chooser-title">
                  {isFa ? 'نوع ورود خود را انتخاب کنید' : 'Select your sign-in portal'}
                </h2>

                <div className="portal-choice-list">
                  <button
                    type="button"
                    className="portal-choice-card owner"
                    onClick={() => selectPortalView('owner')}
                  >
                    <span className="portal-choice-icon" aria-hidden="true">
                      <UserOutlined />
                    </span>
                    <span className="portal-choice-text">
                      <span className="portal-choice-label">
                        {isFa ? 'ورود به حساب مالک' : 'Owner Account'}
                      </span>
                      <span className="portal-choice-desc">
                        {isFa ? 'مدیریت کامل پنل اصلی' : 'Full access to the main panel'}
                      </span>
                    </span>
                    <span className="portal-choice-arrow" aria-hidden="true">
                      <ChoiceChevron />
                    </span>
                  </button>

                  <button
                    type="button"
                    className="portal-choice-card reseller"
                    onClick={() => selectPortalView('reseller')}
                  >
                    <span className="portal-choice-icon" aria-hidden="true">
                      <SafetyOutlined />
                    </span>
                    <span className="portal-choice-text">
                      <span className="portal-choice-label">
                        {isFa ? 'ورود به پورتال ادمین' : 'Admin Portal'}
                      </span>
                      <span className="portal-choice-desc">
                        {isFa ? 'ورود نماینده با نام کاربری و رمز عبور' : 'Sign in with your reseller account'}
                      </span>
                    </span>
                    <span className="portal-choice-arrow" aria-hidden="true">
                      <ChoiceChevron />
                    </span>
                  </button>
                </div>
              </div>
            ) : (
              <div className="login-card">
                <div className="login-back-row">
                  <button
                    type="button"
                    className="login-back-btn"
                    onClick={() => selectPortalView('choose')}
                  >
                    <BackIcon aria-hidden />
                    <span>{isFa ? 'بازگشت' : 'Back'}</span>
                  </button>
                </div>

                <div className="brand">
                  <span className="brand-name">Daltoon-UI</span>
                  <span className={`portal-tag${isResellerPortal ? ' reseller' : ''}`}>
                    {isResellerPortal ? (
                      <>
                        <SafetyOutlined aria-hidden />
                        <span>{isFa ? 'پورتال ادمین' : 'Admin Portal'}</span>
                      </>
                    ) : (
                      <>
                        <UserOutlined aria-hidden />
                        <span>{isFa ? 'حساب مالک' : 'Owner Account'}</span>
                      </>
                    )}
                  </span>
                  <span className="brand-accent" aria-hidden="true" />
                </div>
                <h2 className="welcome">
                  <b key={headlineIndex}>{headlineWords[headlineIndex]}</b>
                </h2>

                <FormProvider {...methods}>
                  <Form
                    layout="vertical"
                    className="login-form"
                    onFinish={methods.handleSubmit(onSubmit)}
                  >
                    <FormField
                      name="username"
                      label={t('username')}
                      rules={{ validate: rhfZodValidate(LoginFormSchema.shape.username) }}
                    >
                      <Input
                        prefix={<UserOutlined aria-hidden />}
                        autoComplete="username"
                        size="large"
                        placeholder={t('username')}
                        autoFocus
                      />
                    </FormField>

                    <FormField
                      name="password"
                      label={t('password')}
                      rules={{ validate: rhfZodValidate(LoginFormSchema.shape.password) }}
                    >
                      <Input.Password
                        prefix={<LockOutlined aria-hidden />}
                        autoComplete="current-password"
                        size="large"
                        placeholder={t('password')}
                      />
                    </FormField>

                    {!isResellerPortal && twoFactorEnable && (
                      <FormField
                        name="twoFactorCode"
                        label={t('twoFactorCode')}
                        rules={{ validate: rhfZodValidate(TwoFactorCodeSchema) }}
                      >
                        <Input
                          prefix={<KeyOutlined aria-hidden />}
                          autoComplete="one-time-code"
                          size="large"
                          placeholder={t('twoFactorCode')}
                        />
                      </FormField>
                    )}

                    <Form.Item className="submit-row">
                      <Button
                        type="primary"
                        htmlType="submit"
                        loading={submitting}
                        size="large"
                        block
                      >
                        {t('login')}
                      </Button>
                    </Form.Item>
                  </Form>
                </FormProvider>
              </div>
            )}
          </div>
        </Layout.Content>
      </Layout>
    </ConfigProvider>
  );
}
