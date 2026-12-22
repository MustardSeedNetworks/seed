/**
 * SavedConfig: one saved configuration in full (seed#3583). It carries the
 * device's secrets and the daemon records each read, so nothing is fetched
 * until the operator asks for it.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiActionError, useApiActionError } from '../../components/ui/ApiActionError';
import { readDeviceConfig } from '../../hooks/useDeviceConfigs';

/** Key it by backup, so another backup starts closed. */
export function SavedConfig({ backupId }: { backupId: string }): JSX.Element {
  const { t } = useTranslation(['pages']);
  const [config, setConfig] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const action = useApiActionError([]);

  const show = async (): Promise<void> => {
    setLoading(true);
    await action.run(async () => setConfig(await readDeviceConfig(backupId)));
    setLoading(false);
  };

  const shown = config !== null;
  return (
    <div className="space-y-2">
      <Button
        data-testid="config-full-toggle"
        size="sm"
        loading={loading}
        aria-expanded={shown}
        onClick={(): void => (shown ? setConfig(null) : void show())}
      >
        {shown ? t('deviceConfigs.full.hide') : t('deviceConfigs.full.show')}
      </Button>
      <ApiActionError error={action.error} />
      {shown ? (
        <section
          data-testid="config-full"
          aria-label={t('deviceConfigs.full.label')}
          className="max-h-[32rem] overflow-auto rounded-lg border border-surface-border bg-surface-base p-3"
        >
          <pre className="min-w-max font-mono text-xs leading-5 text-text-primary">{config}</pre>
        </section>
      ) : null}
    </div>
  );
}
