import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { isStepUpPasswordWrong } from '@mustardseednetworks/auth-ui/stepup';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { setStepUpPrompt } from '../../api';
import {
  confirmWithIdentityProvider,
  fetchStepUpMethod,
  requestStepUp,
  type StepUpMethod,
} from '../../api/stepUp';
import { ApiActionError } from '../ui/ApiActionError';

/**
 * Asks for the signed-in user's password before an action that changes this
 * computer (D-SEED-124) or who can use Seed (D-SEED-167). The API client calls
 * the prompt this registers when the server refuses an action for want of a
 * step-up, then retries it with the token, so no control needs its own dialog.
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
  const [waiting, setWaiting] = useState(false);
  const [popupClosed, setPopupClosed] = useState(false);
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
          setWaiting(false);
          setPopupClosed(false);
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
    setWaiting(false);
    setPopupClosed(false);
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

  // Cancel stays available throughout: it is how the user ends a wait the
  // provider never answers.
  const confirmAtProvider = async () => {
    pollRef.current?.abort();
    setFailure(null);
    setPopupClosed(false);
    // Opened in the click itself, before any await, so the browser allows it.
    const popup = window.open('', 'seed-step-up', 'popup,width=520,height=680');
    if (popup === null) {
      setFailure(toApiError(new Error(t('stepUp.ssoPopupBlocked'))));
      return;
    }
    popup.opener = null;
    const poll = new AbortController();
    pollRef.current = poll;
    setWaiting(true);
    try {
      const grant = await confirmWithIdentityProvider(popup, poll.signal, () =>
        setPopupClosed(true),
      );
      popup.close();
      finish(grant.token);
    } catch (err) {
      if (!poll.signal.aborted) {
        popup.close();
        setFailure(toApiError(err));
        setWaiting(false);
      }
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
      busy={busy && !sso}
      closeOnBackdrop={false}
      data-testid="step-up-dialog"
      footer={
        <>
          <Button onClick={() => finish(null)} disabled={busy && !sso} data-testid="step-up-cancel">
            {t('buttons.cancel')}
          </Button>
          {sso ? (
            <Button
              variant="primary"
              onClick={() => void confirmAtProvider()}
              loading={waiting && !popupClosed}
              data-testid="step-up-sso-continue"
            >
              {popupClosed ? t('stepUp.ssoReopen') : t('stepUp.ssoContinue')}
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
          {waiting ? (
            <p
              role="status"
              className="text-sm text-text-secondary"
              data-testid={popupClosed ? 'step-up-sso-closed' : 'step-up-sso-waiting'}
            >
              {popupClosed ? t('stepUp.ssoPopupClosed') : t('stepUp.ssoWaiting')}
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
