/**
 * SettingsDrawer probe settings (S6-4 slice 40): an edit anywhere in the probe
 * settings saves every endpoint list back unchanged.
 *
 * The server replaces each list with what the PUT carries. The drawer used to
 * load and send only DNS, ping, TCP, UDP and HTTP, so changing the DNS test
 * hostname deleted every RTSP, DICOM, HL7, FHIR, SQL, file share, LDAP, LTI,
 * OPC-UA and Modbus target, and an HTTP endpoint's body match with it.
 */

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactElement } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ProfileProvider } from '../../contexts/profileContext';
import { RoleProvider } from '../../contexts/RoleContext';
import { SETTINGS_RESPONSE } from '../../test/settingsResponse';
import type { TestsSettingsResponse } from '../../types/generated/tests-settings-response';
import { SettingsDrawer } from './SettingsDrawer';

const PROBES_PATH = '/api/v1/telemetry/probes/settings';

const STORED: TestsSettingsResponse = {
  dnsHostname: 'google.com',
  dnsServers: [{ address: '9.9.9.9', enabled: true }],
  pingTargets: [],
  tcpPorts: [],
  udpPorts: [],
  httpEndpoints: [
    {
      name: 'Portal',
      url: 'https://portal.example',
      authType: 'none',
      expectedStatus: 200,
      enabled: true,
      bodyMatch: 'Welcome',
      checkSecurityHeaders: true,
    },
  ],
  rtspEndpoints: [{ name: 'Lobby camera', url: 'rtsp://cam.example:554/live', enabled: true }],
  dicomEndpoints: [
    {
      name: 'PACS',
      host: 'pacs.example',
      port: 104,
      calledAe: 'PACS-SCP',
      callingAe: 'SEED-SCU',
      enabled: true,
    },
  ],
  hl7Endpoints: [],
  fhirEndpoints: [
    {
      name: 'EHR',
      baseUrl: 'https://ehr.example/r4',
      authType: 'basic',
      enabled: true,
      credentialsSet: true,
    },
  ],
  sqlEndpoints: [],
  fileShareEndpoints: [{ name: 'Scans', protocol: 'smb', host: 'files.example', enabled: true }],
  ldapEndpoints: [],
  ltiEndpoints: [],
  opcuaEndpoints: [],
  modbusEndpoints: [
    {
      name: 'PLC',
      host: 'plc.example',
      port: 502,
      unitId: 1,
      testRegister: 0,
      enabled: false,
    },
  ],
  speedtest: { serverId: '', autoRunOnLink: false },
  iperf: { autoRunOnLink: false },
  runPerformance: true,
  runSpeedtest: true,
  runIperf: true,
  runDiscovery: true,
};

const { mockApi, mockPut } = vi.hoisted(() => {
  const put = vi.fn<(path: string, body: unknown) => Promise<unknown>>(() => Promise.resolve({}));
  return {
    mockPut: put,
    mockApi: {
      get: (path: string): Promise<unknown> =>
        Promise.resolve(
          path.includes('/users/me')
            ? { username: 'u', role: 'operator', isActive: true }
            : path.includes('/dhcp/rogue')
              ? {
                  servers: [],
                  enabled: false,
                  knownServers: [],
                  alertOnDetection: false,
                  interface: 'eth0',
                }
              : {},
        ),
      post: (): Promise<unknown> => Promise.resolve({}),
      put: (path: string, body: unknown): Promise<unknown> => put(path, body),
      patch: (): Promise<unknown> => Promise.resolve({}),
      delete: (): Promise<unknown> => Promise.resolve({}),
    },
  };
});
vi.mock('../../api/client', () => ({ api: mockApi }));
vi.mock('../../api', () => ({ api: mockApi }));
vi.mock('../../contexts/LicenseContext', () => ({
  useLicense: (): { status: { features: string[] } } => ({ status: { features: [] } }),
}));

async function tick(ms: number): Promise<void> {
  await act(() => vi.advanceTimersByTimeAsync(ms));
}

beforeEach(() => {
  vi.useFakeTimers();
  mockPut.mockClear();
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string) => {
      const body = url.endsWith(PROBES_PATH)
        ? STORED
        : url.endsWith('/api/v1/settings')
          ? SETTINGS_RESPONSE
          : {};
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }));
    }),
  );
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function openDrawer(): void {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const node: ReactElement = (
    <QueryClientProvider client={queryClient}>
      <ProfileProvider>
        <RoleProvider isAuthenticated={true}>
          <SettingsDrawer
            currentInterface="eth0"
            onManageProfiles={() => undefined}
            isOpen={true}
            onClose={(): void => undefined}
            version="1.0.0"
          />
        </RoleProvider>
      </ProfileProvider>
    </QueryClientProvider>
  );
  render(node);
}

/** The FHIR check each save sent, oldest first. */
function sentChecks(): unknown[] {
  return mockPut.mock.calls
    .filter(([path]) => path === PROBES_PATH)
    .map(([, body]) => (body as TestsSettingsResponse).fhirEndpoints[0]);
}

async function openFhirRow(): Promise<void> {
  openDrawer();
  await tick(0);
  fireEvent.click(screen.getByRole('tab', { name: 'Tests' }));
  const section = within(screen.getByTestId('health-checks-settings-section'));
  fireEvent.click(section.getAllByRole('button', { expanded: false })[0] as HTMLElement);
  await tick(0);
}

