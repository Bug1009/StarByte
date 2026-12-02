import { beforeEach, describe, expect, it, vi } from 'vitest';
import { configureStore } from '@reduxjs/toolkit';

import reducer, { fetchUnreadCount, markAllNotificationsAsRead } from './notificationSlice';
import * as api from '@/api/notification';

vi.mock('@/api/notification', () => ({
  getUnreadCount: vi.fn(),
  getNotificationList: vi.fn(),
  markAsRead: vi.fn(),
  markAllAsRead: vi.fn(),
  deleteNotification: vi.fn(),
}));

function makeStore() {
  return configureStore({ reducer: { notification: reducer } });
}

describe('notification 失败分支', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('未读数量拉取失败时保留旧值并记录错误', async () => {
    const store = makeStore();
    vi.mocked(api.getUnreadCount).mockResolvedValueOnce({ count: 5 });
    await store.dispatch(fetchUnreadCount());

    vi.mocked(api.getUnreadCount).mockRejectedValueOnce(new Error('count down'));
    await store.dispatch(fetchUnreadCount());

    const state = store.getState().notification;
    expect(state.unreadCount).toBe(5);
    expect(state.error).toBe('count down');
  });

  it('全部已读失败时回读真实未读数并记录错误', async () => {
    const store = makeStore();
    vi.mocked(api.markAllAsRead).mockRejectedValueOnce(new Error('mark all failed'));
    vi.mocked(api.getUnreadCount).mockResolvedValue({ count: 7 });

    await store.dispatch(markAllNotificationsAsRead());

    await vi.waitFor(() => expect(store.getState().notification.unreadCount).toBe(7));
    expect(api.getUnreadCount).toHaveBeenCalled();
    expect(store.getState().notification.error).toBe('mark all failed');
  });
});
