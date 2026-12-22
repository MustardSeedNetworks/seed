import type { Meta, StoryObj } from '@storybook/react-vite';
import { useTranslation } from 'react-i18next';
import { expect, within } from 'storybook/test';
import { atViewport, documentOverflow } from '../../test/storybook/layout';
import type { PathResponse } from '../../types';
import { PathTimeline } from './PathDiscoveryTimeline';

/**
 * The widest route a hop can hold: a full IPv6 next hop and a long interface
 * name, beside the shortest trace around it (D-SEED-11).
 */
const result: PathResponse = {
  l3Path: {
    target: '10.51.0.9',
    targetIp: '10.51.0.9',
    protocol: 'icmp',
    completed: true,
    hops: [
      { ttl: 1, ip: '10.0.0.1', rtt: 1_000_000, state: 'reply' },
      {
        ttl: 2,
        ip: '10.255.0.1',
        rtt: 2_000_000,
        state: 'reply',
        route: {
          device: '10.255.0.1',
          destination: '10.51.0.0',
          prefix: 16,
          nextHop: '2001:0db8:85a3:0000:0000:8a2e:0370:7334',
          ifIndex: 2,
          interface: 'TenGigabitEthernet1/0/2.4094',
          type: 'remote',
          protocol: 'ospf',
        },
      },
      { ttl: 3, ip: '10.51.0.9', rtt: 3_000_000, state: 'reply' },
    ],
  },
};

function Timeline() {
  const { t } = useTranslation('cards');
  return (
    <PathTimeline
      result={result}
      maxRtt={3_000_000}
      expandedL2Hop={null}
      onToggleL2Hop={() => {}}
      t={t}
    />
  );
}

const meta = {
  title: 'Cards/PathDiscoveryTimeline',
  component: Timeline,
} satisfies Meta<typeof Timeline>;

export default meta;
type Story = StoryObj<typeof meta>;

async function expectRouteFits(canvasElement: HTMLElement): Promise<void> {
  const hop = await within(canvasElement).findByTestId('l3-hop-2');
  await expect(within(hop).getByTestId('l3-hop-route')).toHaveTextContent(
    'Route to 10.51.0.0/16 via 2001:0db8:85a3:0000:0000:8a2e:0370:7334',
  );
  expect(hop.getBoundingClientRect().right, 'the hop reaches past the screen').toBeLessThanOrEqual(
    window.innerWidth,
  );
  expect(documentOverflow(), 'the page scrolls sideways').toBeLessThanOrEqual(0);
}

export const RouteAtPhoneWidth: Story = {
  ...atViewport(390, 844),
  play: ({ canvasElement }) => expectRouteFits(canvasElement),
};

export const RouteAtDesktopWidth: Story = {
  ...atViewport(1440),
  play: ({ canvasElement }) => expectRouteFits(canvasElement),
};
