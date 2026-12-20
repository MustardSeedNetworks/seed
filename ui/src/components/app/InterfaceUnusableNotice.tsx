/**
 * InterfaceUnusableNotice: the selected interface cannot carry a scan, and
 * which interfaces can (D-SEED-140). Seed remembers the selection across link
 * changes, so a Mac that moves from a Thunderbolt port to Wi-Fi stays on the
 * dead port until the operator moves it; this says so by name and offers each
 * active interface. Switching goes through `onSwitch`, the rail selector's own
 * path, so an unapproved interface still waits on an administrator.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import type { InterfaceSelectionResponse } from '../../types/generated/interface-selection-response';

/** How often the open UI rereads it: a cable pulled or a network joined. */
const REFRESH_MS = 30_000;

interface InterfaceUnusableNoticeProps {
  currentInterface: string;
  onSwitch: (interfaceName: string) => void;
}

export function InterfaceUnusableNotice({
  currentInterface,
  onSwitch,
}: InterfaceUnusableNoticeProps): React.JSX.Element | null {
  const { t } = useTranslation('common');
  const { data } = useQuery({
    queryKey: ['interface-selection', currentInterface],
    queryFn: () => api.get<InterfaceSelectionResponse>('/api/v1/interface'),
    refetchInterval: REFRESH_MS,
  });

  if (!data || data.available || !data.warning) {
    return null;
  }

  return (
    <Alert tone="warning" data-testid="interface-unusable">
      <p>{data.warning}</p>
      {data.warningHint ? (
        <p className="mt-1">
          <span className="font-medium">{t('actionError.nextStep')}: </span>
          {data.warningHint}
        </p>
      ) : null}
      {data.activeInterfaces?.length ? (
        <div className="mt-2 flex flex-wrap gap-compact">
          {data.activeInterfaces.map((name) => (
            <Button
              key={name}
              variant="secondary"
              size="xs"
              onClick={() => onSwitch(name)}
              data-testid={`interface-unusable-switch-${name}`}
            >
              {t('interface.switchTo', { name })}
            </Button>
          ))}
        </div>
      ) : null}
    </Alert>
  );
}
