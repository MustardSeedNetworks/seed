/**
 * SetupPage.link.test.tsx — the first-run link an installer prints
 * (`/setup#code=<code>`, roots setupcode.Link). The code is read once when
 * the setup chunk loads and cleared from the address bar, so the account
 * step asks for no code and the claim carries the link's.
 */
import type { SetupCompleteRequest } from '@mustardseednetworks/auth-ui/firstrun';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

const completes: SetupCompleteRequest[] = [];

afterEach(() => {
  vi.restoreAllMocks();
  window.history.replaceState(null, '', '/');
});

describe('SetupPage — first-run link', () => {
  it('claims with the code from the link and clears it from the address', async () => {
    window.history.replaceState(null, '', '/setup#code=LINK-CODE-12345');
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/api/v1/setup/status')) {
        return Response.json({ needsSetup: true, defaultUsername: 'admin' });
      }
      completes.push(JSON.parse(String(init?.body)) as SetupCompleteRequest);
      return Response.json({ status: 'success' });
    });
    const { SetupPage } = await import('./SetupPage');
    expect(window.location.hash).toBe('');
    expect(window.location.pathname).toBe('/setup');

    const onDone = vi.fn();
    const user = userEvent.setup();
    render(
      <SetupPage
        onLogin={async () => ({ status: 'error', error: { message: 'x' }, reason: 'unavailable' })}
        onDone={onDone}
      />,
    );

    await user.type(await screen.findByTestId('setup-password'), 'Correct-Horse-Battery-9');
    expect(screen.queryByTestId('setup-token')).not.toBeInTheDocument();
    await user.click(screen.getByTestId('setup-account-continue'));
    await user.click(await screen.findByTestId('setup-submit'));

    await waitFor(() => expect(onDone).toHaveBeenCalledWith('claimed'));
    expect(completes.map((c) => c.code)).toEqual(['LINK-CODE-12345']);
  });
});
