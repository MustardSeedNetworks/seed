/**
 * CredentialsManager: the SNMP half of the device credential vault (#1799,
 * #2523). The device form only picks a credential; this is where one is added,
 * re-keyed or removed.
 *
 * SSH and WinRM logins live in the same vault but are not shown: a PUT is a
 * full update, so a form that does not model a kind would blank its fields.
 * For the same reason an edit locks the kind and asks for the secrets again —
 * the server never returns them, and a v3 credential re-saved as v2c could no
 * longer answer for the v3 devices that use it.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { Plus } from 'lucide-react';
import { type FormEvent, type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiActionError, useApiActionError } from '../../components/ui/ApiActionError';
import { useDeviceCredentials } from '../../hooks/useDeviceCredentials';
import type { Credentials } from '../../types/generated/device-credential-list-response';
import type { DeviceCredentialRequest } from '../../types/generated/device-credential-request';
import { describeCredential } from './TargetForm';

type SnmpKind = 'v2c' | 'v3';

interface Draft {
  kind: SnmpKind;
  name: string;
  community: string;
  user: string;
  authProto: string;
  authSecret: string;
  privProto: string;
  privSecret: string;
}

type View =
  | { kind: 'list' }
  | { kind: 'form'; editing: Credentials | null }
  | { kind: 'delete'; target: Credentials };

const KINDS = [
  { value: 'v2c', label: 'v2c' },
  { value: 'v3', label: 'v3' },
] as const;

// The names snmp.getAuthProtocol / getPrivProtocol accept. MD5 and DES are not
// offered for a new credential: both are broken. A credential already stored
// with one keeps it on the list (protoOptions), since dropping it to None
// would quietly save the credential with less security than it had.
const AUTH_PROTOS = ['SHA', 'SHA224', 'SHA256', 'SHA384', 'SHA512'];
const PRIV_PROTOS = ['AES', 'AES192', 'AES256', 'AES192C', 'AES256C'];

function protoOptions(offered: string[], stored: string | undefined, none: string) {
  const names = stored && !offered.includes(stored) ? [...offered, stored] : offered;
  return [{ value: '', label: none }, ...names.map((p) => ({ value: p, label: p }))];
}

function isSnmp(c: Credentials): boolean {
  return c.kind === 'v2c' || c.kind === 'v3';
}

function draftFor(c: Credentials | null): Draft {
  return {
    kind: c?.kind === 'v3' ? 'v3' : 'v2c',
    name: c?.name ?? '',
    community: '',
    user: c?.snmpV3User ?? '',
    authProto: c?.snmpV3AuthProto ?? '',
    authSecret: '',
    privProto: c?.snmpV3PrivProto ?? '',
    privSecret: '',
  };
}

type Missing =
  | 'nameRequired'
  | 'communityRequired'
  | 'userRequired'
  | 'authSecretRequired'
  | 'privNeedsAuth';

/** The request for a draft, or what is missing from it. */
function toRequest(d: Draft): DeviceCredentialRequest | Missing {
  const name = d.name.trim();
  if (!name) {
    return 'nameRequired';
  }
  if (d.kind === 'v2c') {
    return d.community.trim() ? { name, community: d.community } : 'communityRequired';
  }
  if (!d.user.trim()) {
    return 'userRequired';
  }
  // The poller refuses a protocol without its secret, and privacy without
  // authentication is not a USM security level.
  if (d.authProto && !d.authSecret) {
    return 'authSecretRequired';
  }
  if (d.privProto && (!d.authProto || !d.privSecret)) {
    return 'privNeedsAuth';
  }
  return {
    name,
    snmpV3User: d.user.trim(),
    ...(d.authProto ? { snmpV3AuthProto: d.authProto, snmpV3AuthSecret: d.authSecret } : {}),
    ...(d.privProto ? { snmpV3PrivProto: d.privProto, snmpV3PrivSecret: d.privSecret } : {}),
  };
}

interface CredentialsManagerProps {
  canWrite: boolean;
  onClose: () => void;
}

