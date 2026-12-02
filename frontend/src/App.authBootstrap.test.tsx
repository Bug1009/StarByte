import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { Provider } from 'react-redux';
import { configureStore } from '@reduxjs/toolkit';

import authReducer from '@/store/slices/authSlice';
import { removeToken } from '@/utils/storage';

vi.mock('@/api/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/request')>();
  return { ...actual, refreshAccessToken: vi.fn() };
});

import { refreshAccessToken } from '@/api/request';
import { AuthBootstrap } from './App';

const refreshMock = vi.mocked(refreshAccessToken);

describe('AuthBootstrap', () => {
  beforeEach(() => {
    refreshMock.mockReset();
    removeToken();
  });

  it('静默刷新成功后同步 Redux 登录态', async () => {
    refreshMock.mockResolvedValue('new-token');
    const store = configureStore({ reducer: { auth: authReducer } });

    render(
      <Provider store={store}>
        <AuthBootstrap>
          <div>app-ready</div>
        </AuthBootstrap>
      </Provider>,
    );

    await waitFor(() => expect(screen.getByText('app-ready')).toBeInTheDocument());
    expect(store.getState().auth.isAuthenticated).toBe(true);
    expect(store.getState().auth.token).toBe('new-token');
  });

  it('刷新失败时保持未登录但仍渲染应用', async () => {
    refreshMock.mockRejectedValue(new Error('no cookie'));
    const store = configureStore({ reducer: { auth: authReducer } });

    render(
      <Provider store={store}>
        <AuthBootstrap>
          <div>app-ready</div>
        </AuthBootstrap>
      </Provider>,
    );

    await waitFor(() => expect(screen.getByText('app-ready')).toBeInTheDocument());
    expect(store.getState().auth.isAuthenticated).toBe(false);
  });
});
