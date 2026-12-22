/**
 * MfaCard
 *
 * Surfaces TOTP + WebAuthn (passkey) enrolment for the current user.
 *
 * Wave 3 (#85) introduced multi-factor authentication for the seed
 * appliance. This card is deliberately compact — the heavy UX
 * (recovery codes, multiple TOTP profiles, passkey transports) is
 * deferred. We expose the minimum surface needed to:
 *
 *   - Show the user's current MFA status (none / TOTP / Passkey).
 *   - Start the TOTP enrolment flow (QR code + verification code box).
 *   - Disable an existing TOTP enrolment (password + code).
 *   - Add a WebAuthn passkey via the browser ceremony.
 *
 * The backend endpoints live under /api/v1/auth/totp/* and
 * /api/v1/auth/webauthn/* — see internal/api/handlers_mfa.go.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { supportsPasskeys } from '@mustardseednetworks/auth-ui/webauthn';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import type { FormEvent, JSX } from 'react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { registerPasskey } from '../../lib/webauthn';
import { icon as iconTokens } from '../../styles/theme';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';
import { Shield } from '../ui/Icons';

/** Backend response shape for GET /api/v1/auth/mfa/status. */
interface MfaStatus {
  totpEnabled: boolean;
  webauthnEnabled: boolean;
  webauthnCredentialCount: number;
}

/** Backend response shape for POST /api/v1/auth/totp/setup. */
interface TotpSetup {
  secret: string;
  provisioningUri: string;
  qrCodePngBase64: string;
}

