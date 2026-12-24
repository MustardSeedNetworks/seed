/**
 * Seed's strings for the shared auth-ui screens (sign-in, file and passkey
 * recovery, account security, the auth gate), translated.
 */

import type { AccountCopy } from '@mustardseednetworks/auth-ui/account';
import type { PasskeyRecoveryCopy } from '@mustardseednetworks/auth-ui/recovery';
import type { FileRecoveryCopy, SignInCopy } from '@mustardseednetworks/auth-ui/signin';
import { localeFor } from '@mustardseednetworks/ui-shared/useLocale';
import type { TFunction } from 'i18next';
import i18n from '../../i18n';

export type AuthCopyT = TFunction<readonly ['security', 'recovery']>;

/** A lockout runs to 15 minutes, which reads better than 900 seconds. */
export function rateLimited(
  t: TFunction<readonly ['security']>,
  seconds: number | undefined,
): string {
  if (seconds === undefined) {
    return t('security:rateLimited.noWait');
  }
  return seconds < 60
    ? t('security:rateLimited.seconds', { count: seconds })
    : t('security:rateLimited.minutes', { count: Math.ceil(seconds / 60) });
}

function formatDateTime(at: Date): string {
  return at.toLocaleString(localeFor(i18n.language), { dateStyle: 'medium', timeStyle: 'short' });
}

export function signInCopy(t: AuthCopyT): SignInCopy {
  return {
    title: t('security:signIn.title'),
    username: t('security:signIn.username'),
    password: t('security:signIn.password'),
    submit: t('security:signIn.submit'),
    required: t('security:signIn.required'),
    invalid: t('security:signIn.invalid'),
    forgotPassword: t('security:signIn.forgotPassword'),
    passkey: t('security:signIn.passkey'),
    passkeyUnknown: t('security:signIn.passkeyUnknown'),
    passkeyCancelled: t('security:signIn.passkeyCancelled'),
    passkeyNeedsHostName: t('security:signIn.passkeyNeedsHostName'),
    totpTitle: t('security:signIn.totpTitle'),
    totpIntro: t('security:signIn.totpIntro'),
    totpCode: t('security:signIn.totpCode'),
    totpSubmit: t('security:signIn.totpSubmit'),
    totpBack: t('security:signIn.totpBack'),
    totpInvalid: t('security:signIn.totpInvalid'),
    totpExpired: t('security:signIn.totpExpired'),
    rateLimited: (seconds) => rateLimited(t, seconds),
  };
}

export function fileRecoveryCopy(t: AuthCopyT): FileRecoveryCopy {
  return {
    title: t('recovery:file.title'),
    intro: t('recovery:file.intro'),
    triggerStep: {
      posix: t('recovery:file.triggerStep.posix'),
      'powershell-admin': t('recovery:file.triggerStep.powershellAdmin'),
    },
    tokenStep: {
      posix: t('recovery:file.tokenStep.posix'),
      'powershell-admin': t('recovery:file.tokenStep.powershellAdmin'),
    },
    copy: t('recovery:file.copy'),
    copied: t('recovery:file.copied'),
    expires: (at) =>
      t('recovery:file.expires', {
        time: at.toLocaleTimeString(localeFor(i18n.language), {
          hour: '2-digit',
          minute: '2-digit',
        }),
      }),
    token: t('recovery:file.token'),
    password: t('recovery:file.password'),
    passwordHint: t('recovery:file.passwordHint'),
    submit: t('recovery:file.submit'),
    required: t('recovery:file.required'),
    tokenInvalid: t('recovery:file.tokenInvalid'),
    done: t('recovery:file.done'),
    signIn: t('recovery:file.signIn'),
    cancel: t('recovery:file.cancel'),
    usePasskey: t('recovery:file.usePasskey'),
    statusFailed: t('recovery:file.statusFailed'),
    rateLimited: (seconds) => rateLimited(t, seconds),
  };
}

export function passkeyRecoveryCopy(t: AuthCopyT): PasskeyRecoveryCopy {
  return {
    title: t('recovery:passkey.title'),
    intro: t('recovery:passkey.intro'),
    start: t('recovery:passkey.start'),
    cancel: t('recovery:passkey.cancel'),
    password: t('recovery:passkey.password'),
    passwordHint: t('recovery:passkey.passwordHint'),
    submit: t('recovery:passkey.submit'),
    required: t('recovery:passkey.required'),
    done: t('recovery:passkey.done'),
    signIn: t('recovery:passkey.signIn'),
    noPasskey: t('recovery:passkey.noPasskey'),
    cancelled: t('recovery:passkey.cancelled'),
    needsHostName: t('recovery:passkey.needsHostName'),
    unsupported: t('recovery:passkey.unsupported'),
    grantExpired: t('recovery:passkey.grantExpired'),
    rateLimited: (seconds) => rateLimited(t, seconds),
  };
}

export function accountCopy(t: AuthCopyT): AccountCopy {
  return {
    title: t('security:account.title'),
    currentPassword: t('security:account.currentPassword'),
    required: t('security:account.required'),
    cancel: t('security:account.cancel'),
    rateLimited: (seconds) => rateLimited(t, seconds),
    passwordWrong: t('security:account.passwordWrong'),
    password: {
      heading: t('security:account.password.heading'),
      newPassword: t('security:account.password.newPassword'),
      hint: t('security:account.password.hint'),
      change: t('security:account.password.change'),
      save: t('security:account.password.save'),
      saved: t('security:account.password.saved'),
    },
    passkeys: {
      heading: t('security:account.passkeys.heading'),
      intro: t('security:account.passkeys.intro'),
      none: t('security:account.passkeys.none'),
      add: t('security:account.passkeys.add'),
      name: t('security:account.passkeys.name'),
      defaultName: t('security:account.passkeys.defaultName'),
      save: t('security:account.passkeys.save'),
      created: (at) => t('security:account.passkeys.created', { date: formatDateTime(at) }),
      lastUsed: (at) => t('security:account.passkeys.lastUsed', { date: formatDateTime(at) }),
      rename: t('security:account.passkeys.rename'),
      remove: t('security:account.passkeys.remove'),
      removeConfirm: (name) => t('security:account.passkeys.removeConfirm', { name }),
      added: t('security:account.passkeys.added'),
      renamed: t('security:account.passkeys.renamed'),
      removed: t('security:account.passkeys.removed'),
      cancelled: t('security:account.passkeys.cancelled'),
      needsHostName: t('security:account.passkeys.needsHostName'),
      unsupported: t('security:account.passkeys.unsupported'),
    },
    totp: {
      heading: t('security:account.totp.heading'),
      on: t('security:account.totp.on'),
      off: t('security:account.totp.off'),
      setUp: t('security:account.totp.setUp'),
      secret: t('security:account.totp.secret'),
      code: t('security:account.totp.code'),
      verify: t('security:account.totp.verify'),
      remove: t('security:account.totp.remove'),
      enabled: t('security:account.totp.enabled'),
      removed: t('security:account.totp.removed'),
      codeWrong: t('security:account.totp.codeWrong'),
    },
    signOut: {
      heading: t('security:account.signOut.heading'),
      button: t('security:account.signOut.button'),
    },
  };
}
