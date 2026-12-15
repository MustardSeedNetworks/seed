import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { isStepUpPasswordWrong } from '@mustardseednetworks/auth-ui/stepup';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { setStepUpPrompt } from '../../api';
import { requestStepUp } from '../../api/stepUp';
import type { ActionErrorValue } from '../../shared/ActionError';
import { Button } from '../../shared/Button';
import { FormField } from '../../shared/FormField';
import { Input } from '../../shared/Input';
import { Modal } from '../../shared/Modal';
import { ApiActionError } from '../ui/ApiActionError';

/**
 * Asks for the signed-in user's password before an action that changes this
 * computer's network settings (D-SEED-124). The API client calls the prompt
 * this registers when the server refuses a host action for want of a step-up,
 * then retries the action with the token, so no control needs its own dialog.
 */
export function StepUpDialog() {
  const { t } = useTranslation('common');
  const formId = useId();
  const resolveRef = useRef<((token: string | null) => void) | null>(null);
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [passwordError, setPasswordError] = useState<string | undefined>();
  const [failure, setFailure] = useState<ActionErrorValue | null>(null);

  useEffect(() => {
    setStepUpPrompt(
      () =>
        new Promise<string | null>((resolve) => {
          resolveRef.current?.(null);
          resolveRef.current = resolve;
          setPassword('');
          setPasswordError(undefined);
          setFailure(null);
          setOpen(true);
        }),
    );
    return () => {
      setStepUpPrompt(null);
      resolveRef.current?.(null);
    };
  }, []);

  const finish = (token: string | null) => {
    resolveRef.current?.(token);
    resolveRef.current = null;
    setOpen(false);
    setPassword('');
  };

  const submit = async () => {
    setBusy(true);
    setPasswordError(undefined);
    setFailure(null);
    try {
      finish((await requestStepUp(password)).token);
    } catch (err) {
      const error = toApiError(err);
      if (isStepUpPasswordWrong(error)) {
        setPasswordError(error.message);
      } else {
        setFailure(error);
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={open}
      onClose={() => finish(null)}
      title={t('stepUp.title')}
      closeLabel={t('buttons.close')}
      size="sm"
      busy={busy}
      closeOnBackdrop={false}
      data-testid="step-up-dialog"
      footer={
        <>
          <Button onClick={() => finish(null)} disabled={busy} data-testid="step-up-cancel">
            {t('buttons.cancel')}
          </Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            loading={busy}
            disabled={password === ''}
            data-testid="step-up-confirm"
          >
            {t('stepUp.confirm')}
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
        <p className="text-sm text-text-muted">{t('stepUp.why')}</p>
        <FormField
          label={t('stepUp.passwordLabel')}
          {...(passwordError === undefined ? {} : { error: passwordError })}
        >
          {(control) => (
            <Input
              {...control}
              type="password"
              autoComplete="current-password"
              data-autofocus=""
              data-testid="step-up-password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
            />
          )}
        </FormField>
        <ApiActionError error={failure} data-testid="step-up-error" />
      </form>
    </Modal>
  );
}
