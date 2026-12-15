/**
 * RecoveryForm.i18n.test.tsx — password recovery renders real locale copy.
 *
 * #1942. Recovery sits on the login path, reachable before anyone has
 * authenticated, and is one of the few screens an operator meets while already
 * having a problem — the worst place to render an unexpected language.
 */
import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import i18n from '../../i18n';
import { RecoveryForm } from './RecoveryForm';

function renderForm() {
  return render(
    <RecoveryForm
      onRecoveryComplete={() => {}}
      onBackToLogin={() => {}}
      triggerStep={{
        file: '/var/lib/seed/recovery/recover',
        command: 'sudo -u seed touch /var/lib/seed/recovery/recover',
        shell: 'posix',
      }}
    />,
  );
}

afterEach(async () => {
  await i18n.changeLanguage('en');
});

describe('RecoveryForm — real locale copy', () => {
  it('renders the English recovery prompt', async () => {
    await i18n.changeLanguage('en');
    renderForm();

    expect(screen.getByText('Reset your password')).toBeInTheDocument();
    expect(screen.getByText('Back to login')).toBeInTheDocument();
    expect(screen.getByText('Run this in a terminal on the Seed host:')).toBeInTheDocument();
  });

  it('renders Spanish under es, with no English left behind', async () => {
    await i18n.changeLanguage('es');
    renderForm();

    expect(screen.getByText('Restablezca su contraseña')).toBeInTheDocument();
    expect(screen.getByText('Volver a iniciar sesión')).toBeInTheDocument();
    expect(
      screen.getByText('Ejecute esto en una terminal del equipo de Seed:'),
    ).toBeInTheDocument();
    expect(screen.queryByText('Reset your password')).toBeNull();
    expect(screen.queryByText('Back to login')).toBeNull();
  });
});
