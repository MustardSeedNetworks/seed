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

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api';
import { cn, layout, status as statusColor } from '../../../styles/theme';

export function VlanControl() {
  const { t } = useTranslation('settings');
  const [vlanId, setVlanId] = useState('');
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useState<{
    text: string;
    isError: boolean;
  } | null>(null);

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
    setTimeout(() => setMessage(null), 3000);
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
    setTimeout(() => setMessage(null), 3000);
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
        <Button variant="primary" size="sm" onClick={handleCreate} disabled={loading || !vlanId}>
          {t('network.vlan.add')}
        </Button>
        <Button
          variant="destructive"
          size="sm"
          onClick={handleDelete}
          disabled={loading || !vlanId}
        >
          {t('network.vlan.remove')}
        </Button>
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
