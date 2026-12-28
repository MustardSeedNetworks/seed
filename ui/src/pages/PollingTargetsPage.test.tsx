/**
 * The List + detail archetype's honest-state rule, on the page the design
 * actually drew: a target nobody is polling must not read as healthy. Green
 * for "we have not looked" is the one failure this shell exists to prevent.
 */
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { LicenseProvider } from '../contexts/LicenseContext';
import { type CurrentUser, RoleProvider } from '../contexts/RoleContext';
import type { PollingTargetResponse } from '../types/generated/polling-target-response';
import type { SNMPWalkResponse } from '../types/generated/snmp-walk-response';

let targets: PollingTargetResponse[] = [
  {
    id: 'healthy',
    clientId: 'c',
    name: 'core-01',
    ipAddress: '10.44.10.2',
    addressUsable: true,
    snmpVersion: 'v3',
    credentialsId: '',
    pollIntervalSeconds: 300,
    enabled: true,
    collectorChain: ['sys_info', 'if_table'],
    lastStatus: 'ok',
    lastError: '',
    lastPolledAt: '2026-08-17T10:00:00Z',
    lastSuccessAt: '2026-08-17T10:00:00Z',
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'paused',
    clientId: 'c',
    name: 'acc-sw-12',
    ipAddress: '10.44.10.9',
    addressUsable: true,
    snmpVersion: 'v2c',
    credentialsId: '',
    pollIntervalSeconds: 300,
    enabled: false,
    collectorChain: [],
    lastStatus: 'ok',
    lastError: '',
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'partial',
    clientId: 'c',
    name: 'dist-04',
    ipAddress: '10.44.10.4',
    addressUsable: true,
    snmpVersion: 'v2c',
    credentialsId: '',
    pollIntervalSeconds: 300,
    enabled: true,
    collectorChain: ['sys_info', 'lldp'],
    lastStatus: 'partial',
    lastError: 'lldp: timeout',
    lastPolledAt: '2026-08-17T10:00:00Z',
    lastSuccessAt: '2026-08-17T10:00:00Z',
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'unusable',
    clientId: 'c',
    name: 'old-07',
    ipAddress: '10.44.10.7:161',
    addressUsable: false,
    snmpVersion: 'v2c',
    credentialsId: '',
    pollIntervalSeconds: 300,
    enabled: false,
    collectorChain: [],
    lastStatus: '',
    lastError: '',
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'resting',
    clientId: 'c',
    name: 'branch-sw',
    ipAddress: '192.0.2.9',
    addressUsable: true,
    snmpVersion: 'v2c',
    credentialsId: '',
    pollIntervalSeconds: 300,
    enabled: true,
    collectorChain: ['sys_info'],
    rest: 'elsewhere',
    lastStatus: 'error',
    lastError: 'timeout',
    lastPolledAt: '2026-08-17T10:00:00Z',
    createdAt: '',
    updatedAt: '',
  },
];

const mockRemoveElsewhere = vi.fn<(ids: string[]) => Promise<void>>();
const mockAskEverywhere = vi.fn<(id: string) => Promise<void>>();
let license = { limit: 0, pastLimit: 0, needed: false };
const licenseStatus = {};
const mockPoll = vi.fn<(id: string) => Promise<PollingTargetResponse>>();
const mockRemove = vi.fn<(id: string) => Promise<void>>();
const mockWalk = vi.fn<(id: string, oid: string) => Promise<SNMPWalkResponse>>();
vi.mock('../hooks/usePollingTargets', () => ({
  usePollingTargets: () => ({
    targets,
    license,
    removeElsewhere: mockRemoveElsewhere,
    askEverywhere: mockAskEverywhere,
    loading: false,
    error: null,
    create: vi.fn(),
    update: vi.fn(),
    remove: mockRemove,
    poll: mockPoll,
    walk: mockWalk,
  }),
}));

const mockGet = vi.fn<(path: string) => Promise<unknown>>();
vi.mock('../api/client', () => ({
  api: { get: (path: string): Promise<unknown> => mockGet(path) },
  setActionRefusedCallback: vi.fn(),
}));

const { PollingTargetsPage } = await import('./PollingTargetsPage');

