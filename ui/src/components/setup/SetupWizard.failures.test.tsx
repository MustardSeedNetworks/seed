/**
 * SetupWizard.failures.test.tsx — a failed setup says what happened and what to do.
 *
 * The wizard used to read every non-JSON answer as "Network error". A proxy's
 * HTML page or a 502 now reads as what it is, and the server's own message,
 * next step and request id show inside `setup-action-error` until the operator
 * edits what failed.
 */
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { SetupWizard } from './SetupWizard';

const PASSWORD = 'Correct-Horse-9!';

let setupAnswer: () => Response;

beforeEach(async () => {
  await i18n.changeLanguage('en');
  vi.spyOn(globalThis, 'fetch').mockImplementation((async (url: string) =>
    url.endsWith('/api/v1/setup/complete')
      ? setupAnswer()
      : new Response(JSON.stringify({ providers: [] }), {
          status: 200,
        })) as unknown as typeof fetch);
});

afterEach(() => {
  vi.restoreAllMocks();
});

async function submit(user: ReturnType<typeof userEvent.setup>, onLogin = vi.fn()): Promise<void> {
  render(
    <SetupWizard
      onComplete={vi.fn()}
      onLogin={onLogin}
      status={{
        needsSetup: true,
        defaultUsername: 'admin',
        setupCodeStep: {
          file: '/var/lib/seed/setup-code',
          command: 'sudo cat /var/lib/seed/setup-code',
          shell: 'posix',
        },
      }}
    />,
  );
  await user.type(screen.getByLabelText('Setup code*'), 'wrong-token');
  await user.type(screen.getByLabelText('Password*'), PASSWORD);
  await user.type(screen.getByLabelText('Confirm Password*'), PASSWORD);
  await user.click(screen.getByRole('button', { name: 'Complete Setup' }));
}

describe('SetupWizard — failed setup', () => {
  it("shows the server's message, hint and request id, and keeps them until an input changes", async () => {
    setupAnswer = () =>
      new Response(
        JSON.stringify({
          code: 'precondition',
          message: 'Invalid setup code.',
          hint: 'Copy the code from `/var/lib/seed/setup-code`.',
          requestId: 'REQ-SETUP',
        }),
        { status: 422, headers: { 'Content-Type': 'application/json' } },
      );
    const user = userEvent.setup();
    await submit(user);

    const box = await screen.findByTestId('setup-action-error');
    expect(box).toHaveTextContent('Invalid setup code.');
    expect(box).toHaveTextContent('/var/lib/seed/setup-code');
    expect(box).toHaveTextContent('REQ-SETUP');

    await user.type(screen.getByLabelText('Setup code*'), 'x');
    expect(screen.queryByTestId('setup-action-error')).not.toBeInTheDocument();
  });

  it('reads a proxy HTML 502 as a 502, not as a network error', async () => {
    setupAnswer = () =>
      new Response('<html><body>Bad Gateway</body></html>', {
        status: 502,
        statusText: 'Bad Gateway',
      });
    await submit(userEvent.setup());

    const box = await screen.findByTestId('setup-action-error');
    expect(box).toHaveTextContent('502');
    expect(box).not.toHaveTextContent('Network error');
  });

  it('explains a sign-in that fails after setup succeeded, with the reason', async () => {
    setupAnswer = () => new Response('{}', { status: 200 });
    const onLogin = vi.fn(async () => ({
      status: 'error' as const,
      reason: 'unavailable' as const,
      error: { message: 'The server did not respond.', hint: 'Try again.', requestId: 'REQ-L' },
    }));
    await submit(userEvent.setup(), onLogin);

    await waitFor(() => expect(screen.getByTestId('setup-action-error')).toBeInTheDocument());
    const box = screen.getByTestId('setup-action-error');
    expect(box).toHaveTextContent(
      'Setup is complete, but signing in with the new password failed.',
    );
    expect(box).toHaveTextContent('The server did not respond.');
    expect(box).toHaveTextContent('REQ-L');
  });
});
