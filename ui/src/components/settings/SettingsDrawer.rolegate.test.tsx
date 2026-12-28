/**
 * SettingsDrawer role-gating tests (#1254, #2467, owner decision 2026-09-04).
 *
 * The drawer used to hide every panel from a viewer behind one notice, on the
 * premise that its loader routes gate GET. They do not: `minRole` is applied
 * through `writeGated`, which passes GET for every role, and
 * `TestViewerCanReadEveryRoleGatedRoute` asserts that server-side. So a viewer
 * reads the whole drawer and every write control inside it is disabled — the
 * gating each section now carries itself.
 *
 * This renders the real SettingsDrawer, not a stand-in for its gate: the defect
 * this covers is a section reaching a viewer with a live control, which only
 * the real composition can show.
 */

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ProfileProvider } from '../../contexts/profileContext';
import { type CurrentUser, RoleProvider } from '../../contexts/RoleContext';
import { must } from '../../test/must';
import { SettingsDrawer } from './SettingsDrawer';

const mockGet = vi.fn<(path: string) => Promise<unknown>>();
vi.mock('../../api/client', () => ({
  api: {
    get: (path: string): Promise<unknown> => mockGet(path),
    post: (): Promise<unknown> => Promise.resolve({}),
    put: (): Promise<unknown> => Promise.resolve({}),
    patch: (): Promise<unknown> => Promise.resolve({}),
    delete: (): Promise<unknown> => Promise.resolve({}),
  },
}));
vi.mock('../../api', () => ({
  api: {
    get: (path: string): Promise<unknown> => mockGet(path),
    post: (): Promise<unknown> => Promise.resolve({}),
    put: (): Promise<unknown> => Promise.resolve({}),
    patch: (): Promise<unknown> => Promise.resolve({}),
    delete: (): Promise<unknown> => Promise.resolve({}),
  },
}));
vi.mock('../../contexts/LicenseContext', () => ({
  useLicense: (): { status: { features: string[] } } => ({
    status: { features: ['sso', 'multi_interface', 'multi_user', 'api_tokens'] },
  }),
}));

function asUser(role: CurrentUser['role']): void {
  mockGet.mockImplementation((path: string) => {
    if (path.includes('/users/me')) {
      return Promise.resolve({ username: 'u', role, isActive: true });
    }

    if (path.includes('/dhcp/rogue')) {
      return Promise.resolve({
        servers: [],
        enabled: false,
        knownServers: [],
        alertOnDetection: false,
        interface: 'eth0',
      });
    }
    return Promise.resolve({});
  });
}

function renderDrawer(onClose: () => void = (): void => undefined): void {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const node: ReactElement = (
    <QueryClientProvider client={queryClient}>
      <ProfileProvider>
        <RoleProvider isAuthenticated={true}>
          <SettingsDrawer
            currentInterface="eth0"
            onManageProfiles={() => undefined}
            isOpen={true}
            onClose={onClose}
            version="1.0.0"
          />
        </RoleProvider>
      </ProfileProvider>
    </QueryClientProvider>
  );
  render(node);
}

beforeEach(() => {
  mockGet.mockReset();
});
afterEach(() => {
  vi.clearAllMocks();
});

/**
 * Every section the drawer mounts for a viewer. The guest-network audit, once
 * gated, is in the list with the rest, because a gate coming back in another
 * shape would drop it silently. Single sign-on is admin-only (§33) and is not.
 */
const VIEWER_SECTIONS = [
  'Link',
  'Cable Test',
  'Network',
  'DNS',
  'Health Checks',
  'Performance',
  'Discovery',
  'Vulnerability Scanning',
  'Thresholds',
  'Appearance',
  'API Tokens',
  'Guest Network Audit',
  'Network Interfaces',
  'Configuration Backups',
  'Profiles',
];

/** Every tab's section headers, gathered by visiting each tab in turn. */
function sectionHeaders(): string[] {
  const headers: string[] = [];
  for (const tab of screen.getAllByRole('tab')) {
    fireEvent.click(tab);
    for (const el of document.querySelectorAll('button')) {
      // A read-only section's header holds its title and its note, each in a span.
      for (const part of el.querySelectorAll('h3, h4, span')) {
        headers.push((part.textContent ?? '').trim());
      }
    }
  }

  return headers;
}

