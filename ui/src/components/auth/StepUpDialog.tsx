import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { isStepUpPasswordWrong } from '@mustardseednetworks/auth-ui/stepup';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { setStepUpPrompt } from '../../api';
import {
  confirmWithIdentityProvider,
  fetchStepUpMethod,
  requestStepUp,
  type StepUpMethod,
} from '../../api/stepUp';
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
 *
 * An account single sign-on created has no password: it signs in again at its
 * identity provider in a window this dialog opens, while the action waits.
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
  const [method, setMethod] = useState<StepUpMethod>({ method: 'password' });
  const pollRef = useRef<AbortController | null>(null);

  useEffect(() => {
    setStepUpPrompt(
      () =>
        new Promise<string | null>((resolve) => {
          resolveRef.current?.(null);
          resolveRef.current = resolve;
          setPassword('');
          setPasswordError(undefined);
          setFailure(null);
          setMethod({ method: 'password' });
          setOpen(true);
          fetchStepUpMethod().then(setMethod, (err: unknown) => setFailure(toApiError(err)));
        }),
    );
    return () => {
      setStepUpPrompt(null);
      pollRef.current?.abort();
      resolveRef.current?.(null);
    };
  }, []);

  const finish = (token: string | null) => {
    pollRef.current?.abort();
    pollRef.current = null;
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

  const confirmAtProvider = async () => {
    setFailure(null);
    // Opened in the click itself, before any await, so the browser allows it.
    const popup = window.open('', 'seed-step-up', 'popup,width=520,height=680');
    if (popup === null) {
      setFailure(toApiError(new Error(t('stepUp.ssoPopupBlocked'))));
      return;
    }
    popup.opener = null;
    const poll = new AbortController();
    pollRef.current = poll;
    setBusy(true);
    try {
      const grant = await confirmWithIdentityProvider(popup, poll.signal);
      popup.close();
      finish(grant.token);
    } catch (err) {
      if (!poll.signal.aborted) {
        popup.close();
        setFailure(toApiError(err));
      }
    } finally {
      setBusy(false);
    }
  };

  const sso = method.method === 'sso';

  return (
    <Modal
      open={open}
      onClose={() => finish(null)}
      title={sso ? t('stepUp.ssoTitle') : t('stepUp.title')}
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
          {sso ? (
            <Button
              variant="primary"
              onClick={() => void confirmAtProvider()}
              loading={busy}
              data-testid="step-up-sso-continue"
            >
              {t('stepUp.ssoContinue')}
            </Button>
          ) : (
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
          )}
        </>
      }
    >
      {sso ? (
        <div className="stack-sm">
          <p className="text-sm text-text-muted">
            {method.provider === ''
              ? t('stepUp.ssoWhyUnnamed')
              : t('stepUp.ssoWhy', { provider: method.provider })}
          </p>
          {busy ? (
            <p
              role="status"
              className="text-sm text-text-secondary"
              data-testid="step-up-sso-waiting"
            >
              {t('stepUp.ssoWaiting')}
            </p>
          ) : null}
          <ApiActionError error={failure} data-testid="step-up-error" />
        </div>
      ) : (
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
      )}
    </Modal>
  );
}
