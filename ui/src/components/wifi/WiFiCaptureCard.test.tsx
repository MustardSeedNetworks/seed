/**
 * The capture takes a Wi-Fi card off its network, so what the card says before
 * and after matters: which network goes, why a card cannot be used, and what to
 * do about a card that stayed off.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/client';
import type { WiFiCaptureResponse } from '../../types/generated/wifi-capture-response';
import { WiFiCaptureCard } from './WiFiCaptureCard';

const get = vi.fn<(path: string) => Promise<unknown>>();
const post = vi.fn<(path: string, body?: unknown) => Promise<unknown>>();
vi.mock('../../api/client', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  api: {
    get: (path: string): Promise<unknown> => get(path),
    post: (path: string, body?: unknown): Promise<unknown> => post(path, body),
  },
}));

const session = { canWrite: true, licensed: true };
vi.mock('../../contexts/RoleContext', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useRole: () => ({ canWrite: session.canWrite }),
}));
vi.mock('../../contexts/LicenseContext', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useLicense: () => ({ loading: false, hasFeature: () => session.licensed }),
}));

const off: WiFiCaptureResponse = {
  supported: true,
  state: 'off',
  restoreCommand: 'sudo seed interface restore-wifi',
  cards: [{ name: 'wlan0', network: 'office' }],
};

function show(capture: WiFiCaptureResponse): QueryClient {
  get.mockResolvedValue(capture);
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <WiFiCaptureCard />
    </QueryClientProvider>,
  );
  return client;
}

describe('WiFiCaptureCard', () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    session.canWrite = true;
    session.licensed = true;
  });

  it('names the network that disconnects, and starts only once confirmed', async () => {
    const user = userEvent.setup();
    show(off);
    await user.click(await screen.findByTestId('wifi-capture-start'));
    expect(screen.getByTestId('wifi-capture-consequence')).toHaveTextContent(
      'wlan0 disconnects from office',
    );
    expect(post).not.toHaveBeenCalled();

    const on: WiFiCaptureResponse = { ...off, state: 'on', card: 'wlan0' };
    post.mockImplementation(() => {
      get.mockResolvedValue(on);
      return Promise.resolve(on);
    });
    const [confirm] = screen
      .getAllByRole('button', { name: 'Start capture' })
      .filter((button) => button.dataset.testid !== 'wifi-capture-start');
    await user.click(confirm as HTMLElement);
    expect(post).toHaveBeenCalledWith('/api/v1/wifi/capture/start', { card: 'wlan0' });
    expect(await screen.findByTestId('wifi-capture-state')).toHaveTextContent('wlan0');

    await user.click(await screen.findByTestId('wifi-capture-stop'));
    expect(post).toHaveBeenLastCalledWith('/api/v1/wifi/capture/stop', undefined);
  });

  it('shows why the server refused', async () => {
    const user = userEvent.setup();
    show(off);
    post.mockRejectedValue(
      new ApiError(
        409,
        {
          code: 'conflict',
          message: 'Another program has a Wi-Fi interface called seedmon0.',
          hint: 'Remove it with `sudo iw dev seedmon0 del`.',
        },
        null,
      ),
    );
    await user.click(await screen.findByTestId('wifi-capture-start'));
    await user.click(
      screen.getAllByRole('button', { name: 'Start capture' }).at(-1) as HTMLElement,
    );
    expect(await screen.findByTestId('wifi-capture-action-error')).toHaveTextContent(
      'sudo iw dev seedmon0 del',
    );
  });

  it.each([
    ['own_connection', 'You are connected to Seed over wlan0'],
    ['unknown_connection', 'cannot tell whether your connection runs over wlan0'],
    ['connected', 'only on a Wi-Fi card that is not connected, and wlan0 is on a network'],
    ['not_approved', 'No administrator has approved wlan0'],
  ] as const)('does not offer a card refused as %s', async (refusal, text) => {
    show({ ...off, cards: [{ name: 'wlan0', refusal }] });
    expect(await screen.findByTestId('wifi-capture-refusal')).toHaveTextContent(text);
    expect(screen.getByTestId('wifi-capture-start')).toBeDisabled();
  });

  it('takes the question back when the card joins a network meanwhile', async () => {
    const user = userEvent.setup();
    const client = show({ ...off, cards: [{ name: 'wlan0' }] });
    await user.click(await screen.findByTestId('wifi-capture-start'));
    expect(screen.getByTestId('wifi-capture-consequence')).toHaveTextContent('cannot join');

    get.mockResolvedValue({
      ...off,
      cards: [{ name: 'wlan0', network: 'office', refusal: 'connected' }],
    });
    await client.invalidateQueries();
    expect(await screen.findByTestId('wifi-capture-refusal')).toBeInTheDocument();
    expect(screen.queryByTestId('wifi-capture-consequence')).not.toBeInTheDocument();

    get.mockResolvedValue({ ...off, cards: [{ name: 'wlan0' }] });
    await client.invalidateQueries();
    await waitFor(() => expect(screen.getByTestId('wifi-capture-start')).toBeEnabled());
    expect(screen.queryByTestId('wifi-capture-consequence')).not.toBeInTheDocument();
  });

  it('starts from the card that can be used', async () => {
    show({ ...off, cards: [{ name: 'wlan0', refusal: 'own_connection' }, { name: 'wlan1' }] });
    expect(await screen.findByTestId('wifi-capture-select')).toHaveValue('wlan1');
    expect(screen.getByTestId('wifi-capture-start')).toBeEnabled();
  });

  it('says why a capture stayed off after a restart', async () => {
    show({ ...off, card: 'wlan0', problem: 'uplink' });
    expect(await screen.findByTestId('wifi-capture-problem')).toHaveTextContent(
      'reaches its network over wlan0',
    );
  });

  it.each([
    ['switched_on', /three captures in a row, .*switched wlan0 on, .*NetworkManager/],
    ['radio_busy', /another program .* used the radio of wlan0/],
  ] as const)('says that something else cut the captures short: %s', async (problem, text) => {
    show({ ...off, card: 'wlan0', problem });
    expect(await screen.findByTestId('wifi-capture-problem')).toHaveTextContent(text);
    expect(screen.getByTestId('wifi-capture-start')).toBeEnabled();
  });

  it('says that the card joined a network', async () => {
    show({ ...off, card: 'wlan0', problem: 'connected' });
    expect(await screen.findByTestId('wifi-capture-problem')).toHaveTextContent(
      /wlan0 is on a network .*second Wi-Fi adapter/,
    );
  });

  it('says that a capture was ended on the host', async () => {
    show({ ...off, card: 'wlan0', problem: 'removed' });
    expect(await screen.findByTestId('wifi-capture-problem')).toHaveTextContent(
      /capture on wlan0 ended .*seed interface restore-wifi/,
    );
    expect(screen.getByTestId('wifi-capture-start')).toBeEnabled();
  });

  it('shows the capture off while Stop still waits, and then what went wrong', async () => {
    const client = show({ ...off, state: 'on', card: 'wlan0' });
    let answer: (error: Error) => void = () => undefined;
    post.mockReturnValue(
      new Promise((_, reject) => {
        answer = reject;
      }),
    );
    await userEvent.click(await screen.findByTestId('wifi-capture-stop'));
    expect(screen.getByTestId('wifi-capture-stop')).toBeDisabled();

    get.mockResolvedValue(off);
    await client.invalidateQueries();
    expect(await screen.findByTestId('wifi-capture-start')).toBeInTheDocument();

    answer(
      new ApiError(
        500,
        { code: 'internal', message: 'Seed could not save that it is off.' },
        undefined,
      ),
    );
    expect(await screen.findByTestId('wifi-capture-action-error')).toHaveTextContent(
      'Seed could not save that it is off.',
    );
  });

  it('gives the command for a card that is still off its network', async () => {
    show({ ...off, card: 'wlan0', problem: 'not_given_back' });
    expect(await screen.findByTestId('wifi-capture-restore-command')).toHaveTextContent(
      'sudo seed interface restore-wifi',
    );
    post.mockResolvedValue(off);
    await userEvent.click(screen.getByRole('button', { name: 'Give the card back' }));
    expect(post).toHaveBeenCalledWith('/api/v1/wifi/capture/stop', undefined);
  });

  it('asks about a card on no network without naming one', async () => {
    show({ ...off, cards: [{ name: 'wlan0' }] });
    await userEvent.click(await screen.findByTestId('wifi-capture-start'));
    expect(screen.getByRole('dialog')).toHaveTextContent('Start a capture on wlan0?');
  });

  it('lets a card come back after the license ended', async () => {
    session.licensed = false;
    show({ ...off, state: 'on', card: 'wlan0' });
    expect(await screen.findByTestId('wifi-capture-stop')).toBeEnabled();
  });

  it('offers a viewer no controls', async () => {
    session.canWrite = false;
    show(off);
    expect(await screen.findByTestId('wifi-capture-state')).toBeInTheDocument();
    expect(screen.queryByTestId('wifi-capture-start')).not.toBeInTheDocument();
  });

  it('is absent where Seed cannot capture', async () => {
    show({ ...off, supported: false, cards: [] });
    await waitFor(() => expect(get).toHaveBeenCalled());
    expect(screen.queryByTestId('wifi-capture-card')).not.toBeInTheDocument();
  });
});
