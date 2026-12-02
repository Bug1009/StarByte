import React, { useEffect, useState } from 'react';
import { useRoutes } from 'react-router-dom';
import { useDispatch } from 'react-redux';
import { ConfigProvider, Spin, theme as antdTheme } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import enUS from 'antd/locale/en_US';
import ruRU from 'antd/locale/ru_RU';

import routes from './router/routes';
import lightTheme, { darkComponents, darkTokens } from './styles/theme';
import { ErrorBoundary } from './components';
import { ThemeLangProvider, useThemeLang } from './theme/ThemeLangContext';
import MotionRoot from './motion/MotionRoot';
import { getToken } from './utils/storage';
import { refreshAccessToken } from './api/request';
import { setToken } from './store/slices/authSlice';
import type { AppDispatch } from './store';

/**
 * 启动引导：access token 只在内存中，刷新页面后需要先用 HttpOnly Cookie
 * 静默换新一次，再渲染路由，避免被守卫误判为未登录。
 */
export const AuthBootstrap: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const dispatch = useDispatch<AppDispatch>();
  const [ready, setReady] = useState(() => Boolean(getToken()));

  useEffect(() => {
    if (ready) return;
    refreshAccessToken()
      .then((accessToken) => {
        // 同步 Redux 登录态，避免刷新后 isAuthenticated 仍为 false 导致通知等逻辑不启动
        dispatch(setToken({ accessToken }));
      })
      .catch(() => undefined)
      .finally(() => setReady(true));
  }, [dispatch, ready]);

  if (!ready) {
    return (
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          height: '100vh',
          background: 'var(--sb-bg)',
        }}
      >
        <Spin size="large" />
      </div>
    );
  }

  return <>{children}</>;
};

const ThemedApp: React.FC = () => {
  const element = useRoutes(routes);
  const { resolved, lang } = useThemeLang();
  const locale = lang === 'ru-RU' ? ruRU : lang === 'en-US' ? enUS : zhCN;
  const algorithm = resolved === 'dark' ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm;
  const isDark = resolved === 'dark';

  return (
    <ConfigProvider
      locale={locale}
      theme={{
        algorithm,
        token: isDark ? darkTokens : lightTheme.token,
        components: isDark ? darkComponents : lightTheme.components,
      }}
    >
      <ErrorBoundary>{element}</ErrorBoundary>
    </ConfigProvider>
  );
};

const App: React.FC = () => (
  <ThemeLangProvider>
    <AuthBootstrap>
      <MotionRoot>
        <ThemedApp />
      </MotionRoot>
    </AuthBootstrap>
  </ThemeLangProvider>
);

export default App;
