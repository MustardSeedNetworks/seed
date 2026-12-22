/**
 * Vendor management API settings (seed#3519): an unanswered vendor is said to
 * be off, a stored key is never shown and is kept or removed only on request,
 * a key Seed can no longer read is asked for again, and the last read's
 * failure is shown as the server gave it.
 */
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { IntegrationSettingsResponse } from '../../../types/generated/integration-settings-response';
import type { IntegrationSettingsUpdate } from '../../../types/generated/integration-settings-update';

let meraki: IntegrationSettingsResponse;
const puts: { path: string; body: IntegrationSettingsUpdate }[] = [];

vi.mock('../../../api', () => ({
  api: {
    get: async (path: string): Promise<IntegrationSettingsResponse> =>
      path.endsWith('/meraki')
        ? meraki
        : { choice: 'unanswered', endpoint: '', hasApiKey: false, apiKeyNeedsReentry: false },
    put: async (
      path: string,
      body: IntegrationSettingsUpdate,
    ): Promise<IntegrationSettingsResponse> => {
      puts.push({ path, body });
      return {
        choice: body.choice,
        endpoint: body.endpoint ?? '',
        hasApiKey: !body.clearApiKey,
        apiKeyNeedsReentry: false,
      };
    },
  },
}));

const { VendorIntegrationSettings } = await import('./VendorIntegrationSettings');

async function open(user: ReturnType<typeof userEvent.setup>): Promise<void> {
  render(<VendorIntegrationSettings />);
  await user.click(screen.getByText('Vendor management APIs'));
  await waitFor(() => expect(screen.getByTestId('integration-meraki-save')).toBeEnabled());
}

describe('VendorIntegrationSettings', () => {
  beforeEach(() => {
    puts.length = 0;
    meraki = {
      choice: 'on',
      endpoint: 'https://api.meraki.com/api/v1',
      hasApiKey: true,
      apiKeyNeedsReentry: false,
      lastAttempt: '2026-12-20T10:00:00Z',
      lastError: 'the API key was refused',
    };
  });

  it('says an unanswered vendor is off and shows no address or key field for it', async () => {
    const user = userEvent.setup();
    await open(user);
    const section = within(screen.getByTestId('integration-paloalto'));
    expect(section.getByTestId('integration-paloalto-unanswered')).toBeVisible();
    expect(section.getByTestId('integration-paloalto-off')).toBeChecked();
    expect(section.queryByTestId('integration-paloalto-key')).toBeNull();
  });

  it('asks again for a key Seed can no longer read, until one is typed', async () => {
    meraki = { ...meraki, apiKeyNeedsReentry: true };
    const user = userEvent.setup();
    await open(user);
    expect(screen.getByText(/can no longer read the stored value/i)).toBeVisible();
    await user.type(screen.getByTestId('integration-meraki-key'), 'new-key');
    expect(screen.queryByText(/can no longer read the stored value/i)).toBeNull();
  });

  it('keeps the stored key unless a new one is typed, and removes it on request', async () => {
    const user = userEvent.setup();
    await open(user);
    expect(screen.getByTestId('integration-meraki-key')).toHaveValue('');
    expect(screen.getByTestId('integration-meraki-last-error')).toHaveTextContent(
      'the API key was refused',
    );

    await user.click(screen.getByTestId('integration-meraki-save'));
    await waitFor(() => expect(puts).toHaveLength(1));
    expect(puts[0]).toEqual({
      path: '/api/v1/integrations/meraki',
      body: { choice: 'on', endpoint: 'https://api.meraki.com/api/v1' },
    });

    await user.click(screen.getByTestId('integration-meraki-off'));
    await user.click(screen.getByTestId('integration-meraki-clear-key'));
    await user.click(screen.getByTestId('integration-meraki-save'));
    await waitFor(() => expect(puts).toHaveLength(2));
    expect(puts[1]?.body).toMatchObject({ choice: 'off', clearApiKey: true });
  });
});
