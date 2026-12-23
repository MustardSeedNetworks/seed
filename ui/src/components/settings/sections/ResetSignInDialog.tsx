/**
 * An administrator's reset of how another user signs in: a new password, the
 * removal of their authenticator app and passkeys, or both. It is one request,
 * so it asks for one confirmation and changes everything or nothing.
 */

import { type ApiError, toApiError } from '@mustardseednetworks/auth-ui/errors';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { type JSX, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api';
import type { UpdateUserRequest } from '../../../types/generated/update-user-request';
import { ApiActionError } from '../../ui/ApiActionError';

interface ResetSignInDialogProps {
  username: string;
  onClose: () => void;
  onReset: () => void;
}

export function ResetSignInDialog({
  username,
  onClose,
  onReset,
}: ResetSignInDialogProps): JSX.Element {
  const { t } = useTranslation(['settings', 'common', 'security']);
  const formId = useId();
  const [setsPassword, setSetsPassword] = useState(false);
  const [password, setPassword] = useState('');
  const [resetFactors, setResetFactors] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<ApiError | null>(null);

  const passwordRefused = failure?.field === 'password';
  const ready = (setsPassword || resetFactors) && (!setsPassword || password !== '');

  const submit = async (): Promise<void> => {
    setBusy(true);
    setFailure(null);
    const change: UpdateUserRequest = {
      ...(setsPassword && { password }),
      ...(resetFactors && { resetFactors }),
    };
    try {
      await api.patch(`/api/v1/users/${encodeURIComponent(username)}`, change);
      onReset();
    } catch (err) {
      setFailure(toApiError(err));
      setBusy(false);
    }
  };

  return (
    <Modal
      open
      onClose={onClose}
      title={t('settings:users.resetSignIn.title', { username })}
      closeLabel={t('common:buttons.close')}
      size="sm"
      busy={busy}
      closeOnBackdrop={false}
      data-testid="reset-sign-in-dialog"
      footer={
        <>
          <Button onClick={onClose} disabled={busy} data-testid="reset-sign-in-cancel">
            {t('common:buttons.cancel')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="destructive"
            loading={busy}
            disabled={busy || !ready}
            data-testid="reset-sign-in-confirm"
          >
            {t('settings:users.resetSignIn.action')}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="stack-sm"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <p className="text-sm text-text-secondary">{t('settings:users.resetSignIn.effect')}</p>
        <Checkbox
          checked={setsPassword}
          onChange={setSetsPassword}
          disabled={busy}
          label={t('settings:users.resetSignIn.password')}
          data-testid="reset-sign-in-password"
        />
        {setsPassword ? (
          <FormField
            label={t('security:account.password.newPassword')}
            hint={t('security:account.password.hint')}
            error={passwordRefused ? failure.message : undefined}
          >
            {(control) => (
              <Input
                {...control}
                type="password"
                autoComplete="new-password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                disabled={busy}
                data-testid="reset-sign-in-new-password"
              />
            )}
          </FormField>
        ) : null}
        <Checkbox
          checked={resetFactors}
          onChange={setResetFactors}
          disabled={busy}
          label={t('settings:users.resetSignIn.factors')}
          description={t('settings:users.resetSignIn.factorsEffect')}
          data-testid="reset-sign-in-factors"
        />
        {failure && !passwordRefused ? (
          <ApiActionError error={failure} data-testid="reset-sign-in-error" />
        ) : null}
      </form>
    </Modal>
  );
}