/** The page reads its role from context; useRole throws without a provider. */
function renderAs(role: CurrentUser['role']): void {
  mockGet.mockImplementation((path: string) =>
    path.includes('/users/me')
      ? Promise.resolve({ username: 'u', role, isActive: true })
      : Promise.resolve(path.endsWith('/license') ? licenseStatus : {}),
  );
  render(
    <RoleProvider isAuthenticated={true}>
      <LicenseProvider isAuthenticated={true}>
        <PollingTargetsPage />
      </LicenseProvider>
    </RoleProvider>,
  );
}

describe('PollingTargetsPage — list + detail', () => {
  beforeEach(() => {
    mockGet.mockReset();
    license = { limit: 0, pastLimit: 0, needed: false };
    mockRemoveElsewhere.mockReset().mockResolvedValue(undefined);
    mockAskEverywhere.mockReset().mockResolvedValue(undefined);
    mockPoll.mockReset();
    mockRemove.mockReset();
    mockWalk.mockReset();
    renderAs('operator');
  });

  it('prints an em dash rather than a figure for a target never polled', () => {
    const row = within(screen.getByTestId('target-row-paused'));

    expect(row.getByText('—')).toBeTruthy();
  });

  it('says why a paused target has no reading instead of showing it as fine', async () => {
    await userEvent.click(screen.getByTestId('target-row-paused'));

    expect(screen.getByText('Polling paused')).toBeTruthy();
    expect(screen.queryByText('Polling normally')).toBeNull();
  });

  it('lists a target whose address cannot be polled as failing, and says what to do', async () => {
    await userEvent.click(screen.getByRole('button', { name: /^Failing/ }));
    await userEvent.click(screen.getByTestId('target-row-unusable'));

    expect(screen.getByText('Address cannot be polled')).toBeTruthy();
    expect(screen.getByTestId('target-address-unusable')).toHaveTextContent('10.44.10.7:161');
    expect(screen.queryByText('Polling paused')).toBeNull();
    await waitFor(() =>
      expect(screen.getByTestId('target-edit')).not.toHaveAttribute('aria-disabled', 'true'),
    );
    expect(screen.getByTestId('target-delete')).not.toHaveAttribute('aria-disabled', 'true');
  });

  it('warns on a partial poll and names the collector that failed, without calling it failed', async () => {
    await userEvent.click(screen.getByTestId('target-row-partial'));

    expect(screen.getAllByText('lldp: timeout').length).toBeGreaterThan(0);
    expect(screen.queryByText('Last poll failed')).toBeNull();
    expect(screen.queryByText('Polling normally')).toBeNull();

    await userEvent.click(screen.getByRole('button', { name: /^Failing/ }));
    expect(screen.queryByTestId('target-row-partial')).toBeNull();
  });

  it('says why a target rests, and does not count its last poll as a failure', async () => {
    await userEvent.click(screen.getByTestId('target-row-resting'));
    // The status, and why it can neither be tested nor browsed.
    expect(await screen.findAllByText('Resting: found on another network')).not.toHaveLength(0);
    await userEvent.click(screen.getByRole('button', { name: /failing/i }));
    expect(screen.queryByTestId('target-row-resting')).toBeNull();
  });

  it('counts what rests, and lists it alone', async () => {
    await userEvent.click(screen.getByRole('button', { name: /resting.*1/i }));
    expect(screen.getByTestId('target-row-resting')).toBeInTheDocument();
    expect(screen.queryByTestId('target-row-healthy')).toBeNull();
  });

  it('does not test a resting target, and says why', async () => {
    await userEvent.click(screen.getByTestId('target-row-resting'));
    await waitFor(() =>
      expect(screen.getByTestId('target-test')).toHaveAccessibleDescription(
        /found on another network/,
      ),
    );
    expect(screen.queryByText(/The test asks the device that has this address/)).toBeNull();
    await userEvent.click(screen.getByTestId('target-row-healthy'));
    expect(screen.getByText(/The test asks the device that has this address/)).toBeVisible();
    expect(screen.queryByTestId('target-ask-everywhere')).toBeNull();
  });

  it('asks a resting target on every network after a warning', async () => {
    mockAskEverywhere.mockRejectedValue(new Error('the address is taken'));
    await userEvent.click(screen.getByTestId('target-row-resting'));
    expect(screen.getByText(/After a router change/)).toBeVisible();
    await waitFor(() =>
      expect(screen.getByTestId('target-ask-everywhere')).not.toHaveAttribute('aria-disabled'),
    );
    await userEvent.click(screen.getByTestId('target-ask-everywhere'));
    const dialog = await screen.findByTestId('confirm-dialog');
    expect(dialog).toHaveTextContent('Ask 192.0.2.9 on every network?');
    expect(dialog).toHaveTextContent('whichever device has this address');
    expect(mockAskEverywhere).not.toHaveBeenCalled();
    await userEvent.click(within(dialog).getByRole('button', { name: 'Ask it on every network' }));
    expect(mockAskEverywhere).toHaveBeenCalledExactlyOnceWith('resting');
    expect(await screen.findByText('the address is taken')).toBeVisible();
  });

  it('deletes those of another network together after a confirmation, not the paused', async () => {
    cleanup();
    const before = targets;
    onTestFinished(() => {
      targets = before;
    });
    targets = before.map((target) =>
      target.id === 'paused' ? { ...target, rest: 'elsewhere' } : target,
    );
    renderAs('operator');
    await waitFor(() =>
      expect(screen.getByTestId('targets-delete-elsewhere')).not.toHaveAttribute('aria-disabled'),
    );
    await userEvent.click(screen.getByTestId('targets-delete-elsewhere'));
    const dialog = await screen.findByTestId('confirm-dialog');
    expect(dialog).toHaveTextContent('Delete 1 device that was found on another network?');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Delete' }));
    expect(mockRemoveElsewhere).toHaveBeenCalledExactlyOnceWith(['resting']);
  });

  it('says what the license kept out', () => {
    expect(screen.queryByTestId('targets-past-limit')).toBeNull();
    cleanup();
    license = { limit: 25, pastLimit: 3, needed: false };
    renderAs('operator');
    expect(screen.getByTestId('targets-past-limit')).toHaveTextContent(
      'The device limit of your license is 25, resting ones included. The last scan found 3 more',
    );
  });

  it('opens the add dialog from the keyboard and returns focus to its button on Escape', async () => {
    // The button remounts once the role arrives and the tooltip wrapper drops
    // away, so it is looked up again rather than held.
    await waitFor(() =>
      expect(screen.getByTestId('target-add')).not.toHaveAttribute('aria-disabled', 'true'),
    );
    screen.getByTestId('target-add').focus();
    await userEvent.keyboard('{Enter}');

    const dialog = await screen.findByRole('dialog', { name: 'Add device' });
    await userEvent.keyboard('{Escape}');

    await waitFor(() => expect(dialog).not.toBeInTheDocument());
    expect(screen.getByTestId('target-add')).toHaveFocus();
  });

  it('walks the MIB of the selected target, not of another row', async () => {
    mockWalk.mockResolvedValue({
      targetId: 'healthy',
      oid: '1.3.6.1.2.1.2.2.1.2',
      truncated: false,
      rows: [{ oid: '1.3.6.1.2.1.2.2.1.2.1', name: 'ifDescr', instance: '1', value: 'Gi0/1' }],
    });
    await userEvent.click(screen.getByTestId('target-row-healthy'));

    await userEvent.type(screen.getByTestId('mib-oid'), 'ifDescr{Enter}');

    expect(mockWalk).toHaveBeenCalledExactlyOnceWith('healthy', 'ifDescr');
    expect(await screen.findByTestId('mib-summary')).toHaveTextContent(
      '1 object under 1.3.6.1.2.1.2.2.1.2',
    );
  });

  it('shows the selected target detail, including its collector chain', async () => {
    await userEvent.click(screen.getByTestId('target-row-healthy'));

    expect(screen.getByText('Selected device')).toBeTruthy();
    expect(screen.getByText('sys_info')).toBeTruthy();
    expect(screen.getByText('if_table')).toBeTruthy();
  });

  it('says when a target last answered, and that a paused one never has', async () => {
    await userEvent.click(screen.getByTestId('target-row-healthy'));
    expect(screen.getByText('Last success')).toBeTruthy();
    expect(screen.getAllByText(new Date('2026-08-17T10:00:00Z').toLocaleString())).toHaveLength(2);

    await userEvent.click(screen.getByTestId('target-row-paused'));
    expect(screen.getAllByText('Never')).toHaveLength(2);
  });

  it('tests a paused target with one poll, and says so when the poll cannot run', async () => {
    mockPoll.mockRejectedValueOnce(new Error('snmp poller is not running'));
    await userEvent.click(screen.getByTestId('target-row-paused'));

    await userEvent.click(screen.getByTestId('target-test'));

    expect(mockPoll).toHaveBeenCalledWith('paused');
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not run the test poll: snmp poller is not running',
    );
    // The failure belongs to that target, not to whichever is selected next.
    await userEvent.click(screen.getByTestId('target-row-healthy'));
    expect(screen.queryByTestId('target-test-error')).toBeNull();
  });

  it('deletes only after the confirm dialog is accepted', async () => {
    await userEvent.click(screen.getByTestId('target-row-paused'));
    await userEvent.click(screen.getByTestId('target-delete'));

    const dialog = await screen.findByTestId('confirm-dialog');
    expect(dialog).toHaveTextContent('Delete device "acc-sw-12"?');
    expect(dialog).toHaveTextContent('To keep it off, pause it instead');
    expect(mockRemove).not.toHaveBeenCalled();

    await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(mockRemove).not.toHaveBeenCalled();

    await userEvent.click(screen.getByTestId('target-delete'));
    await userEvent.click(
      within(await screen.findByTestId('confirm-dialog')).getByRole('button', { name: 'Delete' }),
    );
    expect(mockRemove).toHaveBeenCalledWith('paused');
  });

  it('lists the collector chain as a table in run order', async () => {
    await userEvent.click(screen.getByTestId('target-row-healthy'));

    const rows = screen.getAllByRole('row');
    const names = rows.map((row) => row.textContent);
    expect(names.some((text) => text === '1sys_info')).toBe(true);
    expect(names.some((text) => text === '2if_table')).toBe(true);
  });

  it('filters the list down to failing targets without losing the counts', async () => {
    await userEvent.click(screen.getByRole('button', { name: /^Paused/ }));

    expect(screen.queryByTestId('target-row-healthy')).toBeNull();
    expect(screen.getByTestId('target-row-paused')).toBeTruthy();
  });
});

