/**
 * InterfacesSettings Component
 *
 * Settings → Network Interfaces panel for the multi_interface feature
 * (seed#1192). Lists the active profile's ethernet + Wi-Fi interfaces
 * and lets the operator add, remove, and set-active. Free / Starter
 * tiers are capped server-side at 1 ethernet + 1 Wi-Fi; the add button
 * is disabled with an explanatory message once the cap is reached and
 * the operator lacks multi_interface.
 *
 * The actual probe-loop fan-out across multiple interfaces is a
 * follow-up on the monitor pool — this panel persists the slice; the
 * primary (active) interface continues to be the one that's actively
 * monitored today.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLicense } from '../../../contexts/LicenseContext';
import { useProfileContext } from '../../../contexts/profileContext';
import { useRole } from '../../../contexts/RoleContext';
import { Check, Plus, Trash2, Wifi } from '../../ui/Icons';

type IfaceKind = 'ethernet' | 'wifi';

export function InterfacesSettings(): React.ReactElement {
  const { t } = useTranslation(['settings', 'errors', 'common']);
  const { canWrite } = useRole();
  const readOnlyReason = canWrite ? undefined : t('settings:common.readOnly');
  const { status: licenseStatus } = useLicense();
  const {
    getAllEthernetInterfaces,
    getAllWifiInterfaces,
    getEthernetInterface,
    getWifiInterface,
    addEthernetInterface,
    addWifiInterface,
    removeEthernetInterface,
    removeWifiInterface,
    setActiveEthernetInterface,
    setActiveWifiInterface,
  } = useProfileContext();

  const [newEthernetName, setNewEthernetName] = useState('');
  const [newWifiName, setNewWifiName] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [removeTarget, setRemoveTarget] = useState<{ kind: IfaceKind; name: string } | null>(null);

  const ethernetInterfaces = getAllEthernetInterfaces();
  const wifiInterfaces = getAllWifiInterfaces();
  const activeEthernet = getEthernetInterface();
  const activeWifi = getWifiInterface();

  const hasMultiInterface = Boolean(licenseStatus?.features?.includes?.('multi_interface'));

  // Operator may always have 1 ethernet + 1 wifi without multi_interface;
  // adding a SECOND of either type is the gated action.
  const canAddEthernet = hasMultiInterface || ethernetInterfaces.length < 1;
  const canAddWifi = hasMultiInterface || wifiInterfaces.length < 1;

  const handleAdd = async (kind: IfaceKind, name: string): Promise<void> => {
    const trimmed = name.trim();
    if (!trimmed) return;
    setError(null);
    const ok =
      kind === 'ethernet'
        ? await addEthernetInterface(trimmed, true)
        : await addWifiInterface(trimmed, true);
    if (!ok) {
      setError(t('errors:profile.multiInterfaceRequired'));
      return;
    }
    if (kind === 'ethernet') setNewEthernetName('');
    else setNewWifiName('');
  };

  const handleRemove = async (kind: IfaceKind, name: string): Promise<void> => {
    setRemoveTarget(null);
    setError(null);
    if (kind === 'ethernet') {
      await removeEthernetInterface(name);
    } else {
      await removeWifiInterface(name);
    }
  };

  const handleSetActive = async (kind: IfaceKind, name: string): Promise<void> => {
    setError(null);
    if (kind === 'ethernet') {
      await setActiveEthernetInterface(name);
    } else {
      await setActiveWifiInterface(name);
    }
  };

  return (
    <CollapsibleSection
      readOnlyReason={readOnlyReason}
      title={
        <div className="inline-flex items-center gap-compact">
          <Wifi className="w-4 h-4" />
          <span>{t('settings:interfaces.title')}</span>
        </div>
      }
      defaultOpen={false}
      data-testid="interfaces-settings"
    >
      <div className="stack-sm" data-testid="interfaces-settings-section">
        <p className="text-sm text-text-secondary">{t('settings:interfaces.description')}</p>

        {(!canAddEthernet || !canAddWifi) && (
          <div className="rounded-lg border border-status-warning/30 bg-status-warning/5 pad-sm text-sm text-status-warning-strong">
            {t('settings:interfaces.limitReachedFreeStarter')}
          </div>
        )}

        {error ? (
          <div
            className="rounded-lg border border-status-error/30 bg-status-error/5 pad-sm text-sm text-status-error-strong"
            data-testid="interfaces-error"
          >
            {error}
          </div>
        ) : null}

        <InterfaceGroup
          kind="ethernet"
          label={t('settings:interfaces.ethernet')}
          interfaces={ethernetInterfaces}
          activeName={activeEthernet?.name ?? ''}
          newName={newEthernetName}
          setNewName={setNewEthernetName}
          canAdd={canAddEthernet}
          onAdd={() => void handleAdd('ethernet', newEthernetName)}
          onRemove={(name) => setRemoveTarget({ kind: 'ethernet', name })}
          onSetActive={(name) => void handleSetActive('ethernet', name)}
        />

        <InterfaceGroup
          kind="wifi"
          label={t('settings:interfaces.wifi')}
          interfaces={wifiInterfaces}
          activeName={activeWifi?.name ?? ''}
          newName={newWifiName}
          setNewName={setNewWifiName}
          canAdd={canAddWifi}
          onAdd={() => void handleAdd('wifi', newWifiName)}
          onRemove={(name) => setRemoveTarget({ kind: 'wifi', name })}
          onSetActive={(name) => void handleSetActive('wifi', name)}
        />
      </div>
      <ConfirmDialog
        open={removeTarget !== null}
        title={t('settings:interfaces.removeConfirm', { name: removeTarget?.name ?? '' })}
        message={t('settings:interfaces.removeConfirmPrompt')}
        confirmLabel={t('settings:interfaces.removeInterface')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={() => {
          if (removeTarget) void handleRemove(removeTarget.kind, removeTarget.name);
        }}
        onCancel={() => setRemoveTarget(null)}
      />
    </CollapsibleSection>
  );
}

interface InterfaceGroupProps {
  kind: IfaceKind;
  label: string;
  interfaces: { name: string; enabled: boolean }[];
  activeName: string;
  newName: string;
  setNewName: (s: string) => void;
  canAdd: boolean;
  onAdd: () => void;
  onRemove: (name: string) => void;
  onSetActive: (name: string) => void;
}

function InterfaceGroup({
  kind,
  label,
  interfaces,
  activeName,
  newName,
  setNewName,
  canAdd,
  onAdd,
  onRemove,
  onSetActive,
}: InterfaceGroupProps): React.ReactElement {
  const { t } = useTranslation('settings');
  const placeholder = kind === 'ethernet' ? 'eth0' : 'wlan0';

  return (
    <div className="stack-xs" data-testid={`interface-group-${kind}`}>
      <div className="flex-between">
        <h4 className="text-sm font-medium">{label}</h4>
        <span className="text-xs text-text-muted">{interfaces.length}</span>
      </div>

      {interfaces.length === 0 ? (
        <div className="text-sm text-text-muted italic">
          {t('interfaces.noInterfaces', { kind: label })}
        </div>
      ) : (
        <ul className="stack-xs">
          {interfaces.map((iface) => {
            const isActive = iface.name === activeName;
            return (
              <li
                key={iface.name}
                className="flex items-center gap-compact rounded border border-surface-border pad-xs"
                data-testid={`interface-row-${kind}-${iface.name}`}
              >
                <span className="font-mono text-sm flex-1">{iface.name}</span>
                {isActive && <StatusPill tone="success" label={t('interfaces.active')} />}
                {!isActive && (
                  <Button
                    variant="ghost"
                    size="xs"
                    icon={<Check className="w-3 h-3" />}
                    onClick={() => onSetActive(iface.name)}
                    data-testid={`set-active-${kind}-${iface.name}`}
                  >
                    {t('interfaces.setActive')}
                  </Button>
                )}
                <Button
                  variant="destructive"
                  size="sm"
                  icon={<Trash2 className="w-3 h-3" />}
                  onClick={() => onRemove(iface.name)}
                  data-testid={`remove-${kind}-${iface.name}`}
                >
                  {t('interfaces.removeInterface')}
                </Button>
              </li>
            );
          })}
        </ul>
      )}

      <div className="flex items-end gap-compact">
        <div className="flex-1">
          <Input
            id={`add-${kind}-name`}
            aria-label={label}
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            placeholder={placeholder}
            maxLength={32}
            disabled={!canAdd}
            data-testid={`add-${kind}-input`}
          />
        </div>
        <Tooltip text={canAdd ? undefined : t('interfaces.limitReachedFreeStarter')}>
          <Button
            variant="primary"
            size="sm"
            icon={<Plus className="w-3 h-3" />}
            disabled={!canAdd || !newName.trim()}
            onClick={onAdd}
            data-testid={`add-${kind}-button`}
          >
            {kind === 'ethernet' ? t('interfaces.addEthernet') : t('interfaces.addWifi')}
          </Button>
        </Tooltip>
      </div>
    </div>
  );
}
