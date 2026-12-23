/**
 * Devices keeps its groups in a tab the URL remembers (2026-11-30): the tab is
 * `?tab=groups`, so a reload or a shared link lands on it, and Devices needs no
 * query at all. The bodies are stubbed; they have their own tests.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { DevicesPage } from './DevicesPage';

vi.mock('./PollingTargetsPage', () => ({
  PollingTargetsPage: () => <div data-testid="devices-body" />,
}));
vi.mock('./pollingTargets/VendorDevices', () => ({ VendorDevices: () => null }));
vi.mock('./DeviceGroupsPage', () => ({
  DeviceGroupsPage: () => <div data-testid="groups-body" />,
}));

const tab = (name: string): HTMLElement => screen.getByRole('tab', { name });

describe('DevicesPage tabs', () => {
  beforeEach(() => {
    window.history.replaceState({}, '', '/polling-targets');
  });

  it('opens on Devices with Groups beside it', () => {
    render(<DevicesPage />);

    expect(screen.getAllByRole('tab').map((entry) => entry.textContent)).toEqual([
      'Devices',
      'Groups',
    ]);
    expect(tab('Devices')).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByTestId('devices-body')).toBeVisible();
    expect(screen.queryByTestId('groups-body')).toBeNull();
  });

  it('writes the Groups tab to the URL and drops it again for Devices', async () => {
    const user = userEvent.setup();
    render(<DevicesPage />);

    await user.click(tab('Groups'));
    expect(window.location.pathname + window.location.search).toBe('/polling-targets?tab=groups');
    expect(screen.getByTestId('groups-body')).toBeVisible();

    await user.click(tab('Devices'));
    expect(window.location.pathname + window.location.search).toBe('/polling-targets');
    expect(screen.getByTestId('devices-body')).toBeVisible();
  });

  it('lands on Groups when the URL carries the tab, as after a reload', () => {
    window.history.replaceState({}, '', '/polling-targets?tab=groups');
    render(<DevicesPage />);

    expect(tab('Groups')).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByTestId('groups-body')).toBeVisible();
    expect(screen.queryByTestId('devices-body')).toBeNull();
  });
});
