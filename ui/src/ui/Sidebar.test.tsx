/**
 * Sidebar device name (#195): the operator's name for this Seed sits under the
 * product name in both bars, and nothing takes its place when none is set.
 */
import { render, renderHook, screen } from '@testing-library/react';
import { Server } from 'lucide-react';
import { afterEach, describe, expect, it } from 'vitest';

import { useNavGroups } from '../navGroups';
import { type SidebarFooterConfig, SidebarLayout } from './Sidebar';

const groups = [{ id: 'g', label: 'g', items: [{ path: '/', label: 'x', icon: Server }] }];
const footer: SidebarFooterConfig = {
  help: { label: 'Help', onClick: () => undefined },
  settings: { label: 'Settings', onClick: () => undefined },
  theme: { label: 'Theme', onClick: () => undefined, isDark: true },
};

describe('SidebarLayout footer', () => {
  it('renders the shared rail footer with its fixed test ids', () => {
    render(
      <SidebarLayout
        groups={groups}
        footer={{ ...footer, signOut: { label: 'Sign out', onClick: () => undefined } }}
      >
        <div />
      </SidebarLayout>,
    );

    for (const id of ['rail-footer', 'rail-help', 'rail-settings', 'rail-theme', 'rail-sign-out']) {
      expect(screen.getByTestId(id)).toBeInTheDocument();
    }
    expect(screen.getByTestId('rail-mark')).toBeInTheDocument();
  });
});

describe('SidebarLayout device name', () => {
  afterEach(() => {
    localStorage.clear();
  });

  it('shows the name in the rail and the phone top bar', () => {
    render(
      <SidebarLayout groups={groups} footer={footer} deviceName="seed-idf-3b">
        <div />
      </SidebarLayout>,
    );

    expect(screen.getByTestId('rail-device-name')).toHaveTextContent('seed-idf-3b');
    expect(screen.getByTestId('topbar-device-name')).toHaveTextContent('seed-idf-3b');
  });

  it('shows no name line when none is set', () => {
    render(
      <SidebarLayout groups={groups} footer={footer} deviceName="">
        <div />
      </SidebarLayout>,
    );

    expect(screen.queryByTestId('rail-device-name')).not.toBeInTheDocument();
    expect(screen.queryByTestId('topbar-device-name')).not.toBeInTheDocument();
  });

  it('leaves the collapsed rail to the mark alone', () => {
    localStorage.setItem('msn-rail-collapsed', 'true');
    render(
      <SidebarLayout groups={groups} footer={footer} deviceName="seed-idf-3b">
        <div />
      </SidebarLayout>,
    );

    expect(screen.queryByTestId('rail-device-name')).not.toBeInTheDocument();
    expect(screen.getByTestId('topbar-device-name')).toHaveTextContent('seed-idf-3b');
  });
});

// The rail as the owner approved it on 2026-11-30, rendered rather than read
// from the data. Reports and Logs are one item each and go without a heading;
// for System that replaces the 2026-11-30 choice (one rule in every product).
// Logs keeps its place, last above the footer, set off by a line.
describe('SidebarLayout with the approved rail', () => {
  it('lists the headings and the routes in order', () => {
    const { result } = renderHook(() => useNavGroups());
    render(
      <SidebarLayout groups={result.current} footer={footer}>
        <div />
      </SidebarLayout>,
    );

    expect(
      screen.getAllByTestId('nav-group-heading').map((heading) => heading.textContent),
    ).toEqual(['Overview', 'This device', 'Tests', 'Devices', 'Network monitoring']);
    expect(screen.getAllByTestId(/^nav-item-/).map((item) => item.textContent)).toEqual([
      'Dashboard',
      'Alerts',
      'Link',
      'Connectivity',
      'Wi-Fi',
      'AutoTest',
      'Discover & Trace',
      'Performance',
      'Security',
      'Devices',
      'Device configs',
      'Windows inventory',
      'Hardware lifecycle',
      'Topology',
      'Interfaces',
      'Flows',
      'IP SLA',
      'IP address usage',
      'Reports',
      'Logs',
    ]);
  });
});
