import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import type React from 'react';
import type { UseFormRegisterReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { FormField } from '../../shared/FormField';
import { Input } from '../../shared/Input';
import { cn, spacing } from '../../styles/theme';
import { HostStepCommand } from '../ui/HostStepCommand';

interface SetupTokenFieldProps {
  registration: UseFormRegisterReturn<'setupToken'>;
  error?: string;
  /** How an administrator on the host reads the code; doing so proves host access. */
  step?: HostStep;
}

/**
 * The setup code the operator reads from a file on the seed host. The daemon
 * never sends it over HTTP, so a network peer cannot finish setup.
 */
export function SetupTokenField({
  registration,
  error,
  step,
}: SetupTokenFieldProps): React.JSX.Element {
  const { t } = useTranslation('setup');
  return (
    <div className={cn(spacing.margin.bottom.content, 'stack')}>
      {step ? (
        <HostStepCommand step={step} reason={t('setupToken.why')} testId="setup-code-step" />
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
