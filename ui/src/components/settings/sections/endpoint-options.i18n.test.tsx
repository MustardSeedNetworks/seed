/**
 * endpoint-options.i18n.test.tsx — the FHIR authentication choices and the
 * discovery interface fallback speak the operator's language.
 *
 * .github#100: "None" and `'auto'` are single words, which the shared
 * copy gates skipped, so a Spanish operator picked "None" from an otherwise
 * Spanish form. Each case asserts the Spanish option and that the English is
 * gone.
 */

import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import i18n from '../../../i18n';
import type { TestsSettings } from '../../../types/settings';
import { EMPTY_PROTOCOL_ENDPOINTS } from '../../../types/settings';
import { DiscoveryServiceStatus } from './discovery/DiscoveryServiceStatus';
import { ClinicalEndpoints } from './specialty/ClinicalEndpoints';

const settings: TestsSettings = {
  dnsHostname: '',
  dnsServers: [],
  pingTargets: [],
  tcpPorts: [],
  udpPorts: [],
  httpEndpoints: [],
  ...EMPTY_PROTOCOL_ENDPOINTS,
  fhirEndpoints: [
    { id: 'f1', name: 'ehr', baseUrl: 'https://ehr.example', authType: 'none', enabled: true },
  ],
  runPerformance: false,
  runSpeedtest: false,
  runIperf: false,
  runDiscovery: false,
  speedtest: { serverId: '', autoRunOnLink: false },
  iperf: { autoRunOnLink: false },
};

beforeEach(async () => {
  await i18n.changeLanguage('es');
});

afterEach(async () => {
  await i18n.changeLanguage('en');
});

function optionLabels(): string[] {
  return screen.getAllByRole('option').map((o) => o.textContent ?? '');
}

describe('endpoint options — Spanish, with no English left behind', () => {
  it('names the FHIR auth types', () => {
    render(<ClinicalEndpoints testsSettings={settings} setTestsSettings={() => {}} />);

    expect(optionLabels()).toEqual(
      expect.arrayContaining(['Ninguna', 'Básica', 'Token de portador']),
    );
    expect(optionLabels()).not.toContain('None');
  });

  it('says the discovery interface is chosen automatically', () => {
    render(
      <DiscoveryServiceStatus
        status={{
          running: true,
          scanning: false,
          deviceCount: 3,
          lastScan: '',
          subnet: '10.44.10.0/24',
          subnets: ['10.44.10.0/24'],
          localIP: '10.44.10.2',
          interface: '',
          activeMethods: [],
          rescanIntervalMs: 0,
          snmpProbe: { silent: 0, tried: 0, answered: 0 },
          sweepCoverage: [],
          neighbourTableUnreadable: false,
          scanLimitMs: 0,
        }}
        loading={false}
        onRefresh={() => {}}
      />,
    );

    expect(screen.getByText('automática')).toBeInTheDocument();
    expect(screen.queryByText('auto')).not.toBeInTheDocument();
  });
});
