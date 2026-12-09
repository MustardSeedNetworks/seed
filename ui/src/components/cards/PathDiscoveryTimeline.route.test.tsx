/**
 * The route each router hop holds toward the target (D-SEED-11): read from
 * the hop's own SNMP forwarding table and shown under the hop, so the router
 * whose route points the wrong way can be found in the trace.
 */

import { render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import i18n from '../../i18n';
import type { PathResponse } from '../../types';
import { PathTimeline } from './PathDiscoveryTimeline';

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
          nextHop: '203.0.113.2',
          interface: 'Gi0/2',
          type: 'remote',
          protocol: 'ospf',
        },
      },
      {
        ttl: 3,
        ip: '10.51.0.1',
        rtt: 3_000_000,
        state: 'reply',
        route: { device: '10.51.0.1', destination: '10.51.0.0', prefix: 24, tableTruncated: true },
      },
    ],
  },
};

function renderIn(language: string): void {
  render(
    <PathTimeline
      result={result}
      maxRtt={3_000_000}
      expandedL2Hop={null}
      onToggleL2Hop={(): void => undefined}
      t={i18n.getFixedT(language, 'cards')}
    />,
  );
}

afterEach(async () => {
  await i18n.changeLanguage('en');
});

describe('PathTimeline hop routes', () => {
  it('shows each router hop the route it holds toward the target', () => {
    renderIn('en');
    expect(within(screen.getByTestId('l3-hop-1')).queryByTestId('l3-hop-route')).toBeNull();

    const routed = within(screen.getByTestId('l3-hop-2')).getByTestId('l3-hop-route');
    expect(routed).toHaveTextContent('Route to 10.51.0.0/16 via 203.0.113.2');
    expect(routed).toHaveTextContent('out Gi0/2');
    expect(routed).toHaveTextContent('ospf');

    const connected = within(screen.getByTestId('l3-hop-3')).getByTestId('l3-hop-route');
    expect(connected).toHaveTextContent('Route to 10.51.0.0/24: directly connected');
    expect(connected).toHaveTextContent('a longer match may exist');
  });

  it('words the route in Spanish under es', () => {
    renderIn('es');
    expect(within(screen.getByTestId('l3-hop-2')).getByTestId('l3-hop-route')).toHaveTextContent(
      'Ruta a 10.51.0.0/16 vía 203.0.113.2',
    );
  });
});
