/**
 * First-run vendor API question (seed#3519): both open on "no" and saving
 * records it, an answered or unreadable vendor is not asked, a refusal stays
 * with its reason, and skipping saves nothing.
 */
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { IntegrationSettingsResponse } from '../../types/generated/integration-settings-response';
import type { IntegrationSettingsUpdate } from '../../types/generated/integration-settings-update';

const UNANSWERED: IntegrationSettingsResponse = {
  choice: 'unanswered',
  endpoint: '',
  hasApiKey: false,
  apiKeyNeedsReentry: false,
};
const MERAKI = '/api/v1/integrations/meraki';
const PALOALTO = '/api/v1/integrations/paloalto';

let stored: Record<string, IntegrationSettingsResponse | Error>;
let refusal: Error | null = null;
const puts: { path: string; body: IntegrationSettingsUpdate }[] = [];

vi.mock('../../api', () => ({
  api: {
    get: async (path: string): Promise<unknown> => {
      const answer = stored[path];
      if (answer instanceof Error) {
        throw answer;
      }
      return answer;
    },
    put: async (path: string, body: IntegrationSettingsUpdate): Promise<unknown> => {
      puts.push({ path, body });
      if (refusal && body.choice === 'on') {
        throw refusal;
      }
      return { ...UNANSWERED, choice: body.choice };
    },
  },
}));

const { SetupIntegrationsStep } = await import('./SetupIntegrationsStep');

const onDone = vi.fn();

async function show(): Promise<void> {
  render(<SetupIntegrationsStep onDone={onDone} />);
  await waitFor(() => expect(screen.getByTestId('setup-integrations-save')).toBeEnabled());
}

describe('SetupIntegrationsStep', () => {
  beforeEach(() => {
    stored = { [MERAKI]: UNANSWERED, [PALOALTO]: UNANSWERED };
    refusal = null;
    puts.length = 0;
    onDone.mockClear();
  });

  it('opens on no for both and records that answer', async () => {
    const user = userEvent.setup();
    await show();
    expect(screen.getByTestId('integration-meraki-off')).toBeChecked();
    expect(screen.getByTestId('integration-paloalto-off')).toBeChecked();

    await user.click(screen.getByTestId('setup-integrations-save'));
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(puts).toEqual([
      { path: MERAKI, body: { choice: 'off', endpoint: '' } },
      { path: PALOALTO, body: { choice: 'off', endpoint: '' } },
    ]);
  });

  it('keeps a refused vendor on screen with the reason, and drops the saved one', async () => {
    const user = userEvent.setup();
    refusal = Object.assign(new Error('an endpoint is required'), { code: 'invalid_input' });
    await show();
    await user.click(screen.getByTestId('integration-paloalto-on'));
    await user.type(screen.getByTestId('integration-paloalto-key'), 'k3y');
    await user.click(screen.getByTestId('setup-integrations-save'));

    expect(await screen.findByTestId('setup-integration-paloalto-error')).toHaveTextContent(
      'an endpoint is required',
    );
    expect(screen.queryByTestId('integration-meraki-off')).toBeNull();
    expect(onDone).not.toHaveBeenCalled();
    expect(puts[1]?.body).toEqual({ choice: 'on', endpoint: '', apiKey: 'k3y' });
  });

  it('asks only about an undecided vendor, and never stalls on an unreadable one', async () => {
    stored[MERAKI] = new Error('unavailable');
    await show();
    expect(screen.queryByTestId('integration-meraki-off')).toBeNull();
    expect(screen.getByTestId('integration-paloalto-off')).toBeVisible();
    expect(onDone).not.toHaveBeenCalled();
  });

  it('moves straight on when both are answered', async () => {
    stored = {
      [MERAKI]: { ...UNANSWERED, choice: 'on' },
      [PALOALTO]: { ...UNANSWERED, choice: 'off' },
    };
    render(<SetupIntegrationsStep onDone={onDone} />);
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(puts).toEqual([]);
  });

  it('saves nothing when skipped', async () => {
    const user = userEvent.setup();
    await show();
    await user.click(screen.getByTestId('setup-integrations-skip'));
    expect(onDone).toHaveBeenCalledTimes(1);
    expect(puts).toEqual([]);
  });
});
