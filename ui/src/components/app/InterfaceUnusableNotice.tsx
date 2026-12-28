/**
 * InterfaceUnusableNotice: the selected interface cannot carry a scan, and
 * which interfaces can (D-SEED-140). Seed remembers the selection across link
 * changes, so a Mac that moves from a Thunderbolt port to Wi-Fi stays on the
 * dead port until the operator moves it; this says so by name and offers each
 * active interface. Switching goes through `onSwitch`, the rail selector's own
 * path, so an unapproved interface still waits on an administrator. It also says
 * when Seed uses another interface only until the chosen one is back, and when it may not
 * scan on this one yet.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { useTranslation } from 'react-i18next';
import type { InterfaceSelectionResponse } from '../../types/generated/interface-selection-response';

interface InterfaceUnusableNoticeProps {
  selection: InterfaceSelectionResponse | undefined;
  onSwitch: (interfaceName: string) => void;
}

export function InterfaceUnusableNotice({
  selection,
  onSwitch,
}: InterfaceUnusableNoticeProps): React.JSX.Element | null {
  const { t } = useTranslation('common');
  const awaited = selection?.awaitedMessage ? (
    <Alert tone="info" data-testid="interface-awaited">
      {selection.awaitedMessage}
    </Alert>
  ) : null;

  if (selection?.notApproved) {
    return (
      <>
        {awaited}
        <Alert tone="warning" data-testid="interface-not-approved">
          <p>{selection.notApproved}</p>
          <NextStep hint={selection.notApprovedHint} />
        </Alert>
      </>
    );
  }
  if (!selection || selection.available || !selection.warning) {
    return awaited;
  }

  return (
    <>
      {awaited}
      <Alert tone="warning" data-testid="interface-unusable">
        <p>{selection.warning}</p>
        <NextStep hint={selection.warningHint} />
        {selection.activeInterfaces?.length ? (
          <div className="mt-2 flex flex-wrap gap-compact">
            {selection.activeInterfaces.map((name) => (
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
    </>
  );
}

function NextStep({ hint }: { hint?: string }): React.JSX.Element | null {
  const { t } = useTranslation('common');
  return hint ? (
    <p className="mt-1">
      <span className="font-medium">{t('actionError.nextStep')} </span>
      {hint}
    </p>
  ) : null;
}
