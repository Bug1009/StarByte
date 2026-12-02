import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import FeaturePage from './FeaturePage';
import '@/i18n';
import * as api from '@/api/feature';
import { usePermissions } from '@/hooks/usePermission';

vi.mock('@/api/feature', () => ({
  createFeature: vi.fn(),
  evaluateFeature: vi.fn(),
  getFeatureAnalytics: vi.fn(),
  listFeatureAudits: vi.fn(),
  listFeatures: vi.fn(),
  rollbackFeature: vi.fn(),
  toggleFeature: vi.fn(),
  updateFeature: vi.fn(),
}));
vi.mock('@/hooks/usePermission', () => ({ usePermissions: vi.fn() }));

const flag = {
  id: 'f1',
  flag_key: 'new_ui',
  name: 'New UI',
  flag_type: 'boolean',
  enabled: true,
  effective_enabled: true,
} as api.FeatureFlag;

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(usePermissions).mockReturnValue([true, true, true]);
  vi.mocked(api.listFeatures).mockResolvedValue({ list: [flag], total: 1 });
  vi.mocked(api.listFeatureAudits).mockResolvedValue({ list: [], total: 0 });
});

afterEach(cleanup);

it('连点时只提交一次开关请求', async () => {
  let resolveToggle: (value: unknown) => void = () => undefined;
  vi.mocked(api.toggleFeature).mockImplementation(
    () =>
      new Promise((resolve) => {
        resolveToggle = resolve;
      }),
  );

  render(<FeaturePage />);
  await screen.findByText('new_ui');

  const sw = screen.getByRole('switch');
  fireEvent.click(sw);
  fireEvent.click(sw);

  expect(api.toggleFeature).toHaveBeenCalledTimes(1);

  await act(async () => {
    resolveToggle(undefined);
  });
  await waitFor(() => expect(api.toggleFeature).toHaveBeenCalledTimes(1));
});

it('失败时保持原状态并恢复可点击', async () => {
  vi.mocked(api.toggleFeature).mockRejectedValue(new Error('toggle failed'));

  render(<FeaturePage />);
  await screen.findByText('new_ui');

  fireEvent.click(screen.getByRole('switch'));

  await waitFor(() => expect(api.toggleFeature).toHaveBeenCalledTimes(1));
  await waitFor(() => expect(screen.getByRole('switch')).toHaveAttribute('aria-checked', 'true'));
  expect(screen.getByRole('switch')).not.toBeDisabled();
});
