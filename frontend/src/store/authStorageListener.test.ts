import { describe, it, expect, beforeEach } from 'vitest';
import { configureStore } from '@reduxjs/toolkit';

import authReducer, { login, logout, setToken } from './slices/authSlice';
import { authStorageListener } from './index';
import { getToken, removeToken } from '@/utils/storage';
import type { LoginRequest, LoginResponse } from '@/types/api';

function makeStore() {
  return configureStore({
    reducer: { auth: authReducer },
    middleware: (getDefaultMiddleware) => getDefaultMiddleware().prepend(authStorageListener.middleware),
  });
}

describe('authStorageListener', () => {
  beforeEach(() => {
    removeToken();
  });

  it('setToken 时写入内存凭据', () => {
    const store = makeStore();
    store.dispatch(setToken({ accessToken: 'token-a' }));
    expect(getToken()).toBe('token-a');
  });

  it('登录成功后写入凭据', () => {
    const store = makeStore();
    store.dispatch(
      login.fulfilled(
        { access_token: 'token-login' } as unknown as LoginResponse,
        'req-1',
        {} as LoginRequest,
      ),
    );
    expect(getToken()).toBe('token-login');
  });

  it('退出登录时清理凭据与用户缓存', () => {
    const store = makeStore();
    store.dispatch(setToken({ accessToken: 'token-b' }));
    localStorage.setItem('starbyte_user_info', '{"id":"1"}');

    store.dispatch(logout());

    expect(getToken()).toBe('');
    expect(localStorage.getItem('starbyte_user_info')).toBeNull();
    expect(store.getState().auth.isAuthenticated).toBe(false);
  });
});
