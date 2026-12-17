/**
 * Initial Setup Wizard Component
 *
 * Guides users through the first-time setup process for the Seed application.
 *
 * Flow:
 * 1. User pastes the setup code the daemon wrote to a file on its host
 * 2. User picks the admin name and enters and confirms a password
 * 3. SetupWizard sends POST /api/v1/setup/complete with the code, name and password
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
import type { SetupCompleteRequest, SetupStatus } from '@mustardseednetworks/auth-ui/firstrun';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Activity, Eye, EyeOff } from 'lucide-react';
import type React from 'react';
import { useState } from 'react';
import { type SubmitHandler, useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import type { LoginOutcome } from '../../hooks/useAuth';
import { LogComponents, logger } from '../../lib/logger';
import { SetupWizardSchema, type SetupWizardValues } from '../../schemas/auth';
import { button, card, cn, icon as iconTokens, layout, radius, spacing } from '../../styles/theme';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';
import { FirstRunEoxStep } from './FirstRunEoxStep';
import { FirstRunInterfaceStep } from './FirstRunInterfaceStep';
import { FirstRunSnmpStep } from './FirstRunSnmpStep';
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
  /**
   * The pending setup status: the admin name to offer, how an administrator
   * on the host reads the setup code (doing so proves control of the host),
   * and when that code expires.
   */
  status?: SetupStatus;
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
export function SetupWizard({ onComplete, onLogin, status }: SetupWizardProps): React.JSX.Element {
  const { t } = useTranslation('setup');
  const { t: tCommon } = useTranslation('common');
  const [showPassword, setShowPassword] = useState(false);
  // Credentials, then approving the interface Seed uses (D-SEED-128), then
  // the optional SNMP community discovery needs to identify what it finds
  // (#2722), then the admin's EoX feed answer (#3460). `needsSetup` in useSetupState is a local flag flipped only by
  // onComplete, so holding the call here is what keeps the later steps mounted.
  const [step, setStep] = useState<'password' | 'interface' | 'snmp' | 'eox'>('password');

  const {
    register,
    handleSubmit,
    watch,
    formState: { errors, isSubmitting },
  } = useForm<SetupWizardValues>({
    resolver: valibotResolver(SetupWizardSchema),
    defaultValues: {
      code: '',
      username: status?.defaultUsername ?? 'admin',
      password: '',
      confirmPassword: '',
    },
    mode: 'onBlur',
  });

  // Kept until the code or a password is edited, so the server's reason and
  // next step stay readable while the operator fixes what it names.
  const submitAction = useApiActionError([
    watch('code'),
    watch('username'),
    watch('password'),
    watch('confirmPassword'),
  ]);

  const onSubmit: SubmitHandler<SetupWizardValues> = async ({
    code,
    username,
    password: submittedPassword,
  }) => {
    logger.info(LogComponents.SETUP, 'Setup submission started', { username });

    // Step 1: Complete setup (set password on server)
    const completed = await submitAction.run(async () => {
      const response = await fetch(`${API_BASE}/api/v1/setup/complete`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          code,
          username,
          password: submittedPassword,
        } satisfies SetupCompleteRequest),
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
            registration={register('code')}
            error={errors.code?.message}
            {...(status?.setupCodeStep ? { step: status.setupCodeStep } : {})}
            {...(status?.expiresAt ? { expiresAt: status.expiresAt } : {})}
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
        </form>
      </div>
    </div>
  );
}
