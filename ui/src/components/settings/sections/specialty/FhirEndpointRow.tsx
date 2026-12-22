/**
 * One FHIR check: where the server is and how Seed signs in to it.
 *
 * The Tests tab saves itself a moment after each keystroke, so the credentials
 * have a Save button of their own: half a password is never stored. The server
 * keeps them and never sends them back, so the row shows only whether they are
 * set. They belong to one address and one kind of authentication; changing
 * either removes them, and the row says so.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import type React from 'react';
import type { JSX } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { sameUrl } from '../../../../lib/destinations';
import { cn, radius, spacing } from '../../../../styles/theme';
import type { FhirEndpoint } from '../../../../types/settings';

interface FhirEndpointRowProps {
  endpoint: FhirEndpoint;
  onChange: (patch: Partial<FhirEndpoint>) => void;
  onRemove: () => void;
}

const NO_DRAFT = { username: '', password: '', bearerToken: '' };

export function FhirEndpointRow({
  endpoint,
  onChange,
  onRemove,
}: FhirEndpointRowProps): JSX.Element {
  const { t } = useTranslation('settings');
  const [draft, setDraft] = useState(NO_DRAFT);
  const [replacing, setReplacing] = useState(false);
  const [removed, setRemoved] = useState(false);

  const isSet = endpoint.credentialsSet === true || endpoint.credentials !== undefined;
  const isBasic = endpoint.authType === 'basic';
  const complete = isBasic
    ? draft.username !== '' && draft.password !== ''
    : draft.bearerToken !== '';

  const close = (): void => {
    setDraft(NO_DRAFT);
    setReplacing(false);
  };

  // Edits the address or the authentication, and drops the credentials with it.
  const move = (patch: Partial<FhirEndpoint>, same: boolean): void => {
    if (same || !isSet) {
      onChange(patch);
      return;
    }
    close();
    setRemoved(true);
    onChange({ ...patch, credentials: undefined, clearCredentials: true, credentialsSet: false });
  };

  const save = (): void => {
    const credentials = isBasic
      ? { username: draft.username, password: draft.password }
      : { bearerToken: draft.bearerToken };
    close();
    setRemoved(false);
    onChange({ credentials, clearCredentials: undefined });
  };

  const secret = (key: keyof typeof NO_DRAFT, label: string, masked: boolean): JSX.Element => (
    <div className="min-w-0 flex-1">
      <Input
        type={masked ? 'password' : 'text'}
        autoComplete={masked ? 'new-password' : 'off'}
        aria-label={label}
        data-testid={`fhir-${key}`}
        value={draft[key]}
        placeholder={label}
        onChange={(e: React.ChangeEvent<HTMLInputElement>): void => {
          const { value } = e.target;
          setDraft((current) => ({ ...current, [key]: value }));
        }}
      />
    </div>
  );

  return (
    <div
      data-testid="fhir-endpoint"
      className={cn(
        spacing.stack.xs,
        spacing.margin.bottom.heading,
        spacing.pad.xs,
        'bg-surface-base border border-surface-border',
        radius.default,
      )}
    >
      <div className={cn('flex', spacing.gap.compact)}>
        <div className="w-24 shrink-0">
          <Input
            type="text"
            aria-label={t('common.name')}
            value={endpoint.name}
            onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
              onChange({ name: e.target.value })
            }
            placeholder={t('common.name')}
          />
        </div>
        <div className="min-w-0 flex-1">
          <Input
            type="text"
            aria-label={t('health.fhirBaseUrl')}
            data-testid="fhir-base-url"
            value={endpoint.baseUrl}
            onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
              move({ baseUrl: e.target.value }, sameUrl(e.target.value, endpoint.baseUrl))
            }
            placeholder="https://fhir.example.com/r4"
          />
        </div>
        <div className="w-36 shrink-0">
          <Select
            aria-label={t('health.fhirAuthType')}
            data-testid="fhir-auth-type"
            value={endpoint.authType}
            onValueChange={(value): void =>
              move({ authType: value as FhirEndpoint['authType'] }, value === endpoint.authType)
            }
            options={[
              { value: 'none', label: t('health.fhirAuthNone') },
              { value: 'basic', label: t('health.fhirAuthBasic') },
              { value: 'bearer', label: t('health.fhirAuthBearer') },
            ]}
          />
        </div>
        <Button variant="ghost" size="sm" onClick={onRemove}>
          {t('common.remove')}
        </Button>
      </div>

      {removed ? (
        <p className="caption text-status-warning" role="status" data-testid="fhir-removed">
          {t('health.fhirCredentialsRemoved')}
        </p>
      ) : null}

      {endpoint.authType === 'none' ? null : (
        <div className={cn('flex items-center', spacing.gap.compact)}>
          {isSet && !replacing ? (
            <>
              <span
                className="caption text-text-muted min-w-0 flex-1"
                data-testid="fhir-credentials"
              >
                {t('health.fhirCredentialsSet')}
              </span>
              <Button
                variant="link"
                size="sm"
                data-testid="fhir-replace"
                onClick={(): void => setReplacing(true)}
              >
                {t('health.fhirReplace')}
              </Button>
              <Button
                variant="link"
                size="sm"
                data-testid="fhir-clear"
                onClick={(): void =>
                  onChange({
                    credentials: undefined,
                    clearCredentials: true,
                    credentialsSet: false,
                  })
                }
              >
                {t('health.fhirClear')}
              </Button>
            </>
          ) : (
            <>
              <span className="caption text-text-muted" data-testid="fhir-credentials">
                {isSet ? t('health.fhirCredentialsSet') : t('health.fhirCredentialsNotSet')}
              </span>
              {isBasic ? (
                <>
                  {secret('username', t('health.fhirUsername'), false)}
                  {secret('password', t('health.fhirPassword'), true)}
                </>
              ) : (
                secret('bearerToken', t('health.fhirBearerToken'), true)
              )}
              <Button
                variant="link"
                size="sm"
                data-testid="fhir-save"
                disabled={!complete}
                onClick={save}
              >
                {t('health.fhirSave')}
              </Button>
              {replacing ? (
                <Button variant="link" size="sm" data-testid="fhir-cancel" onClick={close}>
                  {t('health.fhirCancel')}
                </Button>
              ) : null}
            </>
          )}
        </div>
      )}
    </div>
  );
}
