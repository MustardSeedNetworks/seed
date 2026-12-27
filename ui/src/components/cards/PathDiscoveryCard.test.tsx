/**
 * PathDiscoveryCard tests: the trace request carries what the form shows.
 *
 * The form's target, protocol and port are read with useWatch (UI-SEED-41
 * slice 7) and submitted through handleSubmit, so these pin both: the Trace
 * button stays disabled until a target is typed, and a submitted or quick
 * trace posts the current protocol and port.
 */

import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../../api/client';
import i18n from '../../i18n';
import type { PathResponse } from '../../types';
import { PathDiscoveryCard } from './PathDiscoveryCard';

const api = vi.hoisted(() => ({
  post: vi.fn<(url: string, body: unknown) => Promise<PathResponse>>(),
  get: vi.fn<(url: string) => Promise<unknown>>(),
}));
vi.mock('../../api', () => ({ api }));
const role = vi.hoisted(() => ({ canWrite: true }));
vi.mock('../../contexts/RoleContext', () => ({
  useRole: () => ({ canWrite: role.canWrite }),
}));

describe('PathDiscoveryCard', () => {
  beforeEach(() => {
    role.canWrite = true;
    api.post.mockReset();
    api.post.mockResolvedValue({} as PathResponse);
    api.get.mockResolvedValue({
      capabilities: [{ capability: 'traceroute_tcp_udp', title: 'Traceroute', level: 'full' }],
    });
  });

  it('gives a viewer the reason instead of any control that starts a trace', () => {
    role.canWrite = false;
    render(<PathDiscoveryCard gateway="192.0.2.1" dnsServer="192.0.2.53" />);

    expect(screen.getByTestId('path-discovery-read-only')).toHaveTextContent(/operator role/);
    expect(screen.queryByRole('textbox')).toBeNull();
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('offers ICMP alone, and says why, where the system names no routers for TCP and UDP', async () => {
    api.get.mockResolvedValue({
      capabilities: [{ capability: 'traceroute_tcp_udp', title: 'Traceroute', level: 'none' }],
    });
    const user = userEvent.setup();
    render(<PathDiscoveryCard />);
    expect(await screen.findByText(i18n.t('cards:pathDiscovery.icmpOnly'))).toBeVisible();
    expect(
      screen.queryByRole('combobox', { name: i18n.t('cards:pathDiscovery.protocol') }),
    ).toBeNull();
    await user.click(screen.getByRole('button', { name: i18n.t('cards:pathDiscovery.dns') }));
    await waitFor(() =>
      expect(api.post).toHaveBeenCalledWith(
        '/api/v1/path/path',
        expect.objectContaining({ protocol: 'icmp', port: undefined }),
      ),
    );
  });

  it('posts the typed target with the chosen protocol and port', async () => {
    const user = userEvent.setup();
    render(<PathDiscoveryCard />);
    const trace = screen.getByRole('button', { name: i18n.t('cards:pathDiscovery.trace') });
    expect(trace).toBeDisabled();

    await user.type(
      screen.getByPlaceholderText(i18n.t('cards:pathDiscovery.enterTarget')),
      'example.com',
    );
    await user.selectOptions(
      screen.getByRole('combobox', { name: i18n.t('cards:pathDiscovery.protocol') }),
      'tcp',
    );
    const port = screen.getByPlaceholderText(i18n.t('cards:pathDiscovery.port'));
    await user.clear(port);
    await user.type(port, '443');
    expect(trace).toBeEnabled();
    await user.click(trace);

    await waitFor(() => expect(api.post).toHaveBeenCalledTimes(1));
    expect(api.post).toHaveBeenCalledWith('/api/v1/path/path', {
      source: 'self',
      destination: 'example.com',
      method: 'both',
      protocol: 'tcp',
      port: 443,
    });
  });

  it('a quick target fills the field and traces it over ICMP', async () => {
    const user = userEvent.setup();
    render(<PathDiscoveryCard dnsServer="9.9.9.9" />);
    await user.click(screen.getByRole('button', { name: i18n.t('cards:pathDiscovery.dns') }));

    await waitFor(() => expect(api.post).toHaveBeenCalledTimes(1));
    expect(api.post).toHaveBeenCalledWith(
      '/api/v1/path/path',
      expect.objectContaining({ destination: '9.9.9.9', protocol: 'icmp', port: undefined }),
    );
    expect(screen.getByPlaceholderText(i18n.t('cards:pathDiscovery.enterTarget'))).toHaveValue(
      '9.9.9.9',
    );
  });

  it('shows why a trace failed, keeps it across a rerender and clears it when the target changes', async () => {
    const user = userEvent.setup();
    api.post.mockRejectedValue(
      new ApiError(
        400,
        {
          code: 'invalid_input',
          message: 'Could not resolve nowhere.invalid.',
          hint: 'Check the spelling.',
          field: 'destination',
          requestId: 'R-path',
        },
        null,
      ),
    );
    const { rerender } = render(<PathDiscoveryCard />);
    const input = screen.getByPlaceholderText(i18n.t('cards:pathDiscovery.enterTarget'));
    await user.type(input, 'nowhere.invalid');
    await user.click(screen.getByRole('button', { name: i18n.t('cards:pathDiscovery.trace') }));

    const error = await screen.findByTestId('path-action-error');
    expect(error).toHaveTextContent('Could not resolve nowhere.invalid.');
    expect(error).toHaveTextContent('Check the spelling.');
    expect(error).toHaveTextContent('R-path');

    rerender(<PathDiscoveryCard />);
    expect(screen.getByTestId('path-action-error')).toHaveTextContent('R-path');

    await user.type(input, 'x');
    expect(screen.queryByTestId('path-action-error')).not.toBeInTheDocument();
  });

  it('shows the failure of a quick target next to the new field value', async () => {
    const user = userEvent.setup();
    api.post.mockRejectedValue(
      new ApiError(
        403,
        { code: 'permission_denied', message: 'Raw sockets need privilege.', requestId: 'R-raw' },
        null,
      ),
    );
    render(<PathDiscoveryCard dnsServer="9.9.9.9" />);
    await user.click(screen.getByRole('button', { name: i18n.t('cards:pathDiscovery.dns') }));

    expect(await screen.findByTestId('path-action-error')).toHaveTextContent('R-raw');
  });

  it('shows the route a traced router hop holds toward the target', async () => {
    const user = userEvent.setup();
    api.post.mockResolvedValue({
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
        ],
      },
    });
    render(<PathDiscoveryCard />);
    await user.type(
      screen.getByPlaceholderText(i18n.t('cards:pathDiscovery.enterTarget')),
      '10.51.0.9',
    );
    await user.click(screen.getByRole('button', { name: i18n.t('cards:pathDiscovery.trace') }));

    const route = await screen.findByTestId('l3-hop-route');
    expect(route).toHaveTextContent('Route to 10.51.0.0/16 via 203.0.113.2');
    expect(route).toHaveTextContent('out Gi0/2');
    expect(screen.getAllByTestId('l3-hop-route')).toHaveLength(1);
  });
});
