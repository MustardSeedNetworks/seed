/**
 * PathDiscoveryTimeline tests — verify the unified L2+L3 timeline renders the
 * segments in path order (source -> L2 switches -> L3 routers -> destination),
 * surfaces an explicit empty state when there are no L2 hops, and toggles L2
 * port detail.
 */

import { fireEvent, render, within } from '@testing-library/react';
import type { ComponentProps } from 'react';
import { describe, expect, it, vi } from 'vitest';

import type { PathResponse } from '../../types';
import { PathTimeline } from './PathDiscoveryTimeline';

/* The component's `t` prop is `TFunction<'cards'>`; this stand-in has the
   two-argument shape the tests need and none of the rest, so it is cast at the
   definition rather than at each of the four call sites. That it never
   typechecked before is #1946. */
const t = ((_key: string, fallback: string): string => fallback) as unknown as ComponentProps<
  typeof PathTimeline
>['t'];

function makeResult(overrides: Partial<PathResponse> = {}): PathResponse {
  return {
    l2Path: {
      hops: [
        {
          device: 'access-sw1',
          deviceIp: '10.0.0.2',
          ingressPort: {
            name: 'Gi0/1',
            index: 1,
            speed: '1Gbps',
            duplex: 'full',
            vlans: [10, 20],
            isTrunk: false,
            connectedTo: 'host',
          },
          egressPort: {
            name: 'Gi0/2',
            index: 2,
            speed: '1Gbps',
            duplex: 'full',
            vlans: [10],
            isTrunk: true,
            connectedTo: 'dist-sw1',
          },
          source: 'lldp',
        },
        {
          device: 'dist-sw1',
          deviceIp: '10.0.0.3',
          ingressPort: null,
          egressPort: null,
          source: 'cdp',
        },
      ],
    },
    l3Path: {
      target: '8.8.8.8',
      targetIp: '8.8.8.8',
      protocol: 'icmp',
      completed: true,
      hops: [
        { ttl: 1, ip: '192.168.1.1', rtt: 1_000_000, state: 'reply' },
        { ttl: 2, ip: '8.8.8.8', hostname: 'dns.google', rtt: 20_000_000, state: 'reply' },
      ],
    },
    ...overrides,
  };
}

/* The limitation row interpolates {{reason}}, which the fallback stand-in above
   cannot do: it returns its second argument, and here that is the options
   object. This one renders the key and its interpolated values instead. */
const interpolatingT = ((key: string, options?: { reason?: string }): string =>
  `${key} ${options?.reason ?? ''}`) as unknown as ComponentProps<typeof PathTimeline>['t'];

