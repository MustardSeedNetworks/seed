/**
 * PinnedIdentity: the key or certificate a device proves itself with, and the
 * operator's part in trusting it. Seed never trusts one on its own: the first
 * contact records what the device presented as pending, and an operator
 * confirms it here after checking it on the device. Forgetting a pinned one
 * starts that over, which is how a replaced device is accepted again.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';

export interface PinnedIdentityCopy {
  heading: string;
  pinned: string;
  pending: string;
  /** Neither pinned nor pending: what the next contact does. */
  none: string;
  confirm: string;
  forget: string;
  forgetTitle: string;
  forgetMessage: string;
}

export function PinnedIdentity({
  testId,
  pinned,
  pending,
  copy,
  onConfirm,
  onForget,
  onChanged,
}: {
  testId: string;
  pinned?: string | undefined;
  pending?: string | undefined;
  copy: PinnedIdentityCopy;
  /** Absent for a viewer, who only reads. */
  onConfirm?: (fingerprint: string) => Promise<void>;
  onForget?: () => Promise<void>;
  onChanged: () => void;
}): JSX.Element {
  const { t } = useTranslation('common');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [forgetting, setForgetting] = useState(false);

  const act = async (request: () => Promise<void>): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      await request();
      onChanged();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div data-testid={testId} className="space-y-1.5">
      <p className="kicker">{copy.heading}</p>
      {pinned ? (
        <>
          <p className="text-sm text-text-secondary">{copy.pinned}</p>
          <code data-testid={`${testId}-pinned`} className="figure block break-all text-sm">
            {pinned}
          </code>
          {onForget ? (
            <div>
              <Button
                data-testid={`${testId}-forget`}
                variant="destructive"
                size="sm"
                loading={busy}
                onClick={(): void => setForgetting(true)}
              >
                {copy.forget}
              </Button>
            </div>
          ) : null}
        </>
      ) : pending ? (
        <>
          <Alert tone="warning">{copy.pending}</Alert>
          <code data-testid={`${testId}-pending`} className="figure block break-all text-sm">
            {pending}
          </code>
          {onConfirm ? (
            <div>
              <Button
                data-testid={`${testId}-confirm`}
                size="sm"
                loading={busy}
                onClick={(): void => void act(() => onConfirm(pending))}
              >
                {copy.confirm}
              </Button>
            </div>
          ) : null}
        </>
      ) : (
        <p data-testid={`${testId}-none`} className="text-sm text-text-secondary">
          {copy.none}
        </p>
      )}
      {error ? <Alert tone="error">{error}</Alert> : null}
      <ConfirmDialog
        open={forgetting}
        title={copy.forgetTitle}
        message={copy.forgetMessage}
        confirmLabel={copy.forget}
        cancelLabel={t('buttons.cancel')}
        closeLabel={t('buttons.close')}
        onConfirm={(): void => {
          setForgetting(false);
          if (onForget) {
            void act(onForget);
          }
        }}
        onCancel={(): void => setForgetting(false)}
      />
    </div>
  );
}
