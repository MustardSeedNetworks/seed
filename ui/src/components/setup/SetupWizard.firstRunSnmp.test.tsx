/**
 * SetupWizard.firstRunSnmp.test.tsx — the first-run SNMP community step (#2722).
 *
 * The last unbuilt clause of the owner's "scan by default" decision (#2674).
 * Discovery resolves its SNMP credentials from the vault per scan
 * (`internal/discovery/snmp_credentials.go`), and nothing else in the UI ever
 * writes to it, so a fresh install profiles nothing until a community exists.
 *
 * What these pin is the shape of the offer, not the wording: setup does not
 * finish behind the operator's back, saving reaches the vault endpoint,
 * skipping reaches nothing, and a failed save is never a dead end.
 */
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, api } from '../../api';
import i18n from '../../i18n';
import { SetupWizard } from './SetupWizard';

const PASSWORD = 'Correct-Horse-9!';

function renderWizard(overrides: { onComplete?: () => void } = {}) {
  const onComplete = overrides.onComplete ?? vi.fn();
  const onLogin = vi.fn(async () => ({ status: 'ok' }) as const);
  render(
    <SetupWizard
      onComplete={onComplete}
      onLogin={onLogin}
      status={{
        needsSetup: true,
        defaultUsername: 'admin',
        setupCodeStep: {
          file: '/var/lib/seed/setup/setup-code',
          command: 'sudo cat /var/lib/seed/setup/setup-code',
          shell: 'posix',
        },
      }}
    />,
  );
  return { onComplete, onLogin };
}

type User = ReturnType<typeof userEvent.setup>;

/**
 * Enters a value as one paste. Nothing here asserts on individual keystrokes,
 * and typing them re-renders the wizard per character, which on a loaded host
 * is enough to run a test past its timeout (#3502).
 */
async function fill(user: User, field: HTMLElement, value: string): Promise<void> {
  await user.click(field);
  await user.paste(value);
}

/** Fills the password step and submits it; leaves the wizard wherever it lands. */
async function completePasswordStep(user: User): Promise<void> {
  await fill(user, screen.getByLabelText('Setup code*'), 't-1');
  await fill(user, screen.getByLabelText('Password*'), PASSWORD);
  await fill(user, screen.getByLabelText('Confirm Password*'), PASSWORD);
  await user.click(screen.getByRole('button', { name: 'Complete Setup' }));
}

beforeEach(async () => {
  await i18n.changeLanguage('en');
  // The wizard's own probe: /setup/complete on submit.
  vi.spyOn(globalThis, 'fetch').mockImplementation((async () => ({
    ok: true,
    status: 200,
    json: async () => ({ providers: [] }),
  })) as unknown as typeof fetch);
  // An approved interface and an answered EoX feed are not asked about
  // (FirstRunInterfaceStep.test.tsx, FirstRunEoxStep.test.tsx), so leaving
  // the SNMP step here is what finishes setup.
  vi.spyOn(api, 'get').mockImplementation(async (path: string) =>
    path === '/api/v1/interfaces'
      ? { currentInterface: 'eth0', ethernet: [{ name: 'eth0', approved: true }], wifi: [] }
      : { choice: 'off' },
  );
});

afterEach(async () => {
  vi.restoreAllMocks();
  await i18n.changeLanguage('en');
});

describe('SetupWizard — first-run SNMP community', () => {
  it('offers the step instead of finishing setup once the password is set', async () => {
    const user = userEvent.setup();
    const { onComplete, onLogin } = renderWizard();

    await completePasswordStep(user);

    await waitFor(() => {
      expect(screen.getByLabelText('SNMP community string')).toBeInTheDocument();
    });
    expect(onLogin).toHaveBeenCalledWith('admin', PASSWORD);
    expect(onComplete).not.toHaveBeenCalled();
  });

  it('ships the field empty — no default community is ever suggested', async () => {
    const user = userEvent.setup();
    renderWizard();

    await completePasswordStep(user);

    const field = await screen.findByLabelText<HTMLInputElement>('SNMP community string');
    expect(field.value).toBe('');
    expect(field.placeholder).not.toMatch(/public/i);
  });

  it('saves the community to the credential vault, then completes setup', async () => {
    const post = vi.spyOn(api, 'post').mockResolvedValue({ id: 'cred-0123456789ab' });
    const user = userEvent.setup();
    const { onComplete } = renderWizard();

    await completePasswordStep(user);
    await fill(user, await screen.findByLabelText('SNMP community string'), 's3cret-ro');
    await user.click(screen.getByRole('button', { name: 'Save and continue' }));

    await waitFor(() => {
      expect(onComplete).toHaveBeenCalledTimes(1);
    });
    expect(post).toHaveBeenCalledWith(
      '/api/v1/device-credentials',
      expect.objectContaining({ community: 's3cret-ro' }),
    );
  });

  it('skipping completes setup and writes no credential', async () => {
    const post = vi.spyOn(api, 'post');
    const user = userEvent.setup();
    const { onComplete } = renderWizard();

    await completePasswordStep(user);
    await user.click(await screen.findByRole('button', { name: 'Skip for now' }));

    await waitFor(() => {
      expect(onComplete).toHaveBeenCalledTimes(1);
    });
    expect(post).not.toHaveBeenCalled();
  });

  it('renders the step in Spanish, with no English left behind', async () => {
    await i18n.changeLanguage('es');
    const user = userEvent.setup();
    renderWizard();

    await fill(user, screen.getByLabelText('Código de configuración*'), 't-1');
    await fill(user, screen.getByLabelText('Contraseña*'), PASSWORD);
    await fill(user, screen.getByLabelText('Confirmar Contraseña*'), PASSWORD);
    await user.click(screen.getByRole('button', { name: 'Completar Configuración' }));

    expect(await screen.findByLabelText('Cadena de comunidad SNMP')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Guardar y continuar' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Omitir por ahora' })).toBeInTheDocument();
    expect(screen.queryByText(/SNMP community string|Save and continue|Skip for now/)).toBeNull();
  });

  it('a failed save reports the error and still lets the operator move on', async () => {
    vi.spyOn(api, 'post').mockRejectedValue(
      new ApiError(
        503,
        { code: 'unavailable', message: 'The vault is unavailable.', hint: 'Retry shortly.' },
        null,
      ),
    );
    const user = userEvent.setup();
    const { onComplete } = renderWizard();

    await completePasswordStep(user);
    await fill(user, await screen.findByLabelText('SNMP community string'), 's3cret-ro');
    await user.click(screen.getByRole('button', { name: 'Save and continue' }));

    expect(await screen.findByTestId('setup-snmp-action-error')).toHaveTextContent(
      'The vault is unavailable.',
    );
    expect(onComplete).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Skip for now' }));
    await waitFor(() => {
      expect(onComplete).toHaveBeenCalledTimes(1);
    });
  });
});
