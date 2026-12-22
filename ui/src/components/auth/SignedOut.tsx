/**
 * The signed-out screens in Seed's frame: sign-in, with its single sign-on
 * buttons and the certificate download, and recovery by passkey or by the file
 * on the host.
 */

import { PasskeyRecovery } from '@mustardseednetworks/auth-ui/recovery';
import {
  FileRecovery,
  type SignedOutNavigation,
  type SignedOutView,
  SignIn,
} from '@mustardseednetworks/auth-ui/signin';
import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { type JSX, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { LogComponents, logger } from '../../lib/logger';
import { useAuthStore } from '../../stores/authStore';
import type { SSOProviderEntry } from '../../types/generated/sso-providers-response';
import { SeedLogo } from '../app/SeedLogo';
import { TrustCertificate } from '../trust/TrustCertificate';
import { ssoProviders } from './authApi';
import {
  createFileRecoveryAdapter,
  createPasskeyRecoveryAdapter,
  createSignInAdapter,
} from './signedOutAdapters';

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

function SignInExtras(): JSX.Element {
  const { t } = useTranslation(['security', 'common']);
  const ssoError = useAuthStore((s) => s.ssoError);
  const [providers, setProviders] = useState<SSOProviderEntry[]>([]);

  useEffect(() => {
    const controller = new AbortController();
    ssoProviders(controller.signal).then(setProviders, (err: unknown) => {
      if (!controller.signal.aborted) {
        logger.error(LogComponents.AUTH, 'Single sign-on providers unreadable', err);
      }
    });
    return () => controller.abort();
  }, []);

  return (
    <>
      {ssoError !== null ? (
        <Alert tone="error" data-testid="login-sso-error">
          {ssoError}
        </Alert>
      ) : null}
      {providers.length > 0 ? (
        <div className="flex flex-col gap-3 border-t border-surface-border pt-4">
          {providers.map((provider) => (
            <Button
              key={provider.id}
              variant="secondary"
              data-testid={`login-sso-${provider.id}`}
              onClick={() => {
                window.location.href = `${API_BASE}/api/v1/sso/login?provider=${encodeURIComponent(provider.id)}`;
              }}
            >
              {t('security:signIn.sso', { provider: provider.displayName || provider.id })}
            </Button>
          ))}
        </div>
      ) : null}
      <details className="text-xs text-text-muted" data-testid="sign-in-trust-certificate">
        <summary className="cursor-pointer hover:text-brand-primary">
          {t('common:trustCertificate.signInLink')}
        </summary>
        <div className="mt-2">
          <TrustCertificate />
        </div>
      </details>
    </>
  );
}

interface SignedOutProps {
  view: SignedOutView;
  navigation: SignedOutNavigation;
}

function Screen({ view, navigation }: SignedOutProps): JSX.Element {
  const { t } = useTranslation(['security', 'recovery']);
  const notice = useAuthStore((s) => s.notice);
  const { show, recheck } = navigation;
  const signIn = useMemo(() => createSignInAdapter(t), [t]);
  const fileRecovery = useMemo(() => createFileRecoveryAdapter(t), [t]);
  const passkeyRecovery = useMemo(
    () => createPasskeyRecoveryAdapter(t, () => show('sign-in')),
    [t, show],
  );

  switch (view) {
    case 'sign-in':
      return (
        <SignIn
          adapter={signIn}
          onSignedIn={recheck}
          onForgotPassword={() => show('file-recovery')}
          {...(notice === null ? {} : { notice })}
          extras={<SignInExtras />}
        />
      );
    case 'file-recovery':
      return (
        <FileRecovery
          adapter={fileRecovery}
          onSignIn={() => show('sign-in')}
          onUsePasskey={() => show('passkey-recovery')}
        />
      );
    case 'passkey-recovery':
      return <PasskeyRecovery adapter={passkeyRecovery} />;
  }
}

export function SignedOut(props: SignedOutProps): JSX.Element {
  const { t } = useTranslation('common');
  return (
    <main className="flex min-h-screen justify-center p-4">
      <div className="my-auto w-full max-w-md">
        <div className="mb-6 flex flex-col items-center text-center">
          <SeedLogo badge badgeClassName="h-16 w-16" glyphClassName="h-10 w-10" />
          <h1 className="heading-1 mt-3">{t('app.title')}</h1>
          <p className="body-small">{t('app.tagline')}</p>
        </div>
        <Screen {...props} />
      </div>
    </main>
  );
}
