/** Seed's adapter for the shared account security screen (auth-ui `account`). */

import type { AccountAdapter, AccountTestIds } from '@mustardseednetworks/auth-ui/account';
import type { ReactNode } from 'react';
import { beginSession, clearCSRFToken } from '../../api';
import type { StepUpMethod } from '../../api/stepUp';
import { useAuthStore } from '../../stores/authStore';
import * as authApi from './authApi';
import { type AuthCopyT, accountCopy } from './authCopy';

const accountTestIds: AccountTestIds = {
  page: 'account-security',
  heading: 'account-title',
  error: 'mfa-action-error',
  success: 'account-success',
  currentPasswordInput: 'account-current-password',
  confirm: 'account-confirm',
  cancel: 'account-cancel',
  passwordChange: 'account-password-change',
  newPasswordInput: 'account-new-password',
  passkeysList: 'passkey-list',
  passkeyRow: 'passkey-row',
  passkeyNameInput: 'passkey-name',
  passkeyAdd: 'mfa-add-passkey',
  totpStatus: 'mfa-totp-status',
  totpSetUp: 'mfa-setup-totp',
  totpRemove: 'mfa-disable-totp',
  totpSecret: 'mfa-totp-secret',
  totpCodeInput: 'mfa-totp-code',
  signOut: 'account-sign-out',
};

/** The QR code the daemon drew for the enrolment begun last, looked up by its URI. */
function createTotpQr(alt: string) {
  let drawn: { uri: string; png: string } | undefined;
  return {
    remember(uri: string, png: string): void {
      drawn = { uri, png };
    },
    render(uri: string): ReactNode {
      return drawn?.uri === uri ? (
        <img
          src={`data:image/png;base64,${drawn.png}`}
          alt={alt}
          width={200}
          height={200}
          className="self-start"
          data-testid="mfa-totp-qr"
        />
      ) : null;
    },
  };
}

/**
 * Account security for the signed-in user. An account single sign-on created
 * has no password to change; it confirms each factor change at its identity
 * provider instead.
 */
export function createAccountAdapter(t: AuthCopyT, method: StepUpMethod['method']): AccountAdapter {
  const qr = createTotpQr(t('security:account.totp.qrAlt'));
  const adapter: AccountAdapter = {
    async signOut() {
      if (!(await useAuthStore.getState().logout())) {
        throw { code: 'unavailable', message: t('security:account.signOut.failed') };
      }
    },
    passkeys: {
      list: authApi.passkeyList,
      begin: authApi.passkeyRegisterBegin,
      finish: authApi.passkeyRegisterFinish,
      rename: authApi.passkeyRename,
      remove: authApi.passkeyRemove,
    },
    totp: {
      enabled: authApi.totpEnabled,
      async begin(password, signal) {
        const setup = await authApi.totpBegin(password, signal);
        qr.remember(setup.provisioningUri, setup.qrCodePngBase64);
        return { secret: setup.secret, uri: setup.provisioningUri };
      },
      confirm: authApi.totpConfirm,
      remove: ({ password, code }, signal) => authApi.totpRemove(password, code, signal),
      renderQr: qr.render,
    },
    copy: accountCopy(t),
    testIds: accountTestIds,
  };
  if (method === 'sso') {
    return adapter;
  }
  return {
    ...adapter,
    async changePassword({ currentPassword, newPassword }, signal) {
      const signedIn = await authApi.changePassword(currentPassword, newPassword, signal);
      if (!signedIn) {
        useAuthStore.getState().expireSession(t('security:account.signInAgain'));
        return;
      }
      // The daemon replaced this browser's session: CSRF tokens are keyed by it,
      // and a request still in flight under the old one must not end the new.
      clearCSRFToken();
      beginSession();
    },
  };
}
