import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import '../../i18n';
import { CopyButton } from './CopyButton';

function clipboard(value: unknown): void {
  Object.defineProperty(navigator, 'clipboard', { value, configurable: true });
}

afterEach(() => clipboard(undefined));

describe('CopyButton', () => {
  it('copies the text and says so', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    clipboard({ writeText });
    render(<CopyButton text="hops" testId="copy" />);

    fireEvent.click(screen.getByTestId('copy'));

    expect(await screen.findByText('Copied')).toBeInTheDocument();
    expect(writeText).toHaveBeenCalledWith('hops');
  });

  it.each([
    ['refuses', { writeText: vi.fn().mockRejectedValue(new DOMException('', 'NotAllowedError')) }],
    ['is missing', undefined],
  ])('says the copy failed when the clipboard %s', async (_why, value) => {
    clipboard(value);
    render(<CopyButton text="hops" testId="copy" />);

    fireEvent.click(screen.getByTestId('copy'));

    expect(await screen.findByText('Copy failed')).toBeInTheDocument();
  });
});
