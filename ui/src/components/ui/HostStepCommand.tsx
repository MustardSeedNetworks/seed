import type { HostStep } from '@mustardseednetworks/auth-ui/hoststep';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { cn, radius } from '../../styles/theme';

interface HostStepCommandProps {
  /** From the daemon: the exact command for its platform and account. */
  step: HostStep;
  /** Why this step has to happen on the host, in the page's own words. */
  reason: string;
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
  const [copied, setCopied] = useState(false);

  const copy = (): void => {
    navigator.clipboard?.writeText(step.command).then(
      () => {
        setCopied(true);
        setTimeout(() => setCopied(false), 2000);
      },
      () => undefined,
    );
  };

  return (
    <div data-testid={testId} className="stack-sm">
      <p className="body-small text-text-secondary">{reason}</p>
      <p data-testid={`${testId}-shell`} className="caption text-text-muted">
        {step.shell === 'powershell-admin'
          ? t('hostStep.shell.powershellAdmin')
          : t('hostStep.shell.posix')}
      </p>
      <div
        className={cn(
          'flex min-w-0 items-center gap-2 border border-surface-border bg-surface-sunken px-3 py-2',
          radius.md,
        )}
      >
        <code
          data-testid={`${testId}-command`}
          className="code min-w-0 flex-1 select-all break-all"
        >
          {step.command}
        </code>
        <Button size="sm" variant="secondary" onClick={copy} data-testid={`${testId}-copy`}>
          {copied ? t('hostStep.copied') : t('hostStep.copy')}
        </Button>
      </div>
    </div>
  );
}
