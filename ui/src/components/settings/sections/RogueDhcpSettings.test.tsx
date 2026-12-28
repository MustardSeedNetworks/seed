import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../../../api/client';
import type {
  KnownDHCPServer,
  RogueDHCPConfigResponse,
} from '../../../types/generated/rogue-dhcp-config-response';
import type { RogueDHCPResponse } from '../../../types/generated/rogue-dhcp-response';
import type { RogueServer } from '../../../types/generated/rogue-servers-response';
import { RogueDhcpSettings } from './RogueDhcpSettings';

const CONFIG = '/api/v1/telemetry/dhcp/rogue/config';

const role = vi.hoisted(() => ({ canWrite: true }));
vi.mock('../../../contexts/RoleContext', () => ({
  useRole: () => ({ canWrite: role.canWrite }),
}));

const api = vi.hoisted(() => ({
  get: vi.fn<(path: string) => Promise<unknown>>(),
  put: vi.fn<(path: string, body: unknown) => Promise<unknown>>(),
}));
vi.mock('../../../api', () => ({ api }));

let config: RogueDHCPConfigResponse;
let state: RogueDHCPResponse;
let servers: RogueServer[];

function found(ip: string, isAuthorized: boolean, mac = `mac of ${ip}`): RogueServer {
  const seen = '2026-12-27T08:05:00Z';
  return {
    ip,
    mac,
    firstSeen: seen,
    lastSeen: seen,
    offerCount: 1,
    isAuthorized,
    isShared: false,
  };
}

function known(address: string, ...hardwareAddresses: string[]): KnownDHCPServer {
  return { address, hardwareAddresses };
}

beforeEach(() => {
  role.canWrite = true;
  config = { enabled: false, knownServers: [], alertOnDetection: true, interface: 'eth0' };
  state = { enabled: false, running: false };
  servers = [];
  api.get
    .mockReset()
    .mockImplementation((path) =>
      Promise.resolve(
        path === CONFIG
          ? config
          : path.endsWith('/servers')
            ? { servers, rogueCount: 0, authorizedCount: 0 }
            : state,
      ),
    );
  api.put.mockReset().mockImplementation((_path, body) => {
    config = { ...config, ...(body as RogueDHCPConfigResponse) };
    state = { enabled: config.enabled, running: config.enabled };
    return Promise.resolve(config);
  });
});

async function renderOpened(): Promise<void> {
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <RogueDhcpSettings />
    </QueryClientProvider>,
  );
  await userEvent.click(await screen.findByRole('button', { name: /rogue dhcp detection/i }));
}

const enabled = (): HTMLElement => screen.getByRole('checkbox', { name: /look for rogue/i });

