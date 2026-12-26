import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { DeviceRetentionResponse } from '../../../../types/generated/device-retention-response';

const mockGet = vi.fn<(path: string) => Promise<DeviceRetentionResponse>>();
vi.mock('../../../../api/client', () => ({
  api: { get: (path: string): Promise<DeviceRetentionResponse> => mockGet(path) },
}));

const { DeviceRetentionNote } = await import('./DeviceRetentionNote');

const none: DeviceRetentionResponse = {
  scanDays: 450,
  networkNotKnown: 0,
  networkNotScanned: 0,
  linkLocalNotKnown: 0,
  notAsked: 0,
};

function show() {
  return render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <DeviceRetentionNote />
    </QueryClientProvider>,
  );
}

describe('DeviceRetentionNote', () => {
  beforeEach(() => {
    mockGet.mockReset();
    mockGet.mockResolvedValue(none);
  });

  it('says after how many scanned days a device goes, and lists only what applies', async () => {
    mockGet.mockResolvedValue({ ...none, networkNotKnown: 2, notAsked: 1 });
    show();
    const note = await screen.findByTestId('device-retention');
    expect(note).toHaveTextContent('450 days');
    expect(note).toHaveTextContent('at least 90 days with scans');
    const notChecked = within(screen.getByTestId('device-retention-not-checked'));
    expect(notChecked.getAllByRole('listitem').map((item) => item.textContent)).toEqual([
      expect.stringContaining('2 devices'),
      expect.stringContaining('1 device '),
    ]);
  });

  it('lists what keeps a silent device, and nothing else when every device is checked', async () => {
    show();
    expect(await screen.findByTestId('device-retention-kept')).toHaveTextContent('has a class');
    expect(screen.getAllByRole('listitem')).toHaveLength(4);
    expect(screen.queryByTestId('device-retention-not-checked')).toBeNull();
  });

  it('says that nothing is deleted when the retention is off', async () => {
    mockGet.mockResolvedValue({ ...none, scanDays: 0 });
    show();
    expect(await screen.findByTestId('device-retention')).toHaveTextContent('keeps every device');
    expect(screen.queryByRole('listitem')).toBeNull();
  });

  it('says when the numbers cannot be read', async () => {
    mockGet.mockRejectedValue(new Error('no answer'));
    show();
    expect(await screen.findByTestId('device-retention-error')).toBeTruthy();
    expect(screen.queryByTestId('device-retention')).toBeNull();
  });

  it('reads them once, as the page around it asks for its status every ten seconds', async () => {
    const { rerender } = show();
    await screen.findByTestId('device-retention');
    vi.useFakeTimers();
    await vi.advanceTimersByTimeAsync(60_000);
    vi.useRealTimers();
    expect(mockGet).toHaveBeenCalledTimes(1);
    expect(mockGet).toHaveBeenCalledWith('/api/v1/security/devices/retention');
    rerender(<div />);
  });
});
