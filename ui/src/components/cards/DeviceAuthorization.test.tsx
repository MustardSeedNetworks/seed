import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/client';
import i18n from '../../i18n';

const mockGet = vi.fn<(path: string) => Promise<unknown>>();
const mockPut = vi.fn<(path: string, body?: unknown) => Promise<unknown>>();
vi.mock('../../api', () => ({
  api: {
    get: (p: string): Promise<unknown> => mockGet(p),
    put: (p: string, b?: unknown): Promise<unknown> => mockPut(p, b),
  },
}));

let canWrite = true;
vi.mock('../../contexts/RoleContext', () => ({
  useRole: () => ({ canWrite }),
}));

const { DeviceAuthorizationControl, DeviceClassPill } = await import('./DeviceAuthorization');

const MAC = '00:1B:21:AA:BB:01';
let stored: string | null = null;

function renderDevice(writer = true): void {
  canWrite = writer;
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      {/* The list may spell the address in either case; the server stores upper. */}
      <DeviceClassPill mac={MAC.toLowerCase()} />
      <DeviceAuthorizationControl mac={MAC} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  stored = null;
  mockGet.mockReset();
  mockPut.mockReset();
  mockGet.mockImplementation(async () => ({
    authorizations: stored
      ? [{ mac: MAC, class: stored, setBy: 'alice', setAt: '2026-12-21T09:00:00Z' }]
      : [],
  }));
  mockPut.mockImplementation(async (_path, body) => {
    stored = (body as { class: string }).class;
    return { mac: MAC, class: stored, setBy: 'alice', setAt: '2026-12-21T09:00:00Z' };
  });
});

afterEach(async () => {
  await i18n.changeLanguage('en');
});

describe('DeviceAuthorization', () => {
  it('sets a class and shows it beside the device', async () => {
    const user = userEvent.setup();
    renderDevice();
    const select = await screen.findByRole('combobox', { name: 'Authorization' });
    await waitFor(() => expect(select).toBeEnabled());
    expect(select).toHaveValue('unknown');
    expect(screen.queryByTestId('device-class')).not.toBeInTheDocument();

    await user.selectOptions(select, 'unauthorized');

    expect(await screen.findByTestId('device-class')).toHaveTextContent('Unauthorized');
    expect(mockPut).toHaveBeenCalledExactlyOnceWith(
      `/api/v1/security/devices/${encodeURIComponent(MAC)}/authorization`,
      { class: 'unauthorized' },
    );
    await waitFor(() => expect(select).toHaveValue('unauthorized'));
    expect(screen.getByText(/This device must not be here/)).toBeInTheDocument();
  });

  it('keeps the stored class and says why when a save fails', async () => {
    const user = userEvent.setup();
    stored = 'authorized';
    mockPut.mockRejectedValue(
      new ApiError(500, { message: 'Failed to save the device class', code: 'internal' }, null),
    );
    renderDevice();
    const select = await screen.findByRole('combobox', { name: 'Authorization' });
    await waitFor(() => expect(select).toHaveValue('authorized'));

    await user.selectOptions(select, 'flagged');

    expect(await screen.findByTestId('device-authorization-save-error')).toHaveTextContent(
      'Failed to save the device class',
    );
    expect(select).toHaveValue('authorized');
  });

  it('shows a viewer the class and its meaning but no control, in Spanish', async () => {
    await i18n.changeLanguage('es');
    stored = 'flagged';
    renderDevice(false);
    expect(await screen.findByTestId('device-class')).toHaveTextContent('Marcado');
    expect(screen.getByTestId('device-authorization-meaning')).toHaveTextContent(
      'como advertencia mientras está en la red',
    );
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
  });
});
