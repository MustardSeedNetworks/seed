import { render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { Anomaly } from '../../types/generated/snmp-anomalies-response';
import { DeviceAnomalyList } from './DeviceAnomaliesCard';

function anomaly(defKey: string, severity: string, finding: string): Anomaly {
  return {
    defKey,
    category: 'nethealth',
    severity,
    subject: { kind: 'interface', id: `t1/${defKey}` },
    title: defKey,
    description: 'd',
    impact: 'Hosts behind the port retransmit.',
    recommendation: `Fix ${defKey}. Fixed when it stops.`,
    evidence: { finding, device: 'core-sw' },
    firstSeen: '2026-12-08T10:00:00Z',
    lastSeen: '2026-12-08T10:05:00Z',
    count: 1,
  };
}

describe('DeviceAnomalyList', () => {
  it('leads each row with the measured finding, most urgent first', () => {
    render(
      <DeviceAnomalyList
        anomalies={[
          anomaly('snmp-fcs-errors', 'warning', 'Gi0/3: 120 FCS errors a minute, threshold 10.'),
          anomaly('snmp-high-utilization', 'critical', 'Gi0/1: 97% in, threshold 80%.'),
        ]}
      />,
    );
    const rows = screen.getAllByTestId('device-anomaly-row');
    expect(rows.map((r) => r.dataset.def)).toEqual(['snmp-high-utilization', 'snmp-fcs-errors']);
    expect(within(rows[1] as HTMLElement).getByTestId('device-anomaly-finding')).toHaveTextContent(
      '120 FCS errors a minute, threshold 10.',
    );
    expect(within(rows[1] as HTMLElement).getByText('core-sw')).toBeInTheDocument();
  });

  it('says in one line that nothing was found', () => {
    render(<DeviceAnomalyList anomalies={[]} />);
    expect(screen.getByTestId('device-anomalies-empty')).toHaveTextContent(
      'No problems on the polled devices.',
    );
  });
});
