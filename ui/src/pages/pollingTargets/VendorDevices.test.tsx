/**
 * Vendor-reported devices (seed#3519): nothing while an integration is off,
 * and each vendor's own fields once it has been read.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';

const OFF = { devices: [] };
let answers: Record<string, unknown>;
const get = vi.fn(async (path: string): Promise<unknown> => answers[path]);

vi.mock('../../api/client', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  api: { get },
}));

const { VendorDevices } = await import('./VendorDevices');

function show(): void {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <VendorDevices />
    </QueryClientProvider>,
  );
}

describe('VendorDevices', () => {
  beforeEach(() => {
    get.mockClear();
    answers = {
      '/api/v1/integrations/meraki/devices': OFF,
      '/api/v1/integrations/paloalto/devices': OFF,
    };
  });

  it('shows nothing while both integrations are off', async () => {
    show();
    await waitFor(() => expect(get).toHaveBeenCalledTimes(2));
    expect(screen.queryByTestId('vendor-devices-meraki')).toBeNull();
    expect(screen.queryByTestId('vendor-devices-paloalto')).toBeNull();
  });

  it('lists what each vendor reported, naming an unnamed device by its serial', async () => {
    answers = {
      '/api/v1/integrations/meraki/devices': {
        readAt: '2026-12-20T10:00:00Z',
        devices: [
          {
            organizationId: '1',
            organizationName: 'Example Org',
            serial: 'Q2XX-0001',
            model: 'MS250',
            lanIp: '192.0.2.20',
            firmware: 'switch-17',
            status: 'online',
          },
        ],
      },
      '/api/v1/integrations/paloalto/devices': {
        readAt: '2026-12-20T10:00:00Z',
        devices: [
          { serial: '0123', hostname: 'fw-01', managedBy: 'panorama-01', status: 'connected' },
        ],
      },
    };
    show();
    const meraki = within(await screen.findByTestId('vendor-devices-meraki'));
    expect(meraki.getAllByText('Q2XX-0001')).toHaveLength(2);
    expect(meraki.getByText('Example Org')).toBeVisible();
    expect(meraki.getByText('192.0.2.20')).toBeVisible();
    const paloalto = within(await screen.findByTestId('vendor-devices-paloalto'));
    expect(paloalto.getByText('fw-01')).toBeVisible();
    expect(paloalto.getByText('panorama-01')).toBeVisible();
  });

  it("writes the time in Seed's language, not the browser's", async () => {
    const readAt = '2026-12-20T10:00:00Z';
    answers['/api/v1/integrations/meraki/devices'] = { readAt, devices: [{ serial: 'Q2XX-0001' }] };
    await i18n.changeLanguage('es');
    try {
      show();
      const meraki = await screen.findByTestId('vendor-devices-meraki');
      expect(meraki).toHaveTextContent(new Date(readAt).toLocaleString('es'));
    } finally {
      await i18n.changeLanguage('en');
    }
  });
});
