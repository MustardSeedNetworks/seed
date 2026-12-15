/**
 * RecoveryForm.hostSteps.test.tsx — the recovery page shows the host command.
 *
 * Recovery stays a step on the host by design (#4164): without a token the
 * page shows the command that creates the trigger file and offers a reload;
 * with one it shows the command that prints the token and the reset form.
 */
import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import i18n from '../../i18n';
import { RecoveryForm } from './RecoveryForm';

const TRIGGER: HostStep = {
  file: '/var/lib/seed/recovery/recover',
  command: 'sudo -u seed touch /var/lib/seed/recovery/recover',
  shell: 'posix',
};
const TOKEN: HostStep = {
  file: '/var/lib/seed/recovery/recovery-token',
  command: 'sudo -u seed cat /var/lib/seed/recovery/recovery-token',
  shell: 'posix',
};

beforeEach(async () => {
  await i18n.changeLanguage('en');
});

describe('RecoveryForm — host steps', () => {
  it.each([
    {
      name: 'no token yet: the trigger command and a reload, no form',
      props: { triggerStep: TRIGGER },
      shown: 'recovery-trigger-step',
      hidden: 'recovery-token-step',
      command: TRIGGER.command,
      form: false,
    },
    {
      name: 'token outstanding: the token command and the form',
      props: { triggerStep: TRIGGER, tokenStep: TOKEN },
      shown: 'recovery-token-step',
      hidden: 'recovery-trigger-step',
      command: TOKEN.command,
      form: true,
    },
  ])('$name', ({ props, shown, hidden, command, form }) => {
    render(<RecoveryForm onRecoveryComplete={() => {}} onBackToLogin={() => {}} {...props} />);

    expect(screen.getByTestId(`${shown}-command`)).toHaveTextContent(command);
    expect(screen.getByTestId(shown)).toHaveTextContent(
      'Only someone who can act as an administrator on the Seed host can reset the password',
    );
    expect(screen.queryByTestId(hidden)).toBeNull();
    expect(screen.queryByTestId('recovery-reload') === null).toBe(form);
    expect(screen.queryByRole('button', { name: 'Reset password' }) !== null).toBe(form);
  });
});
