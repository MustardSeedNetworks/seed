import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { HostCommand } from '@mustardseednetworks/ui-shared/HostCommand';
import type React from 'react';
import { useTranslation } from 'react-i18next';
import { useCopyButton } from '../../hooks/useCopyButton';

interface HostStepCommandProps {
  /** From the daemon: the exact command for its platform and account. */
  step: Pick<HostStep, 'command' | 'shell'>;
  /** Why this step has to happen on the host, in the page's own words, unless they are above it. */
  reason?: string;
  testId: string;
}

/**
 * A step only an administrator on the Seed host can take, which no page can
 * stand in for: why, where to run it, and the exact command, selectable and
 * with a Copy button. Where the clipboard is missing or refuses, the command
 * can still be selected by hand.
 */
export function HostStepCommand({
  step,
  reason,
  testId,
}: HostStepCommandProps): React.ReactElement {
  const { t } = useTranslation('common');
  const copyButton = useCopyButton();

  return (
    <div data-testid={testId} className="stack-sm">
      {reason ? <p className="body-small text-text-secondary">{reason}</p> : null}
      <HostCommand
        {...copyButton}
        command={step.command}
        where={
          step.shell === 'powershell-admin'
            ? t('hostStep.shell.powershellAdmin')
            : t('hostStep.shell.posix')
        }
        data-testid={`${testId}-command`}
      />
    </div>
  );
}
