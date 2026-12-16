/**
 * The step-up prompt (D-SEED-124): the dialog the API client opens when a
 * host action needs the password re-entered. It resolves with the token on a
 * right password, keeps a wrong one on the field, and resolves null on cancel.
 */

import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { StepUpPrompt } from '../../api';
import { ApiError } from '../../api/client';
import type { StepUpMethod } from '../../api/stepUp';
import { StepUpDialog } from './StepUpDialog';

let registered: StepUpPrompt | null = null;
const requestStepUp = vi.fn<(password: string) => Promise<{ token: string; expiresAt: string }>>();

vi.mock('../../api', () => ({
  setStepUpPrompt: (prompt: StepUpPrompt | null) => {
    registered = prompt;
  },
}));
const fetchStepUpMethod = vi.fn<() => Promise<StepUpMethod>>();
const confirmWithIdentityProvider =
  vi.fn<
    (
      popup: Window,
      signal: AbortSignal,
      onPopupClosed: () => void,
    ) => Promise<{ token: string; expiresAt: string }>
  >();
vi.mock('../../api/stepUp', () => ({
  requestStepUp: (password: string) => requestStepUp(password),
  fetchStepUpMethod: () => fetchStepUpMethod(),
  confirmWithIdentityProvider: (popup: Window, signal: AbortSignal, onPopupClosed: () => void) =>
    confirmWithIdentityProvider(popup, signal, onPopupClosed),
}));

function openPrompt(): Promise<string | null> {
  if (registered === null) {
    throw new Error('StepUpDialog registered no prompt');
  }
  const prompt = registered;
  let answer: Promise<string | null> = Promise.resolve(null);
  act(() => {
    answer = prompt();
  });
  return answer;
}

describe('StepUpDialog', () => {
  beforeEach(() => {
    fetchStepUpMethod.mockResolvedValue({ method: 'password' });
  });
  afterEach(() => {
    requestStepUp.mockReset();
    fetchStepUpMethod.mockReset();
    confirmWithIdentityProvider.mockReset();
    vi.restoreAllMocks();
  });

  it('resolves the prompt with the granted token', async () => {
    requestStepUp.mockResolvedValue({ token: 'grant-1', expiresAt: '2026-12-15T00:05:00Z' });
    render(<StepUpDialog />);
    const answer = openPrompt();

    await userEvent.type(await screen.findByTestId('step-up-password'), 'secret');
    await userEvent.click(screen.getByTestId('step-up-confirm'));

    await expect(answer).resolves.toBe('grant-1');
    expect(requestStepUp).toHaveBeenCalledWith('secret');
    expect(screen.queryByTestId('step-up-password')).toBeNull();
  });

  it('keeps the dialog open with the error on the field for a wrong password', async () => {
    requestStepUp.mockRejectedValue(
      new ApiError(
        403,
        { code: 'permission_denied', message: 'That password is not right.', field: 'password' },
        {},
      ),
    );
    render(<StepUpDialog />);
    const answer = openPrompt();

    await userEvent.type(await screen.findByTestId('step-up-password'), 'wrong');
    await userEvent.click(screen.getByTestId('step-up-confirm'));

    expect(await screen.findByText('That password is not right.')).toBeTruthy();
    expect(screen.getByTestId('step-up-password').getAttribute('aria-invalid')).toBe('true');

    await userEvent.click(screen.getByTestId('step-up-cancel'));
    await expect(answer).resolves.toBeNull();
  });

  it('resolves null when cancelled', async () => {
    render(<StepUpDialog />);
    const answer = openPrompt();

    await userEvent.click(await screen.findByTestId('step-up-cancel'));

    await expect(answer).resolves.toBeNull();
    expect(requestStepUp).not.toHaveBeenCalled();
  });

  it('sends a single sign-on account to its identity provider instead of asking for a password', async () => {
    fetchStepUpMethod.mockResolvedValue({ method: 'sso', provider: 'Corp' });
    confirmWithIdentityProvider.mockResolvedValue({
      token: 'grant-sso',
      expiresAt: '2026-12-15T00:05:00Z',
    });
    const popup = { opener: {}, close: vi.fn() } as unknown as Window;
    const open = vi.spyOn(window, 'open').mockReturnValue(popup);
    render(<StepUpDialog />);
    const answer = openPrompt();

    await userEvent.click(await screen.findByTestId('step-up-sso-continue'));

    await expect(answer).resolves.toBe('grant-sso');
    expect(screen.queryByTestId('step-up-password')).toBeNull();
    expect(open).toHaveBeenCalledOnce();
    expect(popup.opener).toBeNull();
    expect(confirmWithIdentityProvider).toHaveBeenCalledWith(
      popup,
      expect.any(AbortSignal),
      expect.any(Function),
    );
    expect(popup.close).toHaveBeenCalled();
  });

  it('says so when the browser blocks the sign-in window', async () => {
    fetchStepUpMethod.mockResolvedValue({ method: 'sso', provider: 'Corp' });
    vi.spyOn(window, 'open').mockReturnValue(null);
    render(<StepUpDialog />);
    void openPrompt();

    await userEvent.click(await screen.findByTestId('step-up-sso-continue'));

    expect(await screen.findByTestId('step-up-error')).toBeInTheDocument();
    expect(confirmWithIdentityProvider).not.toHaveBeenCalled();
  });

  it('keeps Cancel available while it waits, and says when the window closed', async () => {
    fetchStepUpMethod.mockResolvedValue({ method: 'sso', provider: 'Corp' });
    let reportClosed: () => void = () => undefined;
    confirmWithIdentityProvider.mockImplementation(
      (_popup: Window, signal: AbortSignal, onPopupClosed: () => void) =>
        new Promise((_resolve, reject) => {
          reportClosed = onPopupClosed;
          signal.addEventListener('abort', () => reject(signal.reason), { once: true });
        }),
    );
    const popup = { opener: {}, close: vi.fn() } as unknown as Window;
    vi.spyOn(window, 'open').mockReturnValue(popup);
    render(<StepUpDialog />);
    const answer = openPrompt();

    await userEvent.click(await screen.findByTestId('step-up-sso-continue'));
    expect(await screen.findByTestId('step-up-sso-waiting')).toBeInTheDocument();
    expect(screen.getByTestId('step-up-cancel')).toBeEnabled();

    act(() => reportClosed());
    expect(await screen.findByTestId('step-up-sso-closed')).toBeInTheDocument();
    expect(screen.getByTestId('step-up-sso-continue')).toBeEnabled();

    await userEvent.click(screen.getByTestId('step-up-cancel'));
    await expect(answer).resolves.toBeNull();
  });
});
