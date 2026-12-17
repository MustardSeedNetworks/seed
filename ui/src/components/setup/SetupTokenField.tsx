import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import type React from 'react';
import type { UseFormRegisterReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { cn, spacing } from '../../styles/theme';
import { HostStepCommand } from '../ui/HostStepCommand';

interface SetupTokenFieldProps {
  registration: UseFormRegisterReturn<'code'>;
  error?: string;
  /** How an administrator on the host reads the code; doing so proves host access. */
  step?: HostStep;
  /** RFC 3339 time the outstanding code stops working. */
  expiresAt?: string;
}

/**
 * The setup code the operator reads from a file on the seed host. The daemon
 * never sends it over HTTP, so a network peer cannot finish setup.
 */
export function SetupTokenField({
  registration,
  error,
  step,
  expiresAt,
}: SetupTokenFieldProps): React.JSX.Element {
  const { t } = useTranslation('setup');
  const expires = expiresAt ? new Date(expiresAt) : undefined;
  return (
    <div className={cn(spacing.margin.bottom.content, 'stack')}>
      {step ? (
        <HostStepCommand step={step} reason={t('setupToken.why')} testId="setup-code-step" />
      ) : null}
      {expires && !Number.isNaN(expires.getTime()) ? (
        <p className="caption text-text-muted" data-testid="setup-code-expires">
          {t('setupToken.expires', { time: expires.toLocaleTimeString() })}
        </p>
      ) : null}
      <FormField
        id="setup-token"
        label={t('setupToken.label')}
        required
        {...(step ? { hint: t('setupToken.help') } : {})}
        {...(error ? { error } : {})}
      >
        {(control) => (
          <Input
            {...control}
            data-testid="setup-token"
            type="password"
            autoComplete="off"
            required={true}
            {...registration}
            placeholder={t('setupToken.placeholder')}
          />
        )}
      </FormField>
    </div>
  );
}
