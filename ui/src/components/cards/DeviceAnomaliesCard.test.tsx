import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Anomaly } from '../../types/generated/snmp-anomalies-response';
import { DeviceAnomaliesCard, DeviceAnomalyList } from './DeviceAnomaliesCard';

const licensed = vi.hoisted(() => ({ features: ['anomaly_detection'] }));
vi.mock('../../contexts/LicenseContext', () => ({
  useLicense: () => ({
    loading: false,
    hasFeature: (feature: string) => licensed.features.includes(feature),
  }),
}));

const served = vi.hoisted(() => new Map<string, unknown>());
vi.mock('../../api', () => ({
  api: {
    get: (path: string): Promise<unknown> => {
      const body = served.get(path);
      return body ? Promise.resolve(body) : Promise.reject(new Error(`unexpected GET ${path}`));
    },
  },
}));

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
      'No problems on the polled devices or the wire.',
    );
  });
});

describe('DeviceAnomaliesCard', () => {
  beforeEach(() => {
    licensed.features = ['anomaly_detection'];
  });

  it('does not render without the anomaly feature', () => {
    licensed.features = [];
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DeviceAnomaliesCard />
      </QueryClientProvider>,
    );
    expect(screen.queryByTestId('device-anomalies-card')).not.toBeInTheDocument();
  });

  it('lists the wired findings beside the SNMP ones', async () => {
    const response = (anomalies: Anomaly[]): unknown => ({
      timestamp: '2026-12-08T10:05:00Z',
      anomalies,
      activeCount: anomalies.length,
    });
    served.set(
      '/api/v1/telemetry/snmp/anomalies',
      response([
        anomaly('snmp-fcs-errors', 'warning', 'Gi0/3: 120 FCS errors a minute, threshold 10.'),
      ]),
    );
    served.set(
      '/api/v1/telemetry/wired/anomalies',
      response([
        anomaly(
          'wired-duplicate-ip',
          'critical',
          '10.0.0.5 is answered by 2 hardware addresses (02:00:00:00:00:01, 02:00:00:00:00:02); one owner is expected.',
        ),
      ]),
    );
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DeviceAnomaliesCard />
      </QueryClientProvider>,
    );
    const rows = await screen.findAllByTestId('device-anomaly-row');
    expect(rows.map((r) => r.dataset.def)).toEqual(['wired-duplicate-ip', 'snmp-fcs-errors']);
    expect(within(rows[0] as HTMLElement).getByTestId('device-anomaly-finding')).toHaveTextContent(
      'answered by 2 hardware addresses',
    );
    expect(
      within(rows[1] as HTMLElement).getByTestId('device-anomaly-recommendation'),
    ).toHaveTextContent('Fixed when it stops.');
  });
});
