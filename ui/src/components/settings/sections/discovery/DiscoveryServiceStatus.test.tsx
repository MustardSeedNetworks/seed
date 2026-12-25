import { render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { DiscoveryServiceStatusResponse } from '../../../../types/generated/discovery-service-status-response';
import { DiscoveryServiceStatus } from './DiscoveryServiceStatus';

const status: DiscoveryServiceStatusResponse = {
  running: true,
  scanning: false,
  deviceCount: 12,
  interface: 'eth0',
  subnet: '192.168.20.0/22',
  subnets: ['192.168.20.0/22'],
  localIP: '192.168.20.10',
  activeMethods: [],
  lastScan: '',
  rescanIntervalMs: 60_000,
  snmpProbe: { silent: 0, tried: 0, answered: 0 },
  sweepCoverage: [],
  neighbourTableUnreadable: false,
  scanLimitMs: 0,
};

function show(sweepCoverage: DiscoveryServiceStatusResponse['sweepCoverage']) {
  render(
    <DiscoveryServiceStatus
      status={{ ...status, sweepCoverage }}
      loading={false}
      onRefresh={() => {}}
    />,
  );
}

const partialNote = /some addresses were not probed/i;

describe('DiscoveryServiceStatus sweep coverage', () => {
  it('says how much of each subnet was probed and warns about a partial one', () => {
    show([
      { subnet: '192.168.20.0/22', swept: 254, total: 1016, unfinished: false },
      { subnet: '10.0.0.0/24', swept: 254, total: 254, unfinished: false },
    ]);
    const lines = within(screen.getByTestId('sweep-coverage')).getAllByRole('listitem');
    expect(lines.map((l) => l.textContent)).toEqual([
      '192.168.20.0/22: 254 of 1,016',
      '10.0.0.0/24: 254 of 254',
    ]);
    expect(screen.getByText(partialNote)).toBeInTheDocument();
  });

  it('does not warn when every address was probed', () => {
    show([{ subnet: '10.0.0.0/24', swept: 254, total: 254, unfinished: false }]);
    expect(screen.queryByText(partialNote)).not.toBeInTheDocument();
  });

  it('names the networks for which the time ran out', () => {
    show([
      { subnet: '10.0.0.0/24', swept: 254, total: 254, unfinished: false },
      { subnet: '10.0.1.0/24', swept: 0, total: 254, unfinished: true },
    ]);
    expect(screen.getByText('10.0.1.0/24: not finished, time ran out')).toBeInTheDocument();
    expect(screen.getByText(/the next scan starts with/i)).toBeInTheDocument();
    expect(screen.queryByText(partialNote)).not.toBeInTheDocument();
  });

  it.each([
    [0, 0],
    [45_000, 1],
  ])('blames a limit of %s ms only if the operator set it', (scanLimitMs, count) => {
    const sweepCoverage = [{ subnet: '10.0.1.0/24', swept: 0, total: 254, unfinished: true }];
    render(
      <DiscoveryServiceStatus
        status={{ ...status, sweepCoverage, scanLimitMs }}
        loading={false}
        onRefresh={() => {}}
      />,
    );
    expect(screen.queryAllByText(/limit of 45 seconds is too short/)).toHaveLength(count);
  });

  it('shows nothing before the first sweep', () => {
    show([]);
    expect(screen.queryByTestId('sweep-coverage')).not.toBeInTheDocument();
  });
});

describe('DiscoveryServiceStatus ARP table', () => {
  it.each([true, false])('says that it cannot be read only when it cannot: %s', (unreadable) => {
    render(
      <DiscoveryServiceStatus
        status={{ ...status, neighbourTableUnreadable: unreadable }}
        loading={false}
        onRefresh={() => {}}
      />,
    );
    expect(screen.queryAllByText(/cannot read this computer's ARP table/i)).toHaveLength(
      unreadable ? 1 : 0,
    );
  });
});