export function MfaCard(): JSX.Element {
  const { t } = useTranslation(['cards', 'common']);
  const statusLabel = useCardStatusLabel();
  const [status, setStatus] = useState<MfaStatus | null>(null);
  const [setup, setSetup] = useState<TotpSetup | null>(null);
  const [code, setCode] = useState<string>('');
  const [busy, setBusy] = useState<boolean>(false);
  const [disabling, setDisabling] = useState<boolean>(false);
  const [password, setPassword] = useState<string>('');
  const [disableCode, setDisableCode] = useState<string>('');
  // One error for the card: its actions are mutually exclusive in practice, and
  // it stays until the operator edits the code or password or opens another
  // step. disableCode is not an input: a refused code is cleared on purpose
  // (it is spent), and that must not take the reason with it.
  const action = useApiActionError([code, password, setup, disabling]);

  // A wrong factor names itself with its field, so the reason reads in the UI's
  // language rather than the browser's Accept-Language the server answered in.
  // The server's next step and request id are kept either way.
  const failure = (err: unknown): ActionErrorValue => {
    const error = toApiError(err);
    // A browser-side failure (a cancelled passkey ceremony) is not an API
    // answer; toApiError would replace its words with a generic sentence.
    if (error.code === 'internal' && error !== err && err instanceof Error) {
      return { message: err.message };
    }
    if (error.code === 'rate_limited') {
      return { ...error, message: t('mfa.tooManyAttempts') };
    }
    if (error.code === 'invalid_input' && error.field === 'password') {
      return { ...error, message: t('mfa.wrongPassword') };
    }
    if (error.code === 'invalid_input' && error.field === 'code') {
      return { ...error, message: t('mfa.wrongCode') };
    }
    return error;
  };

  const refresh = async (): Promise<void> => {
    try {
      const next = await api.get<MfaStatus>('/api/v1/auth/mfa/status');
      setStatus(next);
    } catch (err) {
      action.setError(failure(err));
    }
  };

  useEffect(() => {
    void refresh();
  }, []);

  const startTotp = async (): Promise<void> => {
    action.clear();
    setBusy(true);
    try {
      const next = await api.post<TotpSetup>('/api/v1/auth/totp/setup', {});
      setSetup(next);
    } catch (err) {
      action.setError(failure(err));
    } finally {
      setBusy(false);
    }
  };

  const verifyTotp = async (): Promise<void> => {
    action.clear();
    setBusy(true);
    try {
      await api.post<unknown>('/api/v1/auth/totp/verify', { code });
      setSetup(null);
      setCode('');
      await refresh();
    } catch (err) {
      action.setError(failure(err));
    } finally {
      setBusy(false);
    }
  };

  const closeDisable = (): void => {
    setDisabling(false);
    setPassword('');
    setDisableCode('');
  };

  const disableTotp = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault();
    action.clear();
    setBusy(true);
    try {
      await api.post<unknown>('/api/v1/auth/totp/disable', { password, code: disableCode });
      closeDisable();
      await refresh();
    } catch (err) {
      // The factor stays enrolled, so keep the form open for another try.
      action.setError(failure(err));
      setDisableCode('');
    } finally {
      setBusy(false);
    }
  };

  const addPasskey = async (): Promise<void> => {
    action.clear();
    setBusy(true);
    try {
      // registerPasskey runs the whole ceremony: begin, navigator.credentials
      // .create, finish. This used to call begin and then look for a
      // window.seedWebAuthnRegister helper that was defined nowhere, so the
      // guard was always false, nothing was enrolled and the card still
      // reported success.
      await registerPasskey(t('mfa.passkeyDefaultName'));
      await refresh();
    } catch (err) {
      action.setError(failure(err));
    } finally {
      setBusy(false);
    }
  };

  const statusLine = ((): string => {
    if (!status) {
      return t('mfa.loading');
    }
    if (status.totpEnabled && status.webauthnEnabled) {
      return t('mfa.bothEnabled');
    }
    if (status.totpEnabled) {
      return t('mfa.totpEnabled');
    }
    if (status.webauthnEnabled) {
      return t('mfa.passkeyEnabled');
    }
    return t('mfa.none');
  })();

  const cardStatus = status?.totpEnabled || status?.webauthnEnabled ? 'success' : 'unknown';

  return (
    <Card
      data-testid="card"
      title={t('mfa.title')}
      icon={<Shield className={iconTokens.size.md} />}
      status={cardStatus}
      statusLabel={statusLabel(cardStatus)}
    >
      <div className="stack-sm">
        <p className="body-small text-text-muted">{statusLine}</p>
        <ApiActionError error={action.error} data-testid="mfa-action-error" />

        {setup ? (
          <div className="flex flex-col items-start gap-compact">
            <img
              alt={t('mfa.qrAlt')}
              src={`data:image/png;base64,${setup.qrCodePngBase64}`}
              width={200}
              height={200}
            />
            <FormField id="mfa-totp-code" label={t('mfa.scanAndEnter')}>
              {(control) => (
                <Input
                  {...control}
                  type="text"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  maxLength={6}
                  value={code}
                  onChange={(event) => setCode(event.target.value)}
                  placeholder="123456"
                  data-testid="mfa-totp-code"
                />
              )}
            </FormField>
            <Button
              variant="primary"
              size="sm"
              disabled={busy || code.length !== 6}
              data-testid="mfa-verify-totp"
              onClick={() => {
                void verifyTotp();
              }}
            >
              {t('mfa.verifyAndEnable')}
            </Button>
          </div>
        ) : null}

        {disabling ? (
          <form
            className="flex flex-col items-start gap-compact"
            data-testid="mfa-disable-form"
            onSubmit={(event) => {
              void disableTotp(event);
            }}
          >
            <p className="body-small text-text-muted">{t('mfa.disablePrompt')}</p>
            <FormField id="mfa-disable-password" label={t('mfa.password')}>
              {(control) => (
                <Input
                  {...control}
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  data-testid="mfa-disable-password"
                />
              )}
            </FormField>
            <FormField id="mfa-disable-code" label={t('mfa.currentCode')}>
              {(control) => (
                <Input
                  {...control}
                  type="text"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  maxLength={6}
                  value={disableCode}
                  onChange={(event) => setDisableCode(event.target.value)}
                  placeholder="123456"
                  data-testid="mfa-disable-code"
                />
              )}
            </FormField>
            <div className="flex flex-wrap gap-compact">
              <Button
                type="submit"
                variant="destructive"
                size="sm"
                disabled={busy || password === '' || disableCode.length !== 6}
                data-testid="mfa-disable-confirm"
              >
                {t('mfa.disableTotp')}
              </Button>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={busy}
                data-testid="mfa-disable-cancel"
                onClick={() => {
                  closeDisable();
                  action.clear();
                }}
              >
                {t('common:buttons.cancel')}
              </Button>
            </div>
          </form>
        ) : null}

        {/* Both enrolment choices sit in one flex row so a `gap` spaces the buttons (#2641). */}
        <div className="flex flex-wrap gap-compact">
          {!(status?.totpEnabled || setup) ? (
            <Button
              variant="secondary"
              size="sm"
              disabled={busy}
              data-testid="mfa-setup-totp"
              onClick={() => {
                void startTotp();
              }}
            >
              {t('mfa.setupTotp')}
            </Button>
          ) : null}

          {status?.totpEnabled && !disabling ? (
            <Button
              variant="destructive"
              size="sm"
              disabled={busy}
              data-testid="mfa-disable-totp"
              onClick={() => {
                action.clear();
                setDisabling(true);
              }}
            >
              {t('mfa.disableTotp')}
            </Button>
          ) : null}

          <Button
            variant="secondary"
            size="sm"
            // A browser without WebAuthn cannot enrol, and an enabled button that
            // silently does nothing is what this card shipped with: the reason
            // is read on focus and hover.
            disabledReason={supportsPasskeys() ? undefined : t('mfa.passkeyUnsupported')}
            disabled={busy || !supportsPasskeys()}
            data-testid="mfa-add-passkey"
            onClick={() => {
              void addPasskey();
            }}
          >
            {t('mfa.addPasskey')}
          </Button>
        </div>
      </div>
    </Card>
  );
}
