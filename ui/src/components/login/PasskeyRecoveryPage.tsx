/**
 * "Forgot password" for an account with a passkey: auth-ui's PasskeyRecovery
 * page over Seed's three recovery routes. An account with no passkey, or a
 * lost one, falls back to the recovery file on the host.
 */

import {
  PasskeyRecovery,
  type PasskeyRecoveryAdapter,
} from '@mustardseednetworks/auth-ui/recovery';
import type { JSX } from 'react';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { cn, layout } from '../../styles/theme';
import {
  beginPasskeyRecovery,
  completePasskeyRecovery,
  finishPasskeyRecovery,
} from './passkeyRecoveryApi';
import { MIN_PASSWORD_LENGTH } from './RecoveryForm';

export const PASSKEY_RECOVERY_TEST_IDS: PasskeyRecoveryAdapter['testIds'] = {
  page: 'passkey-recovery',
  heading: 'passkey-recovery-heading',
  start: 'passkey-recovery-start',
  cancel: 'passkey-recovery-cancel',
  passwordInput: 'passkey-recovery-password',
  submit: 'passkey-recovery-submit',
  error: 'passkey-recovery-error',
  done: 'passkey-recovery-done',
  signIn: 'passkey-recovery-sign-in',
};

interface PasskeyRecoveryPageProps {
  /** Back to the sign-in form, from Cancel or after the password is saved. */
  onSignIn: () => void;
  /** Opens the recovery-file flow; absent when this install has none. */
  onUseRecoveryFile?: () => void;
}

export function PasskeyRecoveryPage({
  onSignIn,
  onUseRecoveryFile,
}: PasskeyRecoveryPageProps): JSX.Element {
  const { t } = useTranslation();
  const adapter = useMemo<PasskeyRecoveryAdapter>(
    () => ({
      begin: beginPasskeyRecovery,
      finish: finishPasskeyRecovery,
      complete: completePasskeyRecovery,
      onSignIn,
      copy: {
        title: t('recovery.passkey.title'),
        intro: t('recovery.passkey.intro'),
        start: t('recovery.passkey.start'),
        cancel: t('recovery.backToLogin'),
        password: t('recovery.passkey.password'),
        passwordHint: t('recovery.passwordRequirement', { min: MIN_PASSWORD_LENGTH }),
        submit: t('recovery.passkey.submit'),
        required: t('recovery.passkey.required'),
        done: t('recovery.passkey.done'),
        signIn: t('recovery.passkey.signIn'),
        noPasskey: t('recovery.passkey.noPasskey'),
        cancelled: t('recovery.passkey.cancelled'),
        unsupported: t('recovery.passkey.unsupported'),
        grantExpired: t('recovery.passkey.grantExpired'),
        rateLimited: (seconds) =>
          seconds === undefined
            ? t('recovery.passkey.rateLimitedNoWait')
            : t('recovery.passkey.rateLimited', { seconds }),
      },
      testIds: PASSKEY_RECOVERY_TEST_IDS,
    }),
    [t, onSignIn],
  );

  return (
    <div className={cn('min-h-screen', layout.flex.center, 'pad')}>
      <div className="w-full max-w-sm stack">
        <PasskeyRecovery adapter={adapter} />
        {onUseRecoveryFile ? (
          <button
            type="button"
            data-testid="passkey-recovery-use-file"
            onClick={onUseRecoveryFile}
            className="caption text-text-muted hover:text-text-primary"
          >
            {t('recovery.passkey.useRecoveryFile')}
          </button>
        ) : null}
      </div>
    </div>
  );
}
