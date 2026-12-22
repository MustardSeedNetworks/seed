/**
 * One HTTP, FHIR or LTI check: where the server is and how Seed signs in to it.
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
import type { JSX, ReactNode } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { sameUrl } from '../../../lib/destinations';
import { cn, radius, spacing } from '../../../styles/theme';
import type { FhirEndpoint } from '../../../types/settings';

/** The part of a check that says how it signs in. */
type SignIn = Pick<
  FhirEndpoint,
  'authType' | 'credentials' | 'clearCredentials' | 'credentialsSet'
>;

/** What the three kinds of check have in common. */
export interface SignInCheck extends SignIn {
  name: string;
  address: string;
}

interface SignInCheckRowProps {
  check: SignInCheck;
  /** Starts the row's test ids. */
  kind: 'http' | 'fhir' | 'lti';
  addressLabel: string;
  addressPlaceholder: string;
  onChange: (patch: Partial<SignInCheck>) => void;
  onRemove: () => void;
  /** A field of this kind of check alone. */
  children?: ReactNode;
}

const NO_DRAFT = { username: '', password: '', bearerToken: '' };

export function SignInCheckRow({
  check,
  kind,
  addressLabel,
  addressPlaceholder,
  onChange,
  onRemove,
  children,
}: SignInCheckRowProps): JSX.Element {
  const { t } = useTranslation('settings');
  const [draft, setDraft] = useState(NO_DRAFT);
  const [replacing, setReplacing] = useState(false);
  const [removed, setRemoved] = useState(false);

  const isSet = check.credentialsSet === true || check.credentials !== undefined;
  const { authType } = check;
  const isBasic = authType === 'basic';
  const complete = isBasic
    ? draft.username !== '' && draft.password !== ''
    : draft.bearerToken !== '';

  const close = (): void => {
    setDraft(NO_DRAFT);
    setReplacing(false);
  };

  // Edits the address or the authentication, and drops the credentials with it.
  const move = (patch: Partial<SignInCheck>, same: boolean): void => {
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
        data-testid={`${kind}-${key}`}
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
      data-testid={`${kind}-endpoint`}
      className={cn(
        spacing.stack.xs,
        spacing.margin.bottom.heading,
        spacing.pad.xs,
        'bg-surface-base border border-surface-border',
        radius.default,
      )}
    >
      <div className={cn('flex', spacing.gap.compact)}>
        <div className="min-w-0 flex-1">
          <Input
            type="text"
            aria-label={t('common.name')}
            value={check.name}
            onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
              onChange({ name: e.target.value })
            }
            placeholder={t('common.name')}
          />
        </div>
        {children}
        <Button variant="ghost" size="sm" onClick={onRemove}>
          {t('common.remove')}
        </Button>
      </div>
      <div className={cn('flex', spacing.gap.compact)}>
        <div className="min-w-0 flex-1">
          <Input
            type="text"
            aria-label={addressLabel}
            data-testid={`${kind}-address`}
            value={check.address}
            onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
              move({ address: e.target.value }, sameUrl(e.target.value, check.address))
            }
            placeholder={addressPlaceholder}
          />
        </div>
        <div className="w-36 shrink-0">
          <Select
            aria-label={t('health.signInAuthType')}
            data-testid={`${kind}-auth-type`}
            value={authType}
            onValueChange={(value): void =>
              move({ authType: value as SignIn['authType'] }, value === authType)
            }
            options={[
              { value: 'none', label: t('health.signInAuthNone') },
              { value: 'basic', label: t('health.signInAuthBasic') },
              { value: 'bearer', label: t('health.signInAuthBearer') },
            ]}
          />
        </div>
      </div>

      {removed ? (
        <p className="caption text-status-warning" role="status" data-testid={`${kind}-removed`}>
          {t('health.signInCredentialsRemoved')}
        </p>
      ) : null}

      {authType !== 'none' && /^\s*http:/i.test(check.address) ? (
        <p
          className="caption text-status-warning"
          role="status"
          data-testid={`${kind}-unencrypted`}
        >
          {t('health.signInUnencrypted')}
        </p>
      ) : null}

      {authType === 'none' ? null : (
        <div className={cn('flex items-center', spacing.gap.compact)}>
          {isSet && !replacing ? (
            <>
              <span
                className="caption text-text-muted min-w-0 flex-1"
                data-testid={`${kind}-credentials`}
              >
                {t('health.signInCredentialsSet')}
              </span>
              <Button
                variant="link"
                size="sm"
                data-testid={`${kind}-replace`}
                onClick={(): void => setReplacing(true)}
              >
                {t('health.signInReplace')}
              </Button>
              <Button
                variant="link"
                size="sm"
                data-testid={`${kind}-clear`}
                onClick={(): void =>
                  onChange({
                    credentials: undefined,
                    clearCredentials: true,
                    credentialsSet: false,
                  })
                }
              >
                {t('health.signInClear')}
              </Button>
            </>
          ) : (
            <>
              <span className="caption text-text-muted" data-testid={`${kind}-credentials`}>
                {isSet ? t('health.signInCredentialsSet') : t('health.signInCredentialsNotSet')}
              </span>
              {isBasic ? (
                <>
                  {secret('username', t('health.signInUsername'), false)}
                  {secret('password', t('health.signInPassword'), true)}
                </>
              ) : (
                secret('bearerToken', t('health.signInBearerToken'), true)
              )}
              <Button
                variant="link"
                size="sm"
                data-testid={`${kind}-save`}
                disabled={!complete}
                onClick={save}
              >
                {t('health.signInSave')}
              </Button>
              {replacing ? (
                <Button variant="link" size="sm" data-testid={`${kind}-cancel`} onClick={close}>
                  {t('health.signInCancel')}
                </Button>
              ) : null}
            </>
          )}
        </div>
      )}
    </div>
  );
}
