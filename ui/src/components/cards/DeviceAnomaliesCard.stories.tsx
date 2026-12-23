import { Card } from '@mustardseednetworks/ui-shared/Card';
import type { Meta, StoryObj } from '@storybook/react-vite';
import type { JSX } from 'react';
import { expect, within } from 'storybook/test';
import type { Anomaly } from '../../types/generated/snmp-anomalies-response';
import { DeviceAnomalyList } from './DeviceAnomaliesCard';

const PHONE_WIDTH = 390;

const duplicateIp: Anomaly = {
  defKey: 'wired-duplicate-ip',
  category: 'nethealth',
  severity: 'critical',
  subject: { kind: 'address', id: '10.0.0.5' },
  title: 'Duplicate IP address',
  description:
    "More than one hardware address answered discovery's ARP probe for one IPv4 address.",
  impact: 'Neighbours send traffic for the address to whichever device answered last.',
  recommendation:
    'Search the Network Discovery list on the Security page for each hardware address in the finding. Clears when the next discovery sweep hears one hardware address for the address.',
  evidence: {
    finding:
      '10.0.0.5 is answered by 2 hardware addresses (02:00:00:00:00:01, 02:00:00:00:00:02); one owner is expected.',
    target: '10.0.0.5',
    value: '2',
    threshold: '1',
  },
  firstSeen: '2026-12-08T10:00:00Z',
  lastSeen: '2026-12-08T10:00:00Z',
  count: 1,
};

const fcsErrors: Anomaly = {
  defKey: 'snmp-fcs-errors',
  category: 'nethealth',
  severity: 'warning',
  subject: { kind: 'interface', id: 'target-1/Gi0/3' },
  title: 'FCS errors on an Ethernet port',
  description: 'The port received frames whose frame check sequence did not match.',
  impact: 'The device on the far end of this cable loses packets in bursts.',
  recommendation:
    'Swap the patch cable on this port first. Fixed when the FCS counter stops climbing across two polls.',
  evidence: {
    finding: 'Gi0/3: 120 FCS errors a minute, threshold 10.',
    device: 'distribution-switch-building-two-floor-three-closet-a.example.invalid',
    target: 'target-1',
    value: '120/min',
    threshold: '10/min',
  },
  firstSeen: '2026-12-08T10:00:00Z',
  lastSeen: '2026-12-08T10:05:00Z',
  count: 2,
};

const meta: Meta<typeof DeviceAnomalyList> = {
  title: 'Cards/DeviceAnomalyList',
  component: DeviceAnomalyList,
  parameters: { layout: 'fullscreen' },
};

export default meta;
type Story = StoryObj<typeof meta>;

/**
 * A long device name and a hardware-address finding are the strings that push a
 * card past a phone's width; the card has to wrap them rather than scroll.
 */
export const OnAPhone: Story = {
  args: { anomalies: [fcsErrors, duplicateIp] },
  render: (args): JSX.Element => (
    <div data-testid="phone" style={{ width: PHONE_WIDTH }}>
      <Card title="Device problems" status="error" statusLabel="Status: error">
        <DeviceAnomalyList {...args} />
      </Card>
    </div>
  ),
  play: async ({ canvasElement }): Promise<void> => {
    const canvas = within(canvasElement);
    const phone = canvas.getByTestId('phone');
    const list = canvas.getByTestId('device-anomaly-list');
    expect(list.getBoundingClientRect().right).toBeLessThanOrEqual(
      phone.getBoundingClientRect().right,
    );
    expect(phone.scrollWidth).toBeLessThanOrEqual(PHONE_WIDTH);
  },
};