export function CredentialsManager({ canWrite, onClose }: CredentialsManagerProps): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const vault = useDeviceCredentials();
  const [view, setView] = useState<View>({ kind: 'list' });
  const [deleting, setDeleting] = useState<boolean>(false);
  const deleteAction = useApiActionError([view]);
  const snmp = vault.credentials.filter(isSnmp);

  if (view.kind === 'form') {
    return (
      <CredentialForm
        editing={view.editing}
        onSubmit={async (input): Promise<void> => {
          if (view.editing) {
            await vault.replace(view.editing.id, input);
          } else {
            await vault.create(input);
          }
          setView({ kind: 'list' });
        }}
        onCancel={(): void => setView({ kind: 'list' })}
      />
    );
  }

  if (view.kind === 'delete') {
    return (
      <ConfirmDialog
        open
        title={t('pollingTargets.credentials.confirmDelete', { name: view.target.name })}
        message={
          <div className="stack">
            <p>{t('pollingTargets.credentials.deleteMessage')}</p>
            <ApiActionError error={deleteAction.error} data-testid="credential-delete-error" />
          </div>
        }
        confirmLabel={t('common:buttons.delete')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        confirming={deleting}
        onConfirm={(): void => {
          setDeleting(true);
          void deleteAction
            .run(() => vault.remove(view.target.id))
            .then((result) => {
              setDeleting(false);
              if (result.ok) {
                setView({ kind: 'list' });
              }
            });
        }}
        onCancel={(): void => setView({ kind: 'list' })}
      />
    );
  }

  const readOnlyReason = canWrite ? undefined : t('pollingTargets.credentials.readOnly');
  return (
    <Modal
      open
      onClose={onClose}
      closeLabel={t('common:buttons.close')}
      size="md"
      title={t('pollingTargets.credentials.title')}
      footer={
        <>
          <Button onClick={onClose}>{t('common:buttons.close')}</Button>
          <Button
            variant="primary"
            icon={<Plus className="h-4 w-4" />}
            disabled={Boolean(readOnlyReason)}
            disabledReason={readOnlyReason}
            onClick={(): void => setView({ kind: 'form', editing: null })}
            data-testid="credential-add"
          >
            {t('pollingTargets.credentials.add')}
          </Button>
        </>
      }
    >
      <p className="mb-content text-sm text-text-secondary">
        {t('pollingTargets.credentials.intro')}
      </p>
      {vault.error ? (
        <Alert tone="error">
          {t('pollingTargets.credentialsLoadFailed', { reason: vault.error })}
        </Alert>
      ) : null}
      {!vault.loading && !vault.error && snmp.length === 0 ? (
        <p className="text-sm text-text-muted" data-testid="credential-empty">
          {t('pollingTargets.credentials.empty')}
        </p>
      ) : null}
      <ul className="divide-y divide-hairline" data-testid="credential-list">
        {snmp.map((c) => (
          <li
            key={c.id}
            className="flex-between gap-default py-3"
            data-testid={`credential-row-${c.id}`}
          >
            <div className="min-w-0">
              <p className="truncate font-medium text-text-primary">
                {c.name} <span className="text-text-muted">· {c.kind}</span>
              </p>
              <p className="text-xs text-text-muted">{describeCredential(c, t)}</p>
              {c.needsReentry ? (
                <StatusPill tone="error" label={t('common:secret.needsReentryShort')} />
              ) : null}
            </div>
            <div className="flex shrink-0 gap-compact">
              <Button
                size="sm"
                disabled={Boolean(readOnlyReason)}
                disabledReason={readOnlyReason}
                onClick={(): void => setView({ kind: 'form', editing: c })}
                data-testid="credential-edit"
              >
                {t('common:buttons.edit')}
              </Button>
              <Button
                size="sm"
                variant="destructive"
                disabled={Boolean(readOnlyReason)}
                disabledReason={readOnlyReason}
                onClick={(): void => setView({ kind: 'delete', target: c })}
                data-testid="credential-delete"
              >
                {t('common:buttons.delete')}
              </Button>
            </div>
          </li>
        ))}
      </ul>
    </Modal>
  );
}

interface CredentialFormProps {
  editing: Credentials | null;
  onSubmit: (input: DeviceCredentialRequest) => Promise<void>;
  onCancel: () => void;
}