describe('<PathTimeline>', () => {
  it('renders L2 switch hops before L3 router hops, ending at the destination', () => {
    const { getByTestId } = render(
      <PathTimeline
        result={makeResult()}
        maxRtt={20_000_000}
        expandedL2Hop={null}
        onToggleL2Hop={vi.fn()}
        t={t}
      />,
    );

    const l2First = getByTestId('l2-hop-0');
    const l2Second = getByTestId('l2-hop-1');
    const l3First = getByTestId('l3-hop-1');
    const dest = getByTestId('timeline-dest');

    // L2 segment precedes the L3 segment in document order.
    expect(
      l2First.compareDocumentPosition(l3First) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      l2First.compareDocumentPosition(l2Second) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    // Destination is last.
    expect(l3First.compareDocumentPosition(dest) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(dest.textContent).toContain('8.8.8.8');
  });

  it('shows an explicit empty state when L2 was requested but found no hops', () => {
    const { getByTestId, queryByTestId } = render(
      <PathTimeline
        result={makeResult({ l2Path: { hops: [] } })}
        maxRtt={20_000_000}
        expandedL2Hop={null}
        onToggleL2Hop={vi.fn()}
        t={t}
      />,
    );

    expect(getByTestId('l2-empty')).toBeTruthy();
    expect(queryByTestId('l2-hop-0')).toBeNull();
    // L3 segment still renders.
    expect(getByTestId('l3-hop-1')).toBeTruthy();
  });

  it('toggles L2 port detail via the hop header', () => {
    const onToggle = vi.fn();
    const { getByTestId } = render(
      <PathTimeline
        result={makeResult()}
        maxRtt={20_000_000}
        expandedL2Hop={null}
        onToggleL2Hop={onToggle}
        t={t}
      />,
    );

    fireEvent.click(within(getByTestId('l2-hop-0')).getByRole('button'));
    expect(onToggle).toHaveBeenCalledWith(0);
  });

  it('explains why the L3 segment is empty instead of showing nothing', () => {
    /* seed#2689: an unprivileged UDP or TCP traceroute cannot open the raw
       socket it reads hop errors from, so the trace comes back with no hops and
       a reason. The reason is what the operator needs; the old timeline dropped
       it and rendered an empty path. */
    const reason =
      'udp traceroute needs a raw ICMP socket, which this process may not open ' +
      '(socket: operation not permitted); use the ICMP protocol, which works unprivileged';
    const { getByTestId, queryByTestId } = render(
      <PathTimeline
        result={makeResult({
          l3Path: {
            target: '8.8.8.8',
            targetIp: '8.8.8.8',
            protocol: 'udp',
            completed: false,
            hops: [],
            error: reason,
          },
        })}
        maxRtt={1}
        expandedL2Hop={null}
        onToggleL2Hop={vi.fn()}
        t={interpolatingT}
      />,
    );

    expect(getByTestId('l3-limitation').textContent).toContain(reason);
    expect(queryByTestId('l3-hop-1')).toBeNull();
  });

  it('shows no limitation row when the L3 trace returned hops', () => {
    const { queryByTestId } = render(
      <PathTimeline
        result={makeResult()}
        maxRtt={20_000_000}
        expandedL2Hop={null}
        onToggleL2Hop={vi.fn()}
        t={t}
      />,
    );

    expect(queryByTestId('l3-limitation')).toBeNull();
  });

  it('renders L3-only when no L2 path is present', () => {
    const { getByTestId, queryByTestId } = render(
      <PathTimeline
        result={makeResult({ l2Path: undefined })}
        maxRtt={20_000_000}
        expandedL2Hop={null}
        onToggleL2Hop={vi.fn()}
        t={t}
      />,
    );

    expect(queryByTestId('l2-empty')).toBeNull();
    expect(queryByTestId('l2-hop-0')).toBeNull();
    expect(getByTestId('l3-hop-2')).toBeTruthy();
  });

  // A layer dim on the row pushed its already-muted text under contrast
  // (#1944); the timeout reads from the muted "* * *" alone.
  it('marks a timed-out hop with muted text, not a dimmed row', () => {
    const { getByTestId } = render(
      <PathTimeline
        result={makeResult({
          l3Path: {
            target: '8.8.8.8',
            targetIp: '8.8.8.8',
            protocol: 'icmp',
            completed: true,
            hops: [{ ttl: 1, ip: '', rtt: 0, state: 'timeout' }],
          },
        })}
        maxRtt={20_000_000}
        expandedL2Hop={null}
        onToggleL2Hop={vi.fn()}
        t={t}
      />,
    );

    const row = getByTestId('l3-hop-1');
    expect(row.className).not.toMatch(/\bopacity-/);
    expect(within(row).getByText('* * *').className).toContain('text-text-muted');
  });

  it('says that the destination was not reached, and which router had no way to it', () => {
    const key = ((k: string): string => k) as unknown as ComponentProps<typeof PathTimeline>['t'];
    const l3Path = {
      target: '10.201.9.9',
      targetIp: '10.201.9.9',
      protocol: 'icmp',
      completed: false,
      hops: [
        { ttl: 1, ip: '172.22.133.161', rtt: 1_000_000, state: 'reply' },
        { ttl: 2, ip: '10.201.1.2', rtt: 1_000_000, state: 'unreachable' },
      ],
    } as PathResponse['l3Path'];
    const { getByTestId } = render(
      <PathTimeline
        result={makeResult({ l3Path })}
        maxRtt={1_000_000}
        expandedL2Hop={null}
        onToggleL2Hop={vi.fn()}
        t={key}
      />,
    );
    expect(getByTestId('timeline-dest')).toHaveTextContent('destinationNotReached');
    expect(getByTestId('l3-hop-1')).not.toHaveTextContent('hopUnreachable');
    expect(getByTestId('l3-hop-2')).toHaveTextContent('hopUnreachable');
  });

  it('does not say "not reached" when there was no trace', () => {
    const key = ((k: string): string => k) as unknown as ComponentProps<typeof PathTimeline>['t'];
    const noHops = {
      target: '10.0.0.9',
      targetIp: '10.0.0.9',
      protocol: 'icmp',
      completed: false,
      hops: [],
      error: 'no route to host',
    } as PathResponse['l3Path'];
    for (const l3Path of [undefined, noHops]) {
      const { container, unmount } = render(
        <PathTimeline
          result={makeResult({ l3Path })}
          maxRtt={1}
          expandedL2Hop={null}
          onToggleL2Hop={vi.fn()}
          t={key}
        />,
      );
      expect(container).not.toHaveTextContent('destinationNotReached');
      unmount();
    }
  });
});
