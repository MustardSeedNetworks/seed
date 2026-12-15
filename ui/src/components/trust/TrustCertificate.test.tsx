/**
 * Trust this certificate (D-SEED-125): each button downloads its form of the
 * certificate under the file name the steps refer to, and a refusal is shown
 * with the server's message and next step instead of a silent no-op.
 */

import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { TrustCertificate } from './TrustCertificate';

const downloadCertificate = vi.fn<(format: 'macos' | 'crt') => Promise<Blob>>();

vi.mock('../../api', () => ({
  downloadCertificate: (format: 'macos' | 'crt') => downloadCertificate(format),
}));

describe('TrustCertificate', () => {
  let clicked: string[];

  beforeEach(() => {
    clicked = [];
    URL.createObjectURL = vi.fn(() => 'blob:cert');
    URL.revokeObjectURL = vi.fn();
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      clicked.push(this.download);
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    downloadCertificate.mockReset();
  });

  it.each([
    ['trust-certificate-macos', 'macos', 'seed.mobileconfig'],
    ['trust-certificate-crt', 'crt', 'seed.crt'],
  ] as const)('%s downloads %s as %s', async (testId, format, fileName) => {
    downloadCertificate.mockResolvedValue(new Blob(['cert']));
    render(<TrustCertificate />);

    await userEvent.click(screen.getByTestId(testId));

    expect(downloadCertificate).toHaveBeenCalledWith(format);
    expect(clicked).toEqual([fileName]);
    expect(screen.queryByTestId('trust-certificate-error')).not.toBeInTheDocument();
  });

  it('shows a refusal with its next step', async () => {
    downloadCertificate.mockRejectedValue({
      code: 'precondition',
      message: 'This Seed serves a certificate it did not generate.',
      hint: 'Trust the authority that issued that certificate instead.',
    });
    render(<TrustCertificate />);

    await userEvent.click(screen.getByTestId('trust-certificate-crt'));

    const error = await screen.findByTestId('trust-certificate-error');
    expect(error).toHaveTextContent('did not generate');
    expect(error).toHaveTextContent('issued that certificate');
    expect(clicked).toEqual([]);
  });

  it('names the steps for every operating system', () => {
    render(<TrustCertificate />);
    const panel = screen.getByTestId('trust-certificate');
    expect(panel).toHaveTextContent('Privacy & Security > Profiles');
    expect(panel).toHaveTextContent('Trusted Root Certification Authorities');
    expect(panel).toHaveTextContent('import seed.crt');
  });
});
