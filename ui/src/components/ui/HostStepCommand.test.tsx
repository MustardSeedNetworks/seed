/**
 * HostStepCommand.test.tsx — one host step: why, where to run it, the command.
 *
 * The shell wording comes from the daemon's step, never from the browser's
 * platform: a Windows laptop administering a Linux host still needs a terminal.
 */
import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { HostStepCommand } from './HostStepCommand';

const POSIX: HostStep = {
  file: '/var/lib/seed/setup/setup-code',
  command: 'sudo -u seed cat /var/lib/seed/setup/setup-code',
  shell: 'posix',
};
const WINDOWS: HostStep = {
  file: 'C:\\ProgramData\\Seed\\setup\\setup-code',
  command: "Get-Content -LiteralPath 'C:\\ProgramData\\Seed\\setup\\setup-code'",
  shell: 'powershell-admin',
};

beforeEach(async () => {
  await i18n.changeLanguage('en');
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('HostStepCommand', () => {
  it.each([
    { step: POSIX, shell: 'Run this in a terminal on the Seed host:' },
    { step: WINDOWS, shell: 'Run this in PowerShell as administrator on the Seed host:' },
  ])('shows the reason, the $step.shell wording and the exact command', ({ step, shell }) => {
    render(<HostStepCommand step={step} reason="Why this is on the host." testId="step" />);

    expect(screen.getByTestId('step')).toHaveTextContent('Why this is on the host.');
    expect(screen.getByTestId('step-command-where')).toHaveTextContent(shell);
    expect(screen.getByTestId('step-command')).toHaveTextContent(step.command);
  });

  it('copies the command, not the file', async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    render(<HostStepCommand step={POSIX} reason="r" testId="step" />);

    fireEvent.click(screen.getByTestId('step-command-copy'));

    await waitFor(() =>
      expect(screen.getByTestId('step-command-copy')).toHaveTextContent('Copied'),
    );
    expect(writeText).toHaveBeenCalledWith(POSIX.command);
  });
});
