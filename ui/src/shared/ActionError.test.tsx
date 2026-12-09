import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ActionError, type ActionErrorProps } from './ActionError';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const labels = {
  requestIdLabel: 'Request ID',
  copyLabel: 'Copy',
  copiedLabel: 'Copied',
} as const;

// Omit over each member of the props union, so the retry pair stays either
// both present or both absent; a plain Omit or Partial of the union widens
// onRetry to `(() => void) | undefined`, which a product compiling without
// exactOptionalPropertyTypes rejects against the no-retry member.
type DistributiveOmit<T, K extends PropertyKey> = T extends unknown ? Omit<T, K> : never;

function setup(props: DistributiveOmit<ActionErrorProps, keyof typeof labels>) {
  return render(<ActionError {...labels} {...props} />);
}

function stubClipboard(writeText: (text: string) => Promise<void>) {
  vi.stubGlobal('navigator', { clipboard: { writeText } });
}

describe('ActionError', () => {
  it('renders nothing without an error', () => {
    const { container } = setup({ error: null });
    expect(container.innerHTML).toBe('');
  });

  it('announces the message as an error alert', () => {
    setup({ error: { message: 'Could not save the profile.' } });
    const alert = screen.getByRole('alert');
    expect(alert.getAttribute('data-tone')).toBe('error');
    expect(alert.textContent).toContain('Could not save the profile.');
    expect(screen.getByTestId('action-error')).toBe(alert);
  });

  it('shows no hint, id, code or retry when the error has none', () => {
    setup({ error: { message: 'Failed.' } });
    expect(screen.queryByTestId('action-error-hint')).toBeNull();
    expect(screen.queryByTestId('action-error-request-id')).toBeNull();
    expect(screen.queryByTestId('action-error-code')).toBeNull();
    expect(screen.queryByTestId('action-error-retry')).toBeNull();
  });

  it('shows the hint with its label and renders backtick spans as code', () => {
    setup({
      error: { message: 'Failed.', hint: 'Run `chmod 600 key.pem` and try again.' },
      hintLabel: 'Next step',
    });
    const hint = screen.getByTestId('action-error-hint');
    expect(hint.textContent).toBe('Next step Run chmod 600 key.pem and try again.');
    const code = hint.querySelector('code');
    expect(code?.textContent).toBe('chmod 600 key.pem');
    expect(code?.className).toContain('break-words');
  });

  it('shows a hint without a label and leaves an unmatched backtick as text', () => {
    setup({ error: { message: 'Failed.', hint: 'Use the `flag' } });
    const hint = screen.getByTestId('action-error-hint');
    expect(hint.textContent).toBe('Use the `flag');
    expect(hint.querySelector('code')).toBeNull();
  });

  it('shows the machine code', () => {
    setup({ error: { message: 'Failed.', code: 'path_not_writable' } });
    expect(screen.getByTestId('action-error-code').textContent).toBe('path_not_writable');
  });

  it('shows the request id as selectable text with its label', () => {
    setup({ error: { message: 'Failed.', requestId: 'req-8f3a' } });
    const id = screen.getByTestId('action-error-request-id');
    expect(id.textContent).toBe('req-8f3a');
    expect(id.className).toContain('select-all');
    expect(id.className).toContain('break-all');
    expect(screen.getByRole('alert').textContent).toContain('Request ID');
  });

  it('copies the request id and says so', async () => {
    const writeText = vi.fn(() => Promise.resolve());
    stubClipboard(writeText);
    setup({ error: { message: 'Failed.', requestId: 'req-8f3a' } });
    fireEvent.click(screen.getByTestId('action-error-copy'));
    await waitFor(() => expect(screen.getByTestId('action-error-copy').textContent).toBe('Copied'));
    expect(writeText).toHaveBeenCalledWith('req-8f3a');
  });

  it('stays quiet when the clipboard rejects, and the id remains selectable', async () => {
    const writeText = vi.fn(() => Promise.reject(new Error('denied')));
    stubClipboard(writeText);
    setup({ error: { message: 'Failed.', requestId: 'req-8f3a' } });
    fireEvent.click(screen.getByTestId('action-error-copy'));
    await waitFor(() => expect(writeText).toHaveBeenCalledTimes(1));
    await Promise.resolve();
    expect(screen.getByTestId('action-error-copy').textContent).toBe('Copy');
    expect(screen.getByTestId('action-error-request-id').textContent).toBe('req-8f3a');
  });

  it('stays quiet when there is no clipboard', () => {
    vi.stubGlobal('navigator', {});
    setup({ error: { message: 'Failed.', requestId: 'req-8f3a' } });
    fireEvent.click(screen.getByTestId('action-error-copy'));
    expect(screen.getByTestId('action-error-copy').textContent).toBe('Copy');
  });

  it('forgets "Copied" when the request id changes', async () => {
    stubClipboard(() => Promise.resolve());
    const { rerender } = setup({ error: { message: 'Failed.', requestId: 'req-1' } });
    fireEvent.click(screen.getByTestId('action-error-copy'));
    await waitFor(() => expect(screen.getByTestId('action-error-copy').textContent).toBe('Copied'));
    rerender(<ActionError {...labels} error={{ message: 'Failed.', requestId: 'req-2' }} />);
    expect(screen.getByTestId('action-error-copy').textContent).toBe('Copy');
  });

  it('offers Retry only with a handler and calls it', () => {
    const onRetry = vi.fn();
    setup({ error: { message: 'Failed.' }, onRetry, retryLabel: 'Try again' });
    const retry = screen.getByTestId('action-error-retry');
    expect(retry.textContent).toBe('Try again');
    fireEvent.click(retry);
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it('passes className and data-testid through', () => {
    setup({ error: { message: 'Failed.' }, className: 'mt-2', 'data-testid': 'save-error' });
    const alert = screen.getByTestId('save-error');
    expect(alert.className).toContain('mt-2');
  });

  it('wraps long messages instead of overflowing', () => {
    setup({ error: { message: 'x'.repeat(300) } });
    expect(screen.getByTestId('action-error').querySelector('p')?.className).toContain(
      'break-words',
    );
  });
});

describe('ActionError details', () => {
  it('lists each finding after the message, field first', () => {
    setup({
      error: {
        message: 'The configuration is invalid.',
        details: [
          { field: 'devices[0].mac', reason: 'duplicate MAC address' },
          { reason: 'no devices defined' },
          { reason: 'no devices defined' },
        ],
      },
    });
    const list = screen.getByTestId('action-error-details');
    const items = list.querySelectorAll('li');
    expect(items).toHaveLength(3);
    expect(items[0]?.textContent).toBe('devices[0].mac duplicate MAC address');
    expect(items[0]?.querySelector('code')?.textContent).toBe('devices[0].mac');
    expect(items[1]?.textContent).toBe('no devices defined');
  });

  it('renders no list without details', () => {
    setup({ error: { message: 'Failed.', details: [] } });
    expect(screen.queryByTestId('action-error-details')).toBeNull();
  });
});
