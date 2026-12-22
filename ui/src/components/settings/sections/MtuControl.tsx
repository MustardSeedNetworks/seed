/**
 * MtuControl Component
 *
 * Purpose: Provides controls for setting interface MTU (Maximum Transmission Unit).
 * Split from SettingsDrawer.tsx for code organization (Plan F).
 *
 * Key Features:
 * - Set MTU with validation (68-9000 bytes)
 * - Visual feedback for success/error states
 * - Loading state during API calls
 * - Common presets: Standard (1500), Jumbo frames (9000)
 *
 * Usage:
 * ```typescript
 * <MtuControl />
 * ```
 */

import { Input } from '@mustardseednetworks/ui-shared/Input';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api';
import { useExpiringState } from '../../../hooks/useExpiringState';
import { LogComponents, logger } from '../../../lib/logger';
import { button, cn, layout, radius, status as statusColor } from '../../../styles/theme';
import type { SetMTURequest } from '../../../types/generated/set-mtu';
import type { SetMTUResponse } from '../../../types/generated/set-mtu-response';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';

interface Notice {
  text: string;
  isError: boolean;
}

const isSuccess = (notice: Notice | null): boolean => notice?.isError === false;

export function MtuControl(): React.ReactElement {
  const { t } = useTranslation('settings');
  const [mtu, setMtu] = useState('1500');
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useExpiringState<Notice | null>(null, 3000, isSuccess);
  const action = useApiActionError([mtu]);

  const handleApply = async (): Promise<void> => {
    const mtuVal = Number.parseInt(mtu, 10);
    if (Number.isNaN(mtuVal) || mtuVal < 68 || mtuVal > 9000) {
      setMessage({ text: t('network.mtuControl.invalidRange'), isError: true });
      return;
    }
    setLoading(true);
    setMessage(null);
    const result = await action.run(() =>
      api.post<SetMTUResponse>('/api/v1/network/mtu', { mtu: mtuVal } satisfies SetMTURequest),
    );
    setLoading(false);
    if (result.ok) {
      setMessage({ text: t('network.mtuControl.setSuccess', { value: mtuVal }), isError: false });
    }
  };

  return (
    <div className="stack-sm">
      <div className={layout.inline.default}>
        <Input
          type="number"
          min="68"
          max="9000"
          value={mtu}
          onChange={(e): void => setMtu(e.target.value)}
          placeholder={t('network.mtuControl.placeholder')}
          aria-label={t('network.mtuControl.placeholder')}
          className="flex-1"
          disabled={loading}
          data-testid="mtu-input"
        />
        <button
          type="button"
          onClick={(): void => {
            handleApply().catch((err: unknown) => {
              logger.error(LogComponents.NETWORK, 'Unexpected MTU apply failure', err);
            });
          }}
          disabled={loading}
          data-testid="mtu-apply"
          className={cn(
            button.size.md,
            'bg-brand-primary text-on-brand',
            radius.md,
            'body-small font-medium hover:bg-brand-accent disabled:control-disabled',
          )}
        >
          {loading ? t('network.applying') : t('network.mtuControl.apply')}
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
      <ApiActionError error={action.error} data-testid="mtu-action-error" />
      <p className="caption">{t('network.mtuControl.description')}</p>
    </div>
  );
}
