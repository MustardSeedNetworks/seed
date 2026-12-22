/**
 * Seed's adapters for the shared signed-out screens (auth-ui `signin` and
 * `recovery`). The screens own the flows and their states; these supply Seed's
 * endpoints, its copy and the test IDs the E2E specs find them by.
 */

import { isRecoveryStatus } from '@mustardseednetworks/auth-ui/firstrun';
import type {
  PasskeyRecoveryAdapter,
  PasskeyRecoveryTestIds,
} from '@mustardseednetworks/auth-ui/recovery';
import type {
  FileRecoveryAdapter,
  FileRecoveryTestIds,
  SignInAdapter,
  SignInTestIds,
} from '@mustardseednetworks/auth-ui/signin';
import { useAuthStore } from '../../stores/authStore';
import * as authApi from './authApi';
import { type AuthCopyT, fileRecoveryCopy, passkeyRecoveryCopy, signInCopy } from './authCopy';

const signInTestIds: SignInTestIds = {
  page: 'login-page',
  heading: 'login-title',
  notice: 'login-notice',
  usernameInput: 'login-username',
  passwordInput: 'login-password',
  submit: 'login-submit',
  forgotPassword: 'forgot-password',
  passkey: 'login-passkey',
  totpCodeInput: 'mfa-code-input',
  totpSubmit: 'mfa-submit',
  totpBack: 'mfa-back',
  error: 'login-action-error',
};

const fileRecoveryTestIds: FileRecoveryTestIds = {
  page: 'recovery-page',
  heading: 'recovery-title',
  triggerStep: 'recovery-trigger-step',
  triggerCopy: 'recovery-trigger-step-copy',
  tokenStep: 'recovery-token-step',
  tokenCopy: 'recovery-token-step-copy',
  expires: 'recovery-expires',
  tokenInput: 'recovery-token',
  passwordInput: 'recovery-password',
  submit: 'recovery-submit',
  cancel: 'recovery-cancel',
  usePasskey: 'recovery-use-passkey',
  statusError: 'recovery-status-error',
  error: 'recovery-action-error',
  done: 'recovery-done',
  signIn: 'recovery-sign-in',
};

const passkeyRecoveryTestIds: PasskeyRecoveryTestIds = {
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

export function createSignInAdapter(t: AuthCopyT): SignInAdapter {
  const noAnswer = (err: unknown): never => {
    throw err instanceof authApi.NoAnswerError
      ? { code: 'unavailable', message: t('security:signIn.noAnswer') }
      : err;
  };
  return {
    async password({ username, password }, signal) {
      useAuthStore.getState().clearMessages();
      const login = await authApi.loginWithPassword(username, password, signal).catch(noAnswer);
      // Two-step sign-in answers 200 with no session, only a one-time token to
      // exchange; taking it for a sign-in locked accounts out (#2391).
      if (login.mfaRequired !== true) {
        return { status: 'signed-in' };
      }
      if (!login.mfaToken) {
        throw new Error('The sign-in answer asked for a code but carried no token.');
      }
      return { status: 'totp-required', challenge: login.mfaToken };
    },
    totp: ({ challenge, code }, signal) =>
      authApi.loginWithTotp(challenge, code, signal).catch(noAnswer),
    passkey: { begin: authApi.passkeyLoginBegin, finish: authApi.passkeyLoginFinish },
    copy: signInCopy(t),
    testIds: signInTestIds,
  };
}

export function createFileRecoveryAdapter(t: AuthCopyT): FileRecoveryAdapter {
  return {
    async status(signal) {
      const body = await authApi.recoveryStatus(signal);
      if (!isRecoveryStatus(body)) {
        throw new Error('The recovery status answer is not a recovery status.');
      }
      return body;
    },
    complete: ({ token, password }, signal) => authApi.recoveryComplete(token, password, signal),
    copy: fileRecoveryCopy(t),
    testIds: fileRecoveryTestIds,
  };
}

export function createPasskeyRecoveryAdapter(
  t: AuthCopyT,
  onSignIn: () => void,
): PasskeyRecoveryAdapter {
  return {
    begin: authApi.passkeyRecoveryBegin,
    finish: authApi.passkeyRecoveryFinish,
    complete: ({ grant, password }, signal) =>
      authApi.passkeyRecoveryComplete(grant, password, signal),
    onSignIn,
    copy: passkeyRecoveryCopy(t),
    testIds: passkeyRecoveryTestIds,
  };
}