describe('SettingsDrawer — viewer gating', () => {
  it('gives a viewer every panel, not a notice in place of them', async () => {
    asUser('viewer');
    renderDrawer();

    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'Network & Discovery' })).toBeInTheDocument();
    });

    expect(screen.queryByTestId('settings-viewer-notice')).not.toBeInTheDocument();
    const headers = sectionHeaders();
    for (const name of VIEWER_SECTIONS) {
      expect(headers).toContain(name);
    }
  });

  it('marks the sections a viewer cannot change read-only', async () => {
    asUser('viewer');
    renderDrawer();

    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'Network & Discovery' })).toBeInTheDocument();
    });

    // The all-write sections carry the badge on the header itself; the ones
    // with a read of their own gate per control and are covered by
    // sections/settings-sections.rolegate.test.tsx.
    sectionHeaders();
    fireEvent.click(screen.getByRole('tab', { name: 'Network & Discovery' }));
    expect(screen.getAllByText(/read-only/i).length).toBeGreaterThan(0);
  });

  it("keeps a viewer's discovery controls disabled and the reason reachable", async () => {
    asUser('viewer');
    const onClose = vi.fn();
    renderDrawer(onClose);
    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'Network & Discovery' })).toBeInTheDocument();
    });
    fireEvent.click(screen.getByRole('tab', { name: 'Network & Discovery' }));
    const section = screen.getByTestId('discovery-settings-section');
    fireEvent.click(must(within(section).getAllByRole('button')[0], 'section header'));

    const fieldset = must(section.querySelector('fieldset[disabled]'), 'disabled fieldset');
    const reason = must(fieldset.querySelector<HTMLElement>('legend button'), 'reason button');
    reason.focus();
    expect(reason).toHaveAccessibleDescription(/read.only|viewer/i);
    expect(must(fieldset.querySelector('input, [role="switch"]'), 'control')).toBeDisabled();

    // Escape dismisses the reason's bubble, not the drawer behind it.
    await userEvent.keyboard('{Escape}');
    expect(onClose).not.toHaveBeenCalled();
  });

  it('keeps user management out of a viewer drawer', async () => {
    asUser('viewer');
    renderDrawer();

    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'Network & Discovery' })).toBeInTheDocument();
    });

    expect(sectionHeaders()).not.toContain('User Management');
  });

  it.each(['viewer', 'operator'] as const)('tells an %s who may read the log', async (role) => {
    asUser(role);
    renderDrawer();
    fireEvent.click(await screen.findByRole('tab', { name: 'About' }));

    expect(await screen.findByTestId('settings-logs-admin-only')).toHaveTextContent(
      'Only an administrator can read the service log.',
    );
    expect(screen.queryByTestId('settings-logs-view')).not.toBeInTheDocument();
  });

  it('offers an administrator the log', async () => {
    asUser('admin');
    renderDrawer();
    fireEvent.click(await screen.findByRole('tab', { name: 'About' }));

    expect(await screen.findByTestId('settings-logs-view')).toBeEnabled();
    expect(screen.queryByTestId('settings-logs-admin-only')).not.toBeInTheDocument();
  });

  it('gives an operator the same sections with no read-only marking', async () => {
    asUser('operator');
    renderDrawer();

    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'Network & Discovery' })).toBeInTheDocument();
    });

    const headers = sectionHeaders();
    for (const name of VIEWER_SECTIONS) {
      expect(headers).toContain(name);
    }
    for (const tab of screen.getAllByRole('tab')) {
      fireEvent.click(tab);
      expect(screen.queryByText(/read-only/i)).not.toBeInTheDocument();
    }
  });
});

// The owner-approved tab set (2026-11-30): Network and Discovery are one tab,
// Profiles is a section of General, Alerts is named for what it configures
// (delivery, not the feed), Access is Account, and About is last.
describe('SettingsDrawer — tab layout', () => {
  it('lists the tabs in the approved order', async () => {
    asUser('operator');
    renderDrawer();

    await waitFor(() => {
      expect(screen.getByRole('tab', { name: 'General' })).toBeInTheDocument();
    });
    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual([
      'General',
      'Network & Discovery',
      'Tests',
      'Alert delivery',
      'Account',
      'About',
    ]);
  });

  it('keeps Profiles on General, Discovery with Network and email on Alert delivery', async () => {
    asUser('operator');
    renderDrawer();

    await waitFor(() => {
      expect(screen.getByTestId('profiles-settings-section')).toBeInTheDocument();
    });
    fireEvent.click(screen.getByRole('tab', { name: 'Network & Discovery' }));
    expect(screen.getByTestId('discovery-settings-section')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('tab', { name: 'Alert delivery' }));
    expect(screen.getByTestId('alert-email-section')).toBeInTheDocument();
  });
});