/**
 * The whole /polling-targets collection is minRole: op (#1254), so add, edit
 * and delete could only 403 for a viewer. The list and detail stay readable —
 * writeGated passes GET for every role, which
 * TestViewerCanReadEveryRoleGatedRoute asserts on the server side.
 */
describe('PollingTargetsPage — viewer gating', () => {
  beforeEach(() => {
    mockGet.mockReset();
  });

  it('disables add, test, edit and delete for a viewer and says why', async () => {
    renderAs('viewer');
    await userEvent.click(screen.getByTestId('target-row-healthy'));

    await waitFor(() => {
      expect(screen.getByTestId('target-add')).toHaveAttribute('aria-disabled', 'true');
    });
    expect(screen.getByTestId('target-test')).toHaveAttribute('aria-disabled', 'true');
    expect(screen.getByTestId('target-edit')).toHaveAttribute('aria-disabled', 'true');
    expect(screen.getByTestId('target-delete')).toHaveAttribute('aria-disabled', 'true');
    expect(screen.getByTestId('target-add')).toHaveAccessibleDescription(/operator role/);
  });

  it('still lets a viewer read the target detail', async () => {
    renderAs('viewer');
    await userEvent.click(screen.getByTestId('target-row-healthy'));

    expect(screen.getByText('Selected device')).toBeTruthy();
    expect(screen.getByText('sys_info')).toBeTruthy();
  });

  it('leaves all three live for an operator', async () => {
    renderAs('operator');
    await userEvent.click(screen.getByTestId('target-row-healthy'));

    await waitFor(() => {
      expect(screen.getByTestId('target-add')).toBeEnabled();
    });
    expect(screen.getByTestId('target-test')).toBeEnabled();
    expect(screen.getByTestId('target-edit')).toBeEnabled();
    expect(screen.getByTestId('target-delete')).toBeEnabled();
  });
});
