/**
 * RecoveryForm Component
 *
 * Password recovery form for Seed application.
 * Migrated to react-hook-form + valibot per #1201.
 */

import { valibotResolver } from '@hookform/resolvers/valibot';
import { responseToApiError } from '@mustardseednetworks/auth-ui/errors';
import type { RecoveryCompleteRequest } from '@mustardseednetworks/auth-ui/firstrun';
import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Eye, EyeOff, KeyRound, Lock, Timer } from 'lucide-react';
import type React from 'react';
import { useEffect, useState } from 'react';
import { type SubmitHandler, useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { RecoveryCompleteSchema } from '../../schemas/auth';
import { alert, button, cn, icon, layout, radius, spacing } from '../../styles/theme';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';
import { HostStepCommand } from '../ui/HostStepCommand';

// API base URL - configurable via environment variable
const API_BASE: string = import.meta.env.VITE_API_BASE || '';

// Minimum password length (matches setup-wizard, mirrored in schema)
export const MIN_PASSWORD_LENGTH = 12;

export interface RecoveryFormProps {
  /** Callback when recovery is complete */
  onRecoveryComplete: () => void;
  /** Callback to return to login */
  onBackToLogin: () => void;
  /** RFC 3339 time the outstanding token stops working. */
  expiresAt?: string;
  /** Creates the trigger file that asks the daemon for a token. */
  triggerStep?: HostStep;
  /** Prints the outstanding token; present only while one is. */
  tokenStep?: HostStep;
}

interface RecoveryFormFields {
  token: string;
  password: string;
  confirmPassword: string;
}

// secondsUntil is the whole seconds left before expiresAt, or 0 without one.
function secondsUntil(expiresAt: string | undefined): number {
  if (!expiresAt) {
    return 0;
  }
  return Math.max(0, Math.floor((Date.parse(expiresAt) - Date.now()) / 1000));
}

export function RecoveryForm({
  onRecoveryComplete,
  onBackToLogin,
  expiresAt,
  triggerStep,
  tokenStep,
}: RecoveryFormProps): React.ReactElement {
  const { t } = useTranslation('common');
  const { t: tErrors } = useTranslation('errors');
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [remainingTime, setRemainingTime] = useState(() => secondsUntil(expiresAt));

  const {
    register,
    handleSubmit,
    watch,
    formState: { errors, isSubmitting },
  } = useForm<RecoveryFormFields>({
    resolver: valibotResolver(RecoveryCompleteSchema),
    defaultValues: { token: '', password: '', confirmPassword: '' },
    mode: 'onBlur',
  });

  const submitAction = useApiActionError([
    watch('token'),
    watch('password'),
    watch('confirmPassword'),
  ]);

  // Countdown timer for token expiry
  useEffect(() => {
    if (remainingTime <= 0) {
      return;
    }
    const interval = setInterval(() => {
      setRemainingTime((prev) => {
        if (prev <= 1) {
          clearInterval(interval);
          return 0;
        }
        return prev - 1;
      });
    }, 1000);
    return (): void => clearInterval(interval);
  }, [remainingTime]);

  const formatTime = (seconds: number): string => {
    const mins = Math.floor(seconds / 60);
    const secs = seconds % 60;
    return `${mins}:${secs.toString().padStart(2, '0')}`;
  };

  const onSubmit: SubmitHandler<RecoveryFormFields> = async ({ token, password }) => {
    const result = await submitAction.run(async () => {
      const response = await fetch(`${API_BASE}/api/v1/recovery/complete`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token: token.trim(), password } satisfies RecoveryCompleteRequest),
      });
      if (!response.ok) {
        throw await responseToApiError(response);
      }
      const data = (await response.json()) as { success?: boolean; message?: string };
      if (!data.success) {
        throw { code: 'precondition', message: data.message || tErrors('recovery.failed') };
      }
    });
    if (result.ok) {
      onRecoveryComplete();
    }
  };

  // Cross-field error (passwords don't match) from valibot v.check().
  const rootErrors = errors.root;
  const crossFieldError = rootErrors
    ? Object.values(rootErrors).find(
        (e): e is { message: string } =>
          typeof e === 'object' && e !== null && 'message' in e && typeof e.message === 'string',
      )
    : undefined;

  return (
    <div className={cn('min-h-screen', layout.flex.center, 'pad')}>
      <div className="w-full max-w-md">
        {/* Header */}
        <div className={cn('text-center', spacing.margin.bottom.section)}>
          <div className={cn('w-16 h-16 mx-auto text-status-warning', layout.flex.center)}>
            <KeyRound className={icon.size['2xl']} />
          </div>
          <h1 className={cn('heading-1', spacing.margin.top.heading)}>{t('recovery.title')}</h1>
          <p className={cn('body-small', spacing.margin.top.inline)}>
            {tokenStep ? t('recovery.subtitle') : t('recovery.requestSubtitle')}
          </p>
        </div>

        {/* Timer Warning */}
        {remainingTime > 0 ? (
          <div
            className={cn(
              alert.base,
              remainingTime < 120 ? alert.variant.warning : alert.variant.info,
              spacing.margin.bottom.section,
              layout.flex.center,
            )}
          >
            <Timer className={icon.size.sm} />
            <span className="ml-inline">
              {t('recovery.timeRemaining', { value: formatTime(remainingTime) })}
            </span>
          </div>
        ) : null}

        {/* The host step: read the token while one is outstanding, otherwise
            create the trigger that asks for one. */}
        {tokenStep || triggerStep ? (
          <div
            className={cn(
              'bg-surface-sunken',
              radius.md,
              'border border-surface-border pad',
              spacing.margin.bottom.section,
            )}
          >
            <h2 className={cn('heading-4', spacing.margin.bottom.inline)}>
              {t('recovery.instructions.title')}
            </h2>
            {tokenStep ? (
              <HostStepCommand
                step={tokenStep}
                reason={t('recovery.tokenWhy')}
                testId="recovery-token-step"
              />
            ) : null}
            {!tokenStep && triggerStep ? (
              <HostStepCommand
                step={triggerStep}
                reason={t('recovery.triggerWhy')}
                testId="recovery-trigger-step"
              />
            ) : null}
          </div>
        ) : null}

        {/* Without a token there is nothing to submit yet: the operator creates
            the trigger on the host and reloads. */}
        {tokenStep ? null : (
          <div className="stack-sm">
            <button
              type="button"
              data-testid="recovery-reload"
              onClick={(): void => window.location.reload()}
              className={cn(
                'w-full',
                button.size.md,
                'bg-brand-primary text-on-brand',
                radius.md,
                'font-medium hover:bg-brand-accent',
                'focus:outline-none focus:ring-2 focus:ring-brand-primary',
                'focus:ring-offset-2 focus:ring-offset-surface-base',
              )}
            >
              {t('recovery.reload')}
            </button>
            <button
              type="button"
              onClick={onBackToLogin}
              className={cn(
                'w-full',
                button.size.sm,
                'text-text-secondary hover:text-text-primary',
                'focus:outline-none focus:underline',
              )}
            >
              {t('recovery.backToLogin')}
            </button>
          </div>
        )}

        {/* Recovery Form */}
        {tokenStep ? (
          <form
            onSubmit={handleSubmit(onSubmit)}
            className={cn(
              'bg-surface-raised',
              radius.md,
              'border border-surface-border pad-lg stack-lg',
            )}
          >
            {/* Token Input */}
            <FormField
              id="recovery-token"
              label={t('recovery.tokenLabel')}
              required
              error={errors.token?.message}
              size="lg"
            >
              {(control) => (
                <div className="relative">
                  <KeyRound
                    className={cn(
                      icon.size.sm,
                      'absolute left-3 top-1/2 -translate-y-1/2 text-text-muted',
                    )}
                  />
                  <Input
                    {...control}
                    type="text"
                    required={true}
                    {...register('token')}
                    className="pl-10 font-mono"
                    placeholder={t('recovery.tokenPlaceholder')}
                    autoComplete="off"
                    spellCheck={false}
                  />
                </div>
              )}
            </FormField>

            {/* New Password Input */}
            <FormField
              id="recovery-password"
              label={t('recovery.newPasswordLabel')}
              required
              size="lg"
              {...(errors.password
                ? { error: errors.password.message }
                : { hint: t('recovery.passwordRequirement', { min: MIN_PASSWORD_LENGTH }) })}
            >
              {(control) => (
                <div className="relative">
                  <Lock
                    className={cn(
                      icon.size.sm,
                      'absolute left-3 top-1/2 -translate-y-1/2 text-text-muted',
                    )}
                  />
                  <Input
                    {...control}
                    type={showPassword ? 'text' : 'password'}
                    required={true}
                    {...register('password')}
                    className="pl-10 pr-10"
                    placeholder="••••••••••••"
                  />
                  <button
                    type="button"
                    onClick={(): void => setShowPassword(!showPassword)}
                    className={cn(
                      'absolute right-3 top-1/2 -translate-y-1/2 text-text-muted',
                      'hover:text-text-primary focus:outline-none',
                    )}
                    aria-label={
                      showPassword ? t('buttons.hidePassword') : t('buttons.showPassword')
                    }
                  >
                    {showPassword ? (
                      <EyeOff className={icon.size.sm} />
                    ) : (
                      <Eye className={icon.size.sm} />
                    )}
                  </button>
                </div>
              )}
            </FormField>

            {/* Confirm Password Input */}
            <FormField
              id="recovery-confirm-password"
              label={t('recovery.confirmPasswordLabel')}
              required
              error={errors.confirmPassword?.message}
              size="lg"
            >
              {(control) => (
                <div className="relative">
                  <Lock
                    className={cn(
                      icon.size.sm,
                      'absolute left-3 top-1/2 -translate-y-1/2 text-text-muted',
                    )}
                  />
                  <Input
                    {...control}
                    aria-invalid={crossFieldError ? true : control['aria-invalid']}
                    type={showConfirmPassword ? 'text' : 'password'}
                    required={true}
                    {...register('confirmPassword')}
                    className="pl-10 pr-10"
                    placeholder="••••••••••••"
                  />
                  <button
                    type="button"
                    onClick={(): void => setShowConfirmPassword(!showConfirmPassword)}
                    className={cn(
                      'absolute right-3 top-1/2 -translate-y-1/2 text-text-muted',
                      'hover:text-text-primary focus:outline-none',
                    )}
                    aria-label={
                      showConfirmPassword ? t('buttons.hidePassword') : t('buttons.showPassword')
                    }
                  >
                    {showConfirmPassword ? (
                      <EyeOff className={icon.size.sm} />
                    ) : (
                      <Eye className={icon.size.sm} />
                    )}
                  </button>
                </div>
              )}
            </FormField>

            {/* Cross-field error (passwords don't match) */}
            {crossFieldError ? (
              <div role="alert" className={cn(alert.base, alert.variant.error)}>
                {crossFieldError.message}
              </div>
            ) : null}

            <ApiActionError error={submitAction.error} data-testid="recovery-action-error" />

            {/* Submit Button */}
            <button
              type="submit"
              disabled={isSubmitting}
              className={cn(
                'w-full',
                button.size.md,
                'bg-brand-primary text-on-brand',
                radius.md,
                'font-medium hover:bg-brand-accent',
                'focus:outline-none focus:ring-2 focus:ring-brand-primary',
                'focus:ring-offset-2 focus:ring-offset-surface-base',
                'disabled:control-disabled disabled:cursor-not-allowed',
              )}
            >
              {isSubmitting ? t('recovery.submitting') : t('recovery.submit')}
            </button>

            {/* Back to Login Link */}
            <button
              type="button"
              onClick={onBackToLogin}
              className={cn(
                'w-full',
                button.size.sm,
                'text-text-secondary hover:text-text-primary',
                'focus:outline-none focus:underline',
              )}
            >
              {t('recovery.backToLogin')}
            </button>
          </form>
        ) : null}

        {/* Security Note */}
        <p className={cn('caption text-text-muted text-center', spacing.margin.top.section)}>
          {t('recovery.securityNote')}
        </p>
      </div>
    </div>
  );
}
