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
 * <VlanControl currentInterface="eth0" />
 * ```
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api';
import { useExpiringState } from '../../../hooks/useExpiringState';
import { cn, layout, status as statusColor } from '../../../styles/theme';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';

interface Notice {
  text: string;
  isError: boolean;
}

const isSuccess = (notice: Notice | null): boolean => notice?.isError === false;

export function VlanControl({ currentInterface }: { currentInterface: string }) {
  const { t } = useTranslation('settings');
  const [vlanId, setVlanId] = useState('');
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useExpiringState<Notice | null>(null, 3000, isSuccess);
  const action = useApiActionError([vlanId]);

  const handleCreate = async (): Promise<void> => {
    const id = Number.parseInt(vlanId, 10);
    if (Number.isNaN(id) || id < 1 || id > 4094) {
      setMessage({ text: t('network.vlan.invalidId'), isError: true });
      return;
    }
    setLoading(true);
    setMessage(null);
    const result = await action.run(() =>
      api.post('/api/v1/telemetry/vlan/interface', { interface: currentInterface, vlanId: id }),
    );
    setLoading(false);
    if (result.ok) {
      setMessage({ text: t('network.vlan.created', { id }), isError: false });
      setVlanId('');
    }
  };

  const handleDelete = async (): Promise<void> => {
    const id = Number.parseInt(vlanId, 10);
    if (Number.isNaN(id) || id < 1 || id > 4094) {
      setMessage({ text: t('network.vlan.invalidId'), isError: true });
      return;
    }
    setLoading(true);
    setMessage(null);
    const result = await action.run(() =>
      api.delete('/api/v1/telemetry/vlan/interface', {
        body: JSON.stringify({ interface: currentInterface, vlanId: id }),
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    setLoading(false);
    if (result.ok) {
      setMessage({ text: t('network.vlan.deleted', { id }), isError: false });
      setVlanId('');
    }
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
        <Button
          variant="primary"
          size="sm"
          onClick={handleCreate}
          disabled={loading || !vlanId || !currentInterface}
        >
          {t('network.vlan.add')}
        </Button>
        <Button
          variant="destructive"
          size="sm"
          onClick={handleDelete}
          disabled={loading || !vlanId || !currentInterface}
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
      <ApiActionError error={action.error} data-testid="vlan-action-error" />
      <p className="caption">{t('network.vlan.description')}</p>
    </div>
  );
}