describe('RogueDhcpSettings', () => {
  it('turns the detection on with its known servers, and shows that it runs', async () => {
    await renderOpened();
    expect(await screen.findByTestId('rogue-dhcp-state')).toHaveTextContent('off');
    await waitFor(() => expect(enabled()).toBeEnabled());
    expect(screen.getByTestId('rogue-dhcp-save')).toBeDisabled();

    await userEvent.click(enabled());
    await userEvent.type(screen.getByLabelText('Known DHCP server'), '192.0.2.1');
    await userEvent.type(screen.getByLabelText(/^MAC addresses/), '02-00-00-00-00-AB');
    await userEvent.click(screen.getByRole('button', { name: 'Add server' }));
    await userEvent.click(screen.getByTestId('rogue-dhcp-save'));

    expect(api.put).toHaveBeenCalledWith(CONFIG, {
      enabled: true,
      knownServers: [known('192.0.2.1', '02:00:00:00:00:ab')],
      alertOnDetection: true,
    });
    await waitFor(() =>
      expect(screen.getByTestId('rogue-dhcp-state')).toHaveTextContent('runs on eth0'),
    );
  });

  it('says why the detection does not run although it is on', async () => {
    config.enabled = true;
    state = { enabled: true, running: false, error: 'Nobody approved eth0.', hint: 'Approve it.' };
    await renderOpened();

    const reason = await screen.findByTestId('rogue-dhcp-not-running');
    expect(reason).toHaveTextContent('Nobody approved eth0.');
    expect(reason).toHaveTextContent('Approve it.');
  });

  it('lists what it found, unknown servers first, and takes one into the known servers', async () => {
    config = { ...config, enabled: true, knownServers: [known('192.0.2.1')] };
    state = { enabled: true, running: true };
    servers = [found('192.0.2.1', true), found('192.0.2.66', false)];
    await renderOpened();

    const list = await screen.findByTestId('rogue-dhcp-found');
    expect(list.children[0]).toHaveTextContent(/192\.0\.2\.66 \(not in your list\).*mac of 192/);
    expect(list.children[1]).toHaveTextContent('192.0.2.1 (address in your list;');

    await userEvent.click(await screen.findByRole('button', { name: /add 192\.0\.2\.66/i }));
    await userEvent.click(screen.getByTestId('rogue-dhcp-save'));
    expect(api.put).toHaveBeenCalledWith(
      CONFIG,
      expect.objectContaining({
        knownServers: [known('192.0.2.1'), known('192.0.2.66', 'mac of 192.0.2.66')],
      }),
    );
  });

  it('lists the first fifty, unknown servers first, and counts the rest', async () => {
    servers = [
      found('192.0.2.200', true),
      ...Array.from({ length: 52 }, (_, i) => found(`192.0.2.${i + 1}`, false)),
    ];
    await renderOpened();

    const list = await screen.findByTestId('rogue-dhcp-found');
    expect(list.children).toHaveLength(51);
    expect(list.lastElementChild).toHaveTextContent('and 3 more');
    expect(list).not.toHaveTextContent('192.0.2.200');
  });

  it.each([
    ['runs', { enabled: true, running: true }, 1],
    ['is off', { enabled: false, running: false }, 0],
    ['cannot listen', { enabled: true, running: false, error: 'No.' }, 0],
  ])('says that nothing was found only while it listens: %s', async (_, now, shown) => {
    config.enabled = now.enabled;
    state = now;
    await renderOpened();
    await waitFor(() =>
      expect(screen.queryAllByTestId(/^rogue-dhcp-(state|not-running)$/)).toHaveLength(1),
    );
    await waitFor(() =>
      expect(screen.queryAllByTestId('rogue-dhcp-none-found')).toHaveLength(shown),
    );
  });

  describe('with two devices on a known address', () => {
    const [MINE, OTHER] = ['00:00:5e:00:01:0a', '02:00:00:00:00:66'];
    const choice = (mac: string, answer: 'Mine' | 'Not mine'): HTMLElement =>
      within(screen.getByRole('group', { name: new RegExp(mac) })).getByRole('radio', {
        name: answer,
      });

    beforeEach(() => {
      config = { ...config, enabled: true, knownServers: [known('192.0.2.1')] };
      state = { enabled: true, running: true };
      servers = [MINE, OTHER].map((mac) => ({ ...found('192.0.2.1', true, mac), isShared: true }));
    });

    it('says so, and keeps the one that is mine', async () => {
      await renderOpened();
      expect(await screen.findByTestId('rogue-dhcp-shared')).toHaveTextContent(
        '2 devices offer addresses as 192.0.2.1.',
      );
      expect(screen.getAllByText(/any device can send with one/)).toHaveLength(1);
      expect(screen.getByTestId('rogue-dhcp-known')).toHaveTextContent('compares only the IP');
      expect(choice(MINE, 'Mine')).not.toBeChecked();
      expect(choice(OTHER, 'Not mine')).not.toBeChecked();

      await userEvent.click(choice(MINE, 'Mine'));
      expect(choice(OTHER, 'Not mine')).toBeChecked();
      await userEvent.click(screen.getByTestId('rogue-dhcp-save'));
      expect(api.put).toHaveBeenCalledWith(
        CONFIG,
        expect.objectContaining({ knownServers: [known('192.0.2.1', MINE)] }),
      );
    });

    it('does not save that one is not mine while the entry lets every device through', async () => {
      await renderOpened();
      await screen.findByTestId('rogue-dhcp-shared');
      await userEvent.click(choice(OTHER, 'Not mine'));
      expect(screen.getByTestId('rogue-dhcp-undecided')).toHaveTextContent('192.0.2.1');
      expect(screen.getByTestId('rogue-dhcp-save')).toBeDisabled();

      await userEvent.click(choice(MINE, 'Not mine'));
      expect(screen.queryByTestId('rogue-dhcp-undecided')).toBeNull();
      await userEvent.click(screen.getByTestId('rogue-dhcp-save'));
      expect(api.put).toHaveBeenCalledWith(CONFIG, expect.objectContaining({ knownServers: [] }));
    });

    it('lists them before any number of unknown servers', async () => {
      servers = [
        ...Array.from({ length: 60 }, (_, i) => found(`10.0.0.${i + 1}`, false)),
        ...servers,
      ];
      await renderOpened();
      const list = await screen.findByTestId('rogue-dhcp-found');
      expect(list.children[0]).toHaveTextContent(MINE);
      expect(list.children[1]).toHaveTextContent(OTHER);
    });

    it('can take one back after calling all of them not mine', async () => {
      await renderOpened();
      await screen.findByTestId('rogue-dhcp-shared');
      await userEvent.click(choice(MINE, 'Not mine'));
      await userEvent.click(choice(OTHER, 'Not mine'));
      expect(screen.queryByRole('radio')).toBeNull();

      await userEvent.click(
        screen.getByRole('button', { name: `Add 192.0.2.1 with ${MINE} to the known servers` }),
      );
      expect(choice(OTHER, 'Not mine')).toBeChecked();
      await userEvent.click(screen.getByTestId('rogue-dhcp-save'));
      expect(api.put).toHaveBeenCalledWith(
        CONFIG,
        expect.objectContaining({ knownServers: [known('192.0.2.1', MINE)] }),
      );
    });

    it('takes both redundant routers', async () => {
      await renderOpened();
      await screen.findByTestId('rogue-dhcp-shared');
      await userEvent.click(choice(MINE, 'Mine'));
      await userEvent.click(choice(OTHER, 'Mine'));
      await userEvent.click(screen.getByTestId('rogue-dhcp-save'));
      expect(api.put).toHaveBeenCalledWith(
        CONFIG,
        expect.objectContaining({ knownServers: [known('192.0.2.1', MINE, OTHER)] }),
      );
    });

    it('names a device with another hardware address than the saved one', async () => {
      config.knownServers = [known('192.0.2.1', MINE)];
      servers = [found('192.0.2.1', true, MINE), found('192.0.2.1', false, OTHER)];
      await renderOpened();
      const list = await screen.findByTestId('rogue-dhcp-found');
      await waitFor(() =>
        expect(list.children[0]).toHaveTextContent(/another MAC address.*02:00:00:00:00:66/),
      );
      expect(list.children[1]).toHaveTextContent('(in your list)');
      expect(screen.queryByTestId('rogue-dhcp-shared')).toBeNull();
    });

    it('shows a viewer the warning and no choice', async () => {
      role.canWrite = false;
      await renderOpened();
      expect(await screen.findByTestId('rogue-dhcp-shared')).toBeVisible();
      expect(screen.queryByRole('radio')).toBeNull();
    });
  });

  it('does not add a server with a hardware address that is none', async () => {
    await renderOpened();
    await waitFor(() => expect(enabled()).toBeEnabled());
    await userEvent.type(screen.getByLabelText('Known DHCP server'), '192.0.2.1');
    await userEvent.type(screen.getByLabelText(/^MAC addresses/), '02:00:00:00:00:01, router');
    await userEvent.click(screen.getByRole('button', { name: 'Add server' }));
    expect(screen.queryByTestId('rogue-dhcp-known')).toBeNull();
    expect(screen.getByLabelText(/^MAC addresses/)).toBeInvalid();
  });

  it('removes the last known server', async () => {
    config.knownServers = [known('192.0.2.1')];
    await renderOpened();
    await userEvent.click(
      await screen.findByRole('button', { name: 'Remove DHCP server 192.0.2.1' }),
    );
    await userEvent.click(screen.getByTestId('rogue-dhcp-save'));

    expect(api.put).toHaveBeenCalledWith(CONFIG, expect.objectContaining({ knownServers: [] }));
  });

  it.each(['router', '192.0.2.1'])('does not add %s', async (server) => {
    config.knownServers = [known('192.0.2.1')];
    await renderOpened();
    await waitFor(() => expect(enabled()).toBeEnabled());
    await userEvent.type(screen.getByLabelText('Known DHCP server'), server);
    await userEvent.click(screen.getByRole('button', { name: 'Add server' }));

    expect(screen.getByTestId('rogue-dhcp-known').children).toHaveLength(1);
    expect(screen.getByLabelText('Known DHCP server')).toBeInvalid();
  });

  it('keeps the change when the save fails, and says why', async () => {
    api.put.mockRejectedValue(
      new ApiError(
        500,
        { code: 'internal', message: 'Not saved.', hint: 'Retry.', requestId: 'R' },
        null,
      ),
    );
    await renderOpened();
    await waitFor(() => expect(enabled()).toBeEnabled());
    await userEvent.click(enabled());
    await userEvent.click(screen.getByTestId('rogue-dhcp-save'));

    expect(await screen.findByTestId('rogue-dhcp-action-error')).toHaveTextContent('Not saved.');
    expect(enabled()).toBeChecked();
    expect(screen.getByTestId('rogue-dhcp-save')).toBeEnabled();
  });

  it('shows a viewer the settings and the state, and nothing to change them', async () => {
    role.canWrite = false;
    config = { ...config, enabled: true, knownServers: [known('192.0.2.1')] };
    state = { enabled: true, running: true };
    servers = [found('192.0.2.66', false)];
    await renderOpened();

    expect(await screen.findByTestId('rogue-dhcp-found')).toHaveTextContent('192.0.2.66');
    expect(screen.queryByRole('button', { name: /to the known servers/ })).toBeNull();
    expect(await screen.findByTestId('rogue-dhcp-state')).toHaveTextContent('runs on eth0');
    await waitFor(() => expect(enabled()).toBeChecked());
    expect(enabled()).toBeDisabled();
    expect(screen.getByText('192.0.2.1')).toBeVisible();
    expect(screen.getByRole('button', { name: /operator role required/ })).toBeVisible();
    expect(screen.queryByTestId('rogue-dhcp-save')).toBeNull();
    expect(screen.queryByRole('textbox')).toBeNull();
  });
});