function CredentialForm({ editing, onSubmit, onCancel }: CredentialFormProps): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const [draft, setDraft] = useState<Draft>(() => draftFor(editing));
  const [missing, setMissing] = useState<Missing | null>(null);
  const [submitting, setSubmitting] = useState<boolean>(false);
  const save = useApiActionError([draft]);

  const update = <K extends keyof Draft>(key: K, value: Draft[K]): void => {
    setDraft((prev) => ({ ...prev, [key]: value }));
    setMissing(null);
  };

  async function handleSubmit(e: FormEvent<HTMLFormElement>): Promise<void> {
    e.preventDefault();
    const request = toRequest(draft);
    if (typeof request === 'string') {
      setMissing(request);
      return;
    }
    setSubmitting(true);
    await save.run(() => onSubmit(request));
    setSubmitting(false);
  }

  const secret = (
    key: 'community' | 'authSecret' | 'privSecret',
    label: string,
    testId: string,
  ): JSX.Element => (
    <FormField label={label}>
      {(control) => (
        <Input
          {...control}
          type="password"
          autoComplete="new-password"
          value={draft[key]}
          onChange={(e): void => update(key, e.target.value)}
          data-testid={testId}
        />
      )}
    </FormField>
  );

  return (
    <Modal
      open
      onClose={onCancel}
      closeLabel={t('common:buttons.close')}
      size="md"
      title={
        editing
          ? t('pollingTargets.credentials.editTitle', { name: editing.name })
          : t('pollingTargets.credentials.addTitle')
      }
      closeOnBackdrop={false}
      footer={
        <>
          <Button onClick={onCancel}>{t('common:buttons.cancel')}</Button>
          <Button
            type="submit"
            form="credential-form"
            variant="primary"
            loading={submitting}
            data-testid="credential-save"
          >
            {submitting ? t('common:common.saving') : t('common:buttons.save')}
          </Button>
        </>
      }
    >
      <form
        id="credential-form"
        className="stack-lg"
        onSubmit={(e): void => {
          void handleSubmit(e);
        }}
      >
        {missing ? (
          <div data-testid="credential-form-error">
            <Alert tone="error">{t(`pollingTargets.credentials.${missing}`)}</Alert>
          </div>
        ) : null}
        <ApiActionError error={save.error} data-testid="credential-save-error" />
        {editing ? (
          <p className="text-sm text-text-secondary">
            {t('pollingTargets.credentials.secretsAgain')}
          </p>
        ) : null}
        <FormField label={t('pollingTargets.fieldName')} required>
          {(control) => (
            <Input
              {...control}
              value={draft.name}
              onChange={(e): void => update('name', e.target.value)}
              required
              data-testid="credential-name"
            />
          )}
        </FormField>
        <FormField label={t('pollingTargets.fieldSnmpVersion')}>
          {(control) => (
            <Select
              {...control}
              value={draft.kind}
              onValueChange={(value): void => update('kind', value === 'v3' ? 'v3' : 'v2c')}
              options={KINDS}
              disabled={editing !== null}
              data-testid="credential-kind"
            />
          )}
        </FormField>
        {draft.kind === 'v2c' ? (
          secret('community', t('pollingTargets.credentials.community'), 'credential-community')
        ) : (
          <>
            <FormField label={t('pollingTargets.credentials.user')}>
              {(control) => (
                <Input
                  {...control}
                  value={draft.user}
                  onChange={(e): void => update('user', e.target.value)}
                  data-testid="credential-user"
                />
              )}
            </FormField>
            <FormField label={t('pollingTargets.credentials.authProto')}>
              {(control) => (
                <Select
                  {...control}
                  value={draft.authProto}
                  onValueChange={(value): void => update('authProto', value)}
                  options={protoOptions(
                    AUTH_PROTOS,
                    editing?.snmpV3AuthProto,
                    t('pollingTargets.credentials.none'),
                  )}
                  data-testid="credential-auth-proto"
                />
              )}
            </FormField>
            {draft.authProto
              ? secret(
                  'authSecret',
                  t('pollingTargets.credentials.authSecret'),
                  'credential-auth-secret',
                )
              : null}
            <FormField label={t('pollingTargets.credentials.privProto')}>
              {(control) => (
                <Select
                  {...control}
                  value={draft.privProto}
                  onValueChange={(value): void => update('privProto', value)}
                  options={protoOptions(
                    PRIV_PROTOS,
                    editing?.snmpV3PrivProto,
                    t('pollingTargets.credentials.none'),
                  )}
                  data-testid="credential-priv-proto"
                />
              )}
            </FormField>
            {draft.privProto
              ? secret(
                  'privSecret',
                  t('pollingTargets.credentials.privSecret'),
                  'credential-priv-secret',
                )
              : null}
          </>
        )}
      </form>
    </Modal>
  );
}
