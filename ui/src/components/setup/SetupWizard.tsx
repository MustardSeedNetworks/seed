import { Tooltip } from '../../shared/Tooltip';
/**
 * Initial Setup Wizard Component
 *
 * Guides users through the first-time setup process for the Seed application.
 *
 * Flow:
 * 1. User pastes the setup token the daemon wrote to a file on its host
 * 2. User enters password (or accepts suggested password) and confirms it
 * 3. SetupWizard sends POST /api/v1/setup/complete with the token and password
 * 4. Server hashes and stores password
 * 5. Component automatically logs in user
 * 6. The optional SNMP community, then the EoX feed question
 * 7. Calls onComplete callback to exit setup flow
 *
 * The wizard is shown when the system detects initial setup is needed
 * (no admin password configured). It's displayed before the main application.
 */

import { valibotResolver } from '@hookform/resolvers/valibot';
import { responseToApiError } from '@mustardseednetworks/auth-ui/errors';
import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { Activity, Copy, Eye, EyeOff, Lock, Zap } from 'lucide-react';
import type React from 'react';
import { useEffect, useState } from 'react';
import { type SubmitHandler, useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import type { LoginOutcome } from '../../hooks/useAuth';
import { LogComponents, logger } from '../../lib/logger';
import { SetupWizardSchema, type SetupWizardValues } from '../../schemas/auth';
import { FormField } from '../../shared/FormField';
import { Input } from '../../shared/Input';
import { RadioGroup } from '../../shared/RadioGroup';
import { button, card, cn, icon as iconTokens, layout, radius, spacing } from '../../styles/theme';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';
import { FirstRunEoxStep } from './FirstRunEoxStep';
import { FirstRunInterfaceStep } from './FirstRunInterfaceStep';
import { FirstRunSnmpStep } from './FirstRunSnmpStep';
import { SetupSsoOptions } from './SetupSsoOptions';
import { SetupTokenField } from './SetupTokenField';

// API base URL for setup endpoints
const API_BASE: string = import.meta.env.VITE_API_BASE || '';

/**
 * Props for SetupWizard component
 */
interface SetupWizardProps {
  /** Callback invoked when setup is complete and user is logged in */
  onComplete: () => void;
  /** Function to attempt login after password is set */
  onLogin: (username: string, password: string) => Promise<LoginOutcome>;
  /** Optional pre-generated password suggestion to offer user */
  suggestedPassword?: string;
  /** The configured admin name, offered as the default. */
  username?: string;
  /** How an administrator on the host reads the setup code; doing so proves control of the host */
  setupCodeStep?: HostStep;
}

/**
 * SetupWizard Component
 *
 * Modal-like component that requires user to set admin password before
 * accessing the main application.
 */
/**
 * First-run setup flow that forces the user to create credentials before using the app.
 */
export function SetupWizard({
  onComplete,
  onLogin,
  suggestedPassword,
  username: defaultUsername = 'admin',
  setupCodeStep,
}: SetupWizardProps): React.JSX.Element {
  const { t } = useTranslation('setup');
  const { t: tCommon } = useTranslation('common');
  // Default to custom password entry - more secure UX
  const [passwordMode, setPasswordMode] = useState<'generated' | 'custom'>('custom');
  const [showPassword, setShowPassword] = useState(false);
  const [copied, setCopied] = useState(false);
  // Credentials, then approving the interface Seed uses (D-SEED-128), then
  // the optional SNMP community discovery needs to identify what it finds
  // (#2722), then the admin's EoX feed answer (#3460). `needsSetup` in useSetupState is a local flag flipped only by
  // onComplete, so holding the call here is what keeps the later steps mounted.
  const [step, setStep] = useState<'password' | 'interface' | 'snmp' | 'eox'>('password');

  const {
    register,
    handleSubmit,
    setValue,
    watch,
    formState: { errors, isSubmitting },
  } = useForm<SetupWizardValues>({
    resolver: valibotResolver(SetupWizardSchema),
    defaultValues: { setupToken: '', username: defaultUsername, password: '', confirmPassword: '' },
    mode: 'onBlur',
  });

  // Kept until the token or a password is edited, so the server's reason and
  // next step stay readable while the operator fixes what it names.
  const submitAction = useApiActionError([
    watch('setupToken'),
    watch('username'),
    watch('password'),
    watch('confirmPassword'),
  ]);

  // Update password fields when switching to generated mode
  useEffect(() => {
    if (passwordMode === 'generated' && suggestedPassword) {
      setValue('password', suggestedPassword, { shouldValidate: true, shouldDirty: true });
      setValue('confirmPassword', suggestedPassword, { shouldValidate: true, shouldDirty: true });
    }
  }, [passwordMode, suggestedPassword, setValue]);

  const handleCopyPassword = async (): Promise<void> => {
    if (suggestedPassword) {
      await navigator.clipboard.writeText(suggestedPassword);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    }
  };

  const handlePasswordModeChange = (mode: 'generated' | 'custom'): void => {
    setPasswordMode(mode);
    if (mode === 'generated' && suggestedPassword) {
      setValue('password', suggestedPassword, { shouldValidate: true, shouldDirty: true });
      setValue('confirmPassword', suggestedPassword, { shouldValidate: true, shouldDirty: true });
      setShowPassword(true);
    } else {
      setValue('password', '', { shouldValidate: false });
      setValue('confirmPassword', '', { shouldValidate: false });
      setShowPassword(false);
    }
  };

  const onSubmit: SubmitHandler<SetupWizardValues> = async ({
    setupToken,
    username,
    password: submittedPassword,
  }) => {
    logger.info(LogComponents.SETUP, 'Setup submission started', { username });

    // Step 1: Complete setup (set password on server)
    const completed = await submitAction.run(async () => {
      const response = await fetch(`${API_BASE}/api/v1/setup/complete`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password: submittedPassword, setupToken }),
      });
      if (!response.ok) {
        throw await responseToApiError(response);
      }
    });
    if (!completed.ok) {
      logger.error(LogComponents.SETUP, 'Setup complete request failed', null, {
        code: completed.error.code,
        requestId: completed.error.requestId,
        username,
      });
      return;
    }

    logger.info(LogComponents.SETUP, 'Setup complete request succeeded', { username });

    // First run cannot have a second factor enrolled yet, so anything other
    // than a finished login is a failure here.
    const outcome = await onLogin(username, submittedPassword);
    if (outcome.status !== 'ok') {
      submitAction.setError(
        outcome.status === 'error'
          ? { ...outcome.error, message: `${t('errors.loginFailed')} ${outcome.error.message}` }
          : { message: t('errors.loginFailed') },
      );
      logger.error(LogComponents.SETUP, 'Auto-login after setup failed', null, { username });
      return;
    }

    logger.info(LogComponents.SETUP, 'Setup wizard completed - user logged in', { username });
    // The session exists from here on, which is what the approval and
    // credential endpoints (CSRF, a role) need.
    setStep('interface');
  };

  // Cross-field error (passwords don't match) from valibot v.check().
  const rootErrors = errors.root;
  const crossFieldError = rootErrors
    ? Object.values(rootErrors).find(
        (e): e is { message: string } =>
          typeof e === 'object' && e !== null && 'message' in e && typeof e.message === 'string',
      )
    : undefined;

  if (step === 'interface') {
    return <FirstRunInterfaceStep onDone={(): void => setStep('snmp')} />;
  }
  if (step === 'snmp') {
    return <FirstRunSnmpStep onDone={(): void => setStep('eox')} />;
  }
  if (step === 'eox') {
    return <FirstRunEoxStep onDone={onComplete} />;
  }

  return (
    <div className={cn('min-h-screen bg-surface-base', layout.flex.center, 'pad')}>
      <div className="w-full max-w-md">
        <div className={cn('text-center', spacing.margin.bottom.sectionLg)}>
          <div className="w-16 h-16 mx-auto flex-center rounded-2xl bg-brand-primary text-on-brand">
            <Activity className="w-8 h-8" />
          </div>
          <h1 className={cn('heading-2', spacing.margin.top.heading)}>{t('welcome.title')}</h1>
          <p className={cn('body-small', spacing.margin.top.inline)}>{t('welcome.subtitle')}</p>
        </div>

        <form
          onSubmit={handleSubmit(onSubmit)}
          className={cn(card.base, card.variant.default, card.padding.lg)}
        >
          <SetupTokenField
            registration={register('setupToken')}
            error={errors.setupToken?.message}
            {...(setupCodeStep ? { step: setupCodeStep } : {})}
          />

          <div className={spacing.margin.bottom.content}>
            <FormField
              id="setup-username"
              label={t('username.label')}
              required
              hint={t('username.hint')}
              {...(errors.username ? { error: errors.username.message } : {})}
            >
              {(control) => (
                <Input
                  {...control}
                  type="text"
                  autoComplete="username"
                  required={true}
                  data-testid="setup-username"
                  {...register('username')}
                />
              )}
            </FormField>
          </div>

          {/* Password mode selection */}
          <div className={cn(spacing.margin.bottom.section, 'stack-sm')}>
            <RadioGroup
              label={t('password.chooseMethod')}
              name="passwordMode"
              value={passwordMode}
              onValueChange={(mode): void =>
                handlePasswordModeChange(mode === 'generated' ? 'generated' : 'custom')
              }
              options={[
                {
                  value: 'custom',
                  label: (
                    <span className="flex items-center gap-compact">
                      <Lock className={iconTokens.size.sm} />
                      {t('password.custom.title')}
                    </span>
                  ),
                  description: t('password.custom.description'),
                },
                ...(suggestedPassword
                  ? [
                      {
                        value: 'generated',
                        label: (
                          <span className="flex items-center gap-compact">
                            <Zap className={iconTokens.size.sm} />
                            {t('password.generated.title')}
                          </span>
                        ),
                        description: t('password.generated.description'),
                      },
                    ]
                  : []),
              ]}
            />
            {passwordMode === 'generated' && (
              <div
                className={cn(
                  spacing.margin.top.inline,
                  spacing.pad.sm,
                  'bg-surface-sunken',
                  radius.default,
                )}
              >
                <div className={cn(layout.inline.default)}>
                  <code className="flex-1 font-mono body-small text-brand-primary select-all break-all">
                    {suggestedPassword}
                  </code>
                  <Tooltip text={t('buttons.copy')}>
                    <button
                      aria-label={t('buttons.copy')}
                      type="button"
                      onClick={handleCopyPassword}
                      className={cn(
                        button.size.xs,
                        'text-text-muted hover:text-text-primary border border-surface-border',
                        radius.md,
                        'hover:bg-surface-base transition-colors shrink-0 p-1.5',
                      )}
                    >
                      <Copy className="w-3.5 h-3.5" />
                    </button>
                  </Tooltip>
                </div>
                {copied ? (
                  <p className={cn('caption text-status-success', spacing.margin.top.inline)}>
                    {tCommon('buttons.copied')}
                  </p>
                ) : null}
                <p className={cn('caption text-status-warning', spacing.margin.top.inline)}>
                  {t('password.generated.saveWarning')}
                </p>
              </div>
            )}
          </div>

          {passwordMode === 'custom' && (
            <>
              <div className={spacing.margin.bottom.content}>
                <FormField
                  id="setup-password"
                  label={t('password.label')}
                  required
                  hint={t('password.minLength')}
                >
                  {(control) => (
                    <div className="relative">
                      <Input
                        {...control}
                        type={showPassword ? 'text' : 'password'}
                        required={true}
                        minLength={12}
                        data-testid="setup-password"
                        {...register('password')}
                        className="pr-10"
                        placeholder={t('password.placeholder')}
                      />
                      <button
                        type="button"
                        onClick={(): void => setShowPassword(!showPassword)}
                        className="absolute right-2 top-1/2 -translate-y-1/2 flex h-6 w-6 items-center justify-center text-text-muted hover:text-text-primary"
                        aria-label={
                          showPassword
                            ? tCommon('buttons.hidePassword')
                            : tCommon('buttons.showPassword')
                        }
                      >
                        {showPassword ? (
                          <EyeOff className={iconTokens.size.md} />
                        ) : (
                          <Eye className={iconTokens.size.md} />
                        )}
                      </button>
                    </div>
                  )}
                </FormField>
              </div>

              <div className={spacing.margin.bottom.section}>
                <FormField
                  id="setup-confirm-password"
                  label={t('password.confirm.label')}
                  required
                  {...(errors.confirmPassword ? { error: errors.confirmPassword.message } : {})}
                >
                  {(control) => (
                    <Input
                      {...control}
                      type={showPassword ? 'text' : 'password'}
                      required={true}
                      data-testid="setup-confirm-password"
                      {...register('confirmPassword')}
                      placeholder={t('password.confirm.placeholder')}
                    />
                  )}
                </FormField>
              </div>
            </>
          )}

          {crossFieldError ? (
            <div
              role="alert"
              className={cn(
                spacing.margin.bottom.content,
                'pad-sm bg-status-error/10 border border-status-error/20',
                radius.md,
                'text-status-error-strong body-small',
              )}
            >
              {crossFieldError.message}
            </div>
          ) : null}
          <ApiActionError error={submitAction.error} data-testid="setup-action-error" />

          <button
            type="submit"
            data-testid="setup-submit"
            disabled={isSubmitting}
            className={cn(button.base, button.variant.primary, button.size.md, 'w-full')}
          >
            {isSubmitting ? t('buttons.settingUp') : t('buttons.completeSetup')}
          </button>

          <SetupSsoOptions />
        </form>
      </div>
    </div>
  );
}