describe('SettingsDrawer probe settings', () => {
  it('saves every stored endpoint list back when the DNS hostname changes', async () => {
    openDrawer();
    await tick(0);
    fireEvent.click(screen.getByRole('tab', { name: 'Tests' }));
    const section = within(screen.getByTestId('dns-settings-section'));
    fireEvent.click(section.getByRole('button', { expanded: false }));
    await tick(0);

    fireEvent.change(screen.getByLabelText('Test Hostname'), {
      target: { value: 'example.org' },
    });
    await tick(800);

    const saves = mockPut.mock.calls.filter(([path]) => path === PROBES_PATH);
    expect(saves.map(([, body]) => body)).toEqual([{ ...STORED, dnsHostname: 'example.org' }]);
  });

  it('sends credentials once, when saved, and then shows them as set', async () => {
    await openFhirRow();
    const row = {
      name: 'EHR',
      baseUrl: 'https://ehr.example/r4',
      authType: 'basic',
      enabled: true,
    };
    expect(screen.getByTestId('fhir-credentials')).toHaveTextContent('Credentials set');

    fireEvent.click(screen.getByTestId('fhir-replace'));
    fireEvent.change(screen.getByTestId('fhir-username'), { target: { value: 'reader' } });
    expect(screen.getByTestId('fhir-save')).toBeDisabled();
    fireEvent.change(screen.getByTestId('fhir-password'), { target: { value: 'p' } });
    await tick(2000);
    expect(sentChecks()).toEqual([]);

    fireEvent.click(screen.getByTestId('fhir-save'));
    await tick(800);
    expect(sentChecks()).toEqual([
      { ...row, credentialsSet: true, credentials: { username: 'reader', password: 'p' } },
    ]);
    expect(screen.getByTestId('fhir-credentials')).toHaveTextContent('Credentials set');

    // The next save of anything else must not send them again.
    fireEvent.change(screen.getByDisplayValue('EHR'), { target: { value: 'EHR 2' } });
    await tick(800);
    expect(sentChecks()[1]).toEqual({ ...row, name: 'EHR 2', credentialsSet: true });
  });

  it('clears credentials when the address changes, and says so', async () => {
    await openFhirRow();
    const url = screen.getByTestId('fhir-address');

    fireEvent.change(url, { target: { value: 'https://EHR.example/r4/' } });
    expect(screen.queryByTestId('fhir-removed')).not.toBeInTheDocument();
    fireEvent.change(url, { target: { value: 'https://other.example/r4' } });
    expect(screen.getByTestId('fhir-removed')).toBeInTheDocument();
    expect(screen.getByTestId('fhir-credentials')).toHaveTextContent('Credentials not set');
    // Going back before the save must not bring them back either.
    fireEvent.change(url, { target: { value: 'https://ehr.example/r4' } });
    await tick(800);
    expect(sentChecks()).toEqual([expect.objectContaining({ clearCredentials: true })]);
    expect(screen.getByTestId('fhir-credentials')).toHaveTextContent('Credentials not set');
  });

  it.each([
    { kind: 'http', list: 'httpEndpoints', heading: 'HTTP Endpoints' },
    { kind: 'lti', list: 'ltiEndpoints', heading: 'LTI/LMS Education Endpoints' },
  ] as const)('signs a $kind check in the same way', async ({ kind, list, heading }) => {
    await openFhirRow();
    const add = screen.getByText(heading).parentElement as HTMLElement;
    fireEvent.click(within(add).getByRole('button'));
    const row = within(screen.getAllByTestId(`${kind}-endpoint`).at(-1) as HTMLElement);
    const address = 'https://new.example/x';
    fireEvent.change(row.getByTestId(`${kind}-address`), { target: { value: address } });
    fireEvent.change(row.getByTestId(`${kind}-auth-type`), { target: { value: 'bearer' } });
    fireEvent.change(row.getByTestId(`${kind}-bearerToken`), { target: { value: 't' } });
    fireEvent.click(row.getByTestId(`${kind}-save`));
    await tick(800);
    fireEvent.change(row.getByTestId(`${kind}-address`), { target: { value: `${address}/` } });
    await tick(800);

    const sent = mockPut.mock.calls
      .filter(([path]) => path === PROBES_PATH)
      .map(([, body]) => (body as TestsSettingsResponse)[list].at(-1));
    expect(sent).toHaveLength(2);
    expect(sent[0]).toEqual(
      expect.objectContaining({ authType: 'bearer', credentials: { bearerToken: 't' } }),
    );
    expect(sent[1]).not.toHaveProperty('credentials', expect.anything());
    expect(row.getByTestId(`${kind}-credentials`)).toHaveTextContent('Credentials set');
  });

  it('warns when credentials would travel unencrypted', async () => {
    await openFhirRow();
    expect(screen.queryByTestId('fhir-unencrypted')).not.toBeInTheDocument();
    fireEvent.change(screen.getByTestId('fhir-address'), {
      target: { value: 'HTTP://ehr.example/r4' },
    });
    expect(screen.getByTestId('fhir-unencrypted')).toHaveTextContent('unencrypted');
    fireEvent.change(screen.getByTestId('fhir-auth-type'), { target: { value: 'none' } });
    expect(screen.queryByTestId('fhir-unencrypted')).not.toBeInTheDocument();
  });

  it('keeps what was typed for the next save when one is refused', async () => {
    await openFhirRow();
    mockPut.mockRejectedValueOnce(new Error('refused'));
    fireEvent.click(screen.getByTestId('fhir-clear'));
    await tick(800);
    fireEvent.change(screen.getByDisplayValue('EHR'), { target: { value: 'EHR 2' } });
    await tick(800);
    expect(sentChecks()[1]).toEqual(expect.objectContaining({ clearCredentials: true }));
  });
});
