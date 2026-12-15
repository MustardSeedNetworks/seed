/**
 * RecoveryForm.failures.test.tsx — a refused recovery shows why and what next.
 */
import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { RecoveryForm } from './RecoveryForm';

const PASSWORD = 'Correct-Horse-9!';

/** A token is outstanding, so the page shows the reset form. */
const TOKEN_STEP: HostStep = {
  file: '/var/lib/seed/.recovery-token',
  command: 'sudo cat /var/lib/seed/.recovery-token',
  shell: 'posix',
};

beforeEach(async () => {
  await i18n.changeLanguage('en');
  vi.spyOn(globalThis, 'fetch').mockImplementation((async (url: string) =>
    url.endsWith('/api/v1/recovery/complete')
      ? new Response(
          JSON.stringify({
            code: 'precondition',
            message: 'The recovery token has expired.',
            hint: 'Create the trigger file again.',
            requestId: 'REQ-REC',
          }),
          { status: 422, headers: { 'Content-Type': 'application/json' } },
        )
      : new Response('null', { status: 404 })) as unknown as typeof fetch);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('RecoveryForm — refused recovery', () => {
  it('renders the message, hint and request id until the input changes', async () => {
    const user = userEvent.setup();
    const onRecoveryComplete = vi.fn();
    render(
      <RecoveryForm
        onRecoveryComplete={onRecoveryComplete}
        onBackToLogin={() => {}}
        tokenStep={TOKEN_STEP}
      />,
    );

    const token = screen.getByLabelText(/token/i);
    await user.type(token, 'abc123');
    await user.type(screen.getByLabelText(/^new password/i), PASSWORD);
    await user.type(screen.getByLabelText(/confirm/i), PASSWORD);
    await user.click(screen.getByRole('button', { name: /reset|recover|complete/i }));

    const box = await screen.findByTestId('recovery-action-error');
    expect(box).toHaveTextContent('The recovery token has expired.');
    expect(box).toHaveTextContent('Create the trigger file again.');
    expect(box).toHaveTextContent('REQ-REC');
    expect(onRecoveryComplete).not.toHaveBeenCalled();

    await user.type(token, 'x');
    expect(screen.queryByTestId('recovery-action-error')).not.toBeInTheDocument();
  });
});
