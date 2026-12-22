/**
 * VlanControl Component
 *
 * Purpose: Provides controls for creating and deleting 802.1Q VLAN subinterfaces.
 * Split from SettingsDrawer.tsx for code organization (Plan F).
 *
 * Key Features:
 * - Create VLAN subinterfaces with validation (1-4094)
 * - Delete VLAN subinterfaces
 * - Visual feedback for success/error states
 * - Loading state during API calls
 *
 * Usage:
 * ```typescript
 * <VlanControl />
 * ```
 */

import { Input } from '@mustardseednetworks/ui-shared/Input';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api';
import { useExpiringState } from '../../../hooks/useExpiringState';
import { button, cn, layout, radius, status as statusColor } from '../../../styles/theme';

interface Notice {
  text: string;
  isError: boolean;
}

const isSuccess = (notice: Notice | null): boolean => notice?.isError === false;

export function VlanControl() {
  const { t } = useTranslation('settings');
  const [vlanId, setVlanId] = useState('');
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useExpiringState<Notice | null>(null, 3000, isSuccess);

  const handleCreate = async (): Promise<void> => {
    const id = Number.parseInt(vlanId, 10);
    if (Number.isNaN(id) || id < 1 || id > 4094) {
      setMessage({ text: t('network.vlan.invalidId'), isError: true });
      return;
    }
    setLoading(true);
    setMessage(null);
    try {
      await api.post('/api/v1/telemetry/vlan/interface', { vlanId: id });
      setMessage({ text: t('network.vlan.created', { id }), isError: false });
      setVlanId('');
    } catch {
      setMessage({ text: t('network.vlan.createFailed'), isError: true });
    }
    setLoading(false);
  };

  const handleDelete = async (): Promise<void> => {
    const id = Number.parseInt(vlanId, 10);
    if (Number.isNaN(id) || id < 1 || id > 4094) {
      setMessage({ text: t('network.vlan.invalidId'), isError: true });
      return;
    }
    setLoading(true);
    setMessage(null);
    try {
      await api.delete('/api/v1/telemetry/vlan/interface', {
        body: JSON.stringify({ vlanId: id }),
        headers: { 'Content-Type': 'application/json' },
      });
      setMessage({ text: t('network.vlan.deleted', { id }), isError: false });
      setVlanId('');
    } catch {
      setMessage({ text: t('network.vlan.deleteFailed'), isError: true });
    }
    setLoading(false);
  };

  return (
    <div className="stack-sm">
      <div className={layout.inline.default}>
        <Input
          type="number"
          min="1"
          max="4094"
          value={vlanId}
          onChange={(e): void => setVlanId(e.target.value)}
          placeholder={t('network.vlan.placeholder')}
          aria-label={t('network.vlan.placeholder')}
          className="flex-1"
          disabled={loading}
        />
        <button
          type="button"
          onClick={handleCreate}
          disabled={loading || !vlanId}
          className={cn(
            button.size.sm,
            'bg-brand-primary text-on-brand',
            radius.md,
            'body-small font-medium hover:bg-brand-accent disabled:control-disabled',
          )}
        >
          {t('network.vlan.add')}
        </button>
        <button
          type="button"
          onClick={handleDelete}
          disabled={loading || !vlanId}
          className={cn(
            button.size.sm,
            'bg-status-error text-text-inverse',
            radius.md,
            'body-small font-medium hover:opacity-80 disabled:control-disabled',
          )}
        >
          {t('network.vlan.remove')}
        </button>
      </div>
      {message ? (
        <p
          className={cn(
            'caption',
            message.isError ? statusColor.text.error : statusColor.text.success,
          )}
        >
          {message.text}
        </p>
      ) : null}
      <p className="caption">{t('network.vlan.description')}</p>
    </div>
  );
}
