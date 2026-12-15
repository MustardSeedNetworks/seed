/**
 * LoginForm Component
 *
 * Authentication form component for the Seed application.
 *
 * Responsibilities:
 * - User login with username/password
 * - SSO provider integration (Google, Microsoft, GitHub)
 * - Error display for authentication failures
 * - Dynamic SSO provider availability checking
 * - Password recovery mode integration
 *
 * Features:
 * - Fetches enabled SSO providers from backend
 * - Displays SSO buttons only for enabled providers
 * - Handles SSO error messages from URL parameters
 * - Checks for active recovery mode and shows recovery form; a forgotten
 *   password shows the host command that starts recovery
 * - Responsive design with consistent theming
 */

import { valibotResolver } from '@hookform/resolvers/valibot';
import { type HostStep, isHostStep } from '@mustardseednetworks/auth-ui/hoststep';
import type { JSX } from 'react';
import { useEffect, useState } from 'react';
import { type SubmitHandler, useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { RecoveryForm } from '../components/login/RecoveryForm';
import { TrustCertificate } from '../components/trust/TrustCertificate';
import { ApiActionError, useApiActionError } from '../components/ui/ApiActionError';
import type { LoginOutcome, SecondFactorOutcome } from '../hooks/useAuth';
import { LoginSchema } from '../schemas/auth';
import type { ActionErrorValue } from '../shared/ActionError';
import { FormField } from '../shared/FormField';
import { Input } from '../shared/Input';
import { button, cn, layout, radius, spacing } from '../styles/theme';
import type { RecoveryStatusResponse } from '../types/generated/recovery-status-response';

// API base URL - configurable via environment variable
const API_BASE: string = import.meta.env.VITE_API_BASE || '';

export interface LoginFormProps {
  onLogin: (username: string, password: string) => Promise<LoginOutcome>;
  /**
   * onSecondFactor completes a login that came back needing one. Without it the
   * form could take a password, be told a second factor is required, and have
   * nowhere to go — which is what locked accounts out (#2391).
   */
  onSecondFactor: (mfaToken: string, code: string) => Promise<SecondFactorOutcome>;
  isLoading: boolean;
  /** Why the previous session ended (expiry), shown above the form. */
  error: ActionErrorValue | null;
}

// Helper to extract and clear SSO error from URL
function getAndClearSsoError(): string | null {
  const params = new URLSearchParams(window.location.search);
  const errorParam = params.get('sso_error');
  if (errorParam) {
    // Clean URL without reload
    window.history.replaceState({}, '', window.location.pathname);
    return decodeURIComponent(errorParam.replace(/%20/g, ' '));
  }
  return null;
}

// SSO provider info from backend (fixes #769)
interface SsoProvider {
  name: string;
  enabled: boolean;
}

// Recovery status with its host steps validated: a step the page cannot show
// whole (file, command and shell) is dropped rather than half-shown.
interface RecoveryStatus {
  active: boolean;
  remainingTime?: number;
  triggerStep?: HostStep;
  tokenStep?: HostStep;
}

function toRecoveryStatus(data: RecoveryStatusResponse): RecoveryStatus {
  return {
    active: data.active,
    ...(data.remainingTime === undefined ? {} : { remainingTime: data.remainingTime }),
    ...(isHostStep(data.triggerStep) ? { triggerStep: data.triggerStep } : {}),
    ...(isHostStep(data.tokenStep) ? { tokenStep: data.tokenStep } : {}),
  };
}

export function LoginForm({
  onLogin,
  onSecondFactor,
  isLoading,
  error,
}: LoginFormProps): JSX.Element {
  const { t } = useTranslation('common');
  const {
    register,
    handleSubmit,
    watch,
    formState: { errors },
  } = useForm<{ username: string; password: string }>({
    resolver: valibotResolver(LoginSchema),
    defaultValues: { username: '', password: '' },
    mode: 'onBlur',
  });
  // Initialize SSO error from URL params using lazy initialization
  const [ssoError] = useState<string | null>(getAndClearSsoError);
  const ssoActionError: ActionErrorValue | null = ssoError ? { message: ssoError } : null;
  // Fetch SSO providers to conditionally show buttons (fixes #769)
  const [ssoProviders, setSsoProviders] = useState<SsoProvider[]>([]);
  // Password recovery mode state
  const [recoveryStatus, setRecoveryStatus] = useState<RecoveryStatus | null>(null);
  // Held between the password step and the code step. The password is gone by
  // this point; the mfaToken is the whole of what carries the login forward.
  const [pendingMfa, setPendingMfa] = useState<{ mfaToken: string; username: string } | null>(null);
  const [mfaCode, setMfaCode] = useState('');
  const [showRecoveryForm, setShowRecoveryForm] = useState(false);
  // The failure stays until the credentials (or the code) change, so a lockout
  // that says when to retry is still on screen while the operator reads it.
  const loginAction = useApiActionError([watch('username'), watch('password')]);
  const mfaAction = useApiActionError([pendingMfa?.mfaToken, mfaCode]);

  // Fetch recovery status on mount
  useEffect(() => {
    fetch(`${API_BASE}/api/v1/recovery/status`)
      .then((res) => (res.ok ? res.json() : { active: false }))
      .then((data: RecoveryStatusResponse) => {
        const status = toRecoveryStatus(data);
        setRecoveryStatus(status);
        // Auto-show recovery form if a token is waiting
        if (status.tokenStep) {
          setShowRecoveryForm(true);
        }
      })
      .catch(() => setRecoveryStatus({ active: false }));
  }, []);

  // Fetch enabled SSO providers on mount (fixes #769)
  useEffect(() => {
    fetch(`${API_BASE}/api/v1/sso/providers`)
      .then((res) => (res.ok ? res.json() : { providers: [] }))
      .then((data) => setSsoProviders(data.providers || []))
      .catch(() => setSsoProviders([]));
  }, []);

  // Helper to check if a provider is enabled
  const isProviderEnabled = (name: string): boolean =>
    ssoProviders.some((p) => p.name.toLowerCase() === name.toLowerCase() && p.enabled);

  // Check if any SSO provider is enabled
  const hasEnabledSso = ssoProviders.some((p) => p.enabled);

  const onSubmit: SubmitHandler<{ username: string; password: string }> = async ({
    username,
    password,
  }) => {
    const outcome = await onLogin(username, password);
    if (outcome.status === 'mfa-required') {
      setPendingMfa({ mfaToken: outcome.mfaToken, username: outcome.username });
    } else if (outcome.status === 'error') {
      loginAction.setError(outcome.error);
    }
  };

  const onSubmitSecondFactor = async (event: React.FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault();
    if (!pendingMfa) {
      return;
    }
    const outcome = await onSecondFactor(pendingMfa.mfaToken, mfaCode.trim());
    if (outcome.status === 'error') {
      mfaAction.setError(outcome.error);
    }
  };

  // Handle recovery completion - reload to get fresh login state
  const handleRecoveryComplete = (): void => {
    window.location.reload();
  };

  // Handle back to login from recovery form
  const handleBackToLogin = (): void => {
    setShowRecoveryForm(false);
  };

  // Second factor: the password was accepted and the server is waiting for a
  // code. Rendered instead of the password form, not beside it, so there is one
  // obvious thing to do.
  if (pendingMfa) {
    return (
      <div className={cn('min-h-screen', layout.flex.center, 'pad')}>
        <form onSubmit={onSubmitSecondFactor} className="w-full max-w-sm stack">
          <div className="text-center">
            <h1 className="heading-2 text-text-primary">{t('login.secondFactor.title')}</h1>
            <p className={cn('body-small text-text-muted', spacing.margin.top.inline)}>
              {t('login.secondFactor.prompt')}
            </p>
          </div>

          <FormField id="mfa-code" label={t('login.secondFactor.codeLabel')}>
            {(control) => (
              <Input
                {...control}
                data-testid="mfa-code-input"
                value={mfaCode}
                onChange={(event): void => setMfaCode(event.target.value)}
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={6}
                // The field is the only thing on this screen; taking focus saves a
                // click and matches what an authenticator app user expects.
                autoFocus
                className="text-center tracking-widest"
              />
            )}
          </FormField>

          <ApiActionError error={mfaAction.error} data-testid="login-action-error" />

          <button
            type="submit"
            data-testid="mfa-submit"
            disabled={isLoading || mfaCode.trim().length === 0}
            className={cn(
              'w-full',
              button.size.md,
              'bg-brand-primary text-on-brand',
              radius.md,
              'font-medium hover:bg-brand-accent focus:outline-none focus:ring-2 focus:ring-brand-primary focus:ring-offset-2 focus:ring-offset-surface-base disabled:control-disabled',
            )}
          >
            {isLoading ? t('status.loggingIn') : t('login.secondFactor.verify')}
          </button>

          <button
            type="button"
            className="caption text-text-muted hover:text-text-primary"
            onClick={(): void => {
              setPendingMfa(null);
              setMfaCode('');
            }}
          >
            {t('login.secondFactor.back')}
          </button>
        </form>
      </div>
    );
  }

  // The recovery page: the token step while a token is waiting, otherwise the
  // trigger step the operator asked for with "Forgot password?".
  if (showRecoveryForm && (recoveryStatus?.tokenStep || recoveryStatus?.triggerStep)) {
    return (
      <RecoveryForm
        onRecoveryComplete={handleRecoveryComplete}
        onBackToLogin={handleBackToLogin}
        {...(recoveryStatus.remainingTime === undefined
          ? {}
          : { remainingTime: recoveryStatus.remainingTime })}
        {...(recoveryStatus.triggerStep ? { triggerStep: recoveryStatus.triggerStep } : {})}
        {...(recoveryStatus.tokenStep ? { tokenStep: recoveryStatus.tokenStep } : {})}
      />
    );
  }

  return (
    <div className={cn('min-h-screen', layout.flex.center, 'pad')}>
      <div className="w-full max-w-sm">
        <div className={cn('text-center', spacing.margin.bottom.sectionLg)}>
          <div className="w-16 h-16 mx-auto text-brand-primary">
            <svg viewBox="0 0 48 48" fill="none" className="w-full h-full" aria-hidden="true">
              <circle cx="24" cy="24" r="20" stroke="currentColor" strokeWidth="2" opacity="0.3" />
              <circle cx="24" cy="24" r="14" stroke="currentColor" strokeWidth="2" opacity="0.5" />
              <circle cx="24" cy="24" r="4" fill="currentColor" />
              <line
                x1="24"
                y1="10"
                x2="24"
                y2="18"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
              />
              <line
                x1="24"
                y1="30"
                x2="24"
                y2="38"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
              />
              <line
                x1="10"
                y1="24"
                x2="18"
                y2="24"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
              />
              <line
                x1="30"
                y1="24"
                x2="38"
                y2="24"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
              />
              <line
                x1="14.1"
                y1="14.1"
                x2="19.1"
                y2="19.1"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
              />
              <line
                x1="28.9"
                y1="28.9"
                x2="33.9"
                y2="33.9"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
              />
              <line
                x1="33.9"
                y1="14.1"
                x2="28.9"
                y2="19.1"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
              />
              <line
                x1="14.1"
                y1="33.9"
                x2="19.1"
                y2="28.9"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
              />
              <circle cx="24" cy="8" r="3" fill="currentColor" />
              <circle cx="24" cy="40" r="3" fill="currentColor" />
              <circle cx="8" cy="24" r="3" fill="currentColor" />
              <circle cx="40" cy="24" r="3" fill="currentColor" />
              <circle cx="12.3" cy="12.3" r="2.5" fill="currentColor" />
              <circle cx="35.7" cy="35.7" r="2.5" fill="currentColor" />
              <circle cx="35.7" cy="12.3" r="2.5" fill="currentColor" />
              <circle cx="12.3" cy="35.7" r="2.5" fill="currentColor" />
            </svg>
          </div>
          <h1 data-testid="login-title" className={cn('heading-1', spacing.margin.top.heading)}>
            {t('app.title')}
          </h1>
          <p className={cn('body-small', spacing.margin.top.inline)}>{t('app.tagline')}</p>
        </div>

        <form
          onSubmit={handleSubmit(onSubmit)}
          className={cn(
            'bg-surface-raised',
            radius.md,
            'border border-surface-border pad-lg stack-lg',
          )}
        >
          <FormField
            id="login-username"
            label={t('labels.username')}
            {...(errors.username?.message ? { error: errors.username.message } : {})}
          >
            {(control) => (
              <Input
                {...control}
                type="text"
                required={true}
                {...register('username')}
                placeholder="admin"
              />
            )}
          </FormField>

          <FormField
            id="login-password"
            label={t('labels.password')}
            {...(errors.password?.message ? { error: errors.password.message } : {})}
          >
            {(control) => (
              <Input
                {...control}
                type="password"
                required={true}
                {...register('password')}
                placeholder="••••••••"
              />
            )}
          </FormField>

          <ApiActionError
            error={loginAction.error ?? error ?? ssoActionError}
            data-testid="login-action-error"
          />

          <button
            type="submit"
            disabled={isLoading}
            data-testid="login-submit"
            className={cn(
              'w-full',
              button.size.md,
              'bg-brand-primary text-on-brand',
              radius.md,
              'font-medium hover:bg-brand-accent focus:outline-none focus:ring-2 focus:ring-brand-primary focus:ring-offset-2 focus:ring-offset-surface-base disabled:control-disabled',
            )}
          >
            {isLoading ? t('status.loggingIn') : t('buttons.login')}
          </button>

          {recoveryStatus?.triggerStep ? (
            <button
              type="button"
              data-testid="forgot-password"
              onClick={(): void => setShowRecoveryForm(true)}
              className="caption text-text-muted hover:text-text-primary"
            >
              {t('recovery.forgotPassword')}
            </button>
          ) : null}

          {/* SSO Options - only show if any provider is enabled (fixes #769) */}
          {hasEnabledSso ? (
            <div className="flex flex-col stack">
              {isProviderEnabled('google') && (
                <button
                  type="button"
                  onClick={() => {
                    window.location.href = `${API_BASE}/api/v1/sso/login?provider=google`;
                  }}
                  className={cn(
                    'w-full',
                    button.size.md,
                    'bg-status-info text-text-inverse',
                    radius.md,
                    'font-medium hover:bg-status-info/85 focus:outline-none focus:ring-2 focus:ring-status-info focus:ring-offset-2 focus:ring-offset-surface-base disabled:control-disabled',
                  )}
                >
                  {t('buttons.signInWithGoogle')}
                </button>
              )}
              {isProviderEnabled('microsoft') && (
                <button
                  type="button"
                  onClick={() => {
                    window.location.href = `${API_BASE}/api/v1/sso/login?provider=microsoft`;
                  }}
                  className={cn(
                    'w-full',
                    button.size.md,
                    'bg-surface-sunken text-text-primary',
                    radius.md,
                    'font-medium hover:bg-surface-hover focus:outline-none focus:ring-2 focus:ring-surface-border focus:ring-offset-2 focus:ring-offset-surface-base border border-surface-border disabled:control-disabled',
                  )}
                >
                  {t('buttons.signInWithMicrosoft')}
                </button>
              )}
              {isProviderEnabled('github') && (
                <button
                  type="button"
                  onClick={() => {
                    window.location.href = `${API_BASE}/api/v1/sso/login?provider=github`;
                  }}
                  className={cn(
                    'w-full',
                    button.size.md,
                    'bg-surface-sunken text-text-primary',
                    radius.md,
                    'font-medium hover:bg-surface-hover focus:outline-none focus:ring-2 focus:ring-surface-border focus:ring-offset-2 focus:ring-offset-surface-base border border-surface-border disabled:control-disabled',
                  )}
                >
                  {t('buttons.signInWithGitHub')}
                </button>
              )}
            </div>
          ) : null}
        </form>

        <details
          className={cn('text-xs text-text-muted', spacing.margin.top.inline)}
          data-testid="sign-in-trust-certificate"
        >
          <summary className="cursor-pointer hover:text-brand-primary">
            {t('trustCertificate.signInLink')}
          </summary>
          <div className={spacing.margin.top.inline}>
            <TrustCertificate />
          </div>
        </details>
      </div>
    </div>
  );
}
