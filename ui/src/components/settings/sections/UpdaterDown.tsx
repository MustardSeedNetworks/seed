/**
 * Why the updater on this host would not take an install or a rollback, and what
 * helps: the package again, the command that switches it on, or its log and the
 * command that starts it again. Who may not install learns only that an
 * administrator can see the reason. Shared by the settings section and the
 * update-available notice, each beside its own button.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import type { UpdaterDown as Down } from '../../../types/generated/update-response';
import { HostStepCommand } from '../../ui/HostStepCommand';

interface UpdaterDownProps {
  down: Down;
  testId: string;
}

export function UpdaterDown({ down, testId }: UpdaterDownProps): JSX.Element {
  const { t } = useTranslation('settings');
  const { name, fix, log, shell = 'posix' } = down;
  const text = {
    missing: t('update.updater.missing', { name }),
    off: t('update.updater.off', { name }),
    failed: t('update.updater.failed', { name }),
    unavailable: t('update.updater.unavailable'),
  }[down.state];
  return (
    <Alert tone="error" title={t('update.updater.title')} data-testid={testId}>
      <div className="stack-sm">
        <p>{text}</p>
        {log ? (
          <HostStepCommand
            step={{ command: log, shell }}
            reason={t('update.updater.log')}
            testId={`${testId}-log`}
          />
        ) : null}
        {fix ? (
          <HostStepCommand
            step={{ command: fix, shell }}
            reason={log ? t('update.updater.again') : undefined}
            testId={`${testId}-fix`}
          />
        ) : null}
        {down.state === 'unavailable' ? null : <p>{t('update.updater.retry')}</p>}
      </div>
    </Alert>
  );
}
