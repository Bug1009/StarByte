import { configureStore, createListenerMiddleware } from '@reduxjs/toolkit';
import authReducer, { login, logout, setToken } from './slices/authSlice';
import userReducer from './slices/userSlice';
import appReducer from './slices/appSlice';
import notificationReducer from './slices/notificationSlice';
import workflowReducer from './slices/workflowSlice';
import { setToken as saveToken, removeToken } from '@/utils/storage';

// 凭据持久化属于副作用，放在 listener 中而不是 reducer 内。
export const authStorageListener = createListenerMiddleware();
authStorageListener.startListening({
  actionCreator: login.fulfilled,
  effect: (action) => saveToken(action.payload.access_token),
});
authStorageListener.startListening({
  actionCreator: setToken,
  effect: (action) => saveToken(action.payload.accessToken),
});
authStorageListener.startListening({
  actionCreator: logout,
  effect: () => removeToken(),
});

export const store = configureStore({
  reducer: {
    auth: authReducer,
    user: userReducer,
    app: appReducer,
    notification: notificationReducer,
    workflow: workflowReducer,
  },
  middleware: (getDefaultMiddleware) =>
    getDefaultMiddleware().prepend(authStorageListener.middleware),
  devTools: process.env.NODE_ENV !== 'production',
});

export type RootState = ReturnType<typeof store.getState>;
export type AppDispatch = typeof store.dispatch;
