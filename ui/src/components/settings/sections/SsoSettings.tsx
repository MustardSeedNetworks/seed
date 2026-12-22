/**
 * SsoSettings Component
 *
 * Settings → Single sign-on (msn-owner-decisions §33). An admin lists the
 * OpenID Connect providers people may sign in through, and for each one maps
 * identity-provider groups to Seed roles. An account is created at first
 * sign-in only when one of the person's groups is mapped; with no match the
 * sign-in is refused. Accounts are keyed on the provider's issuer and subject,
 * never on email.
 *
 * GET and PUT /api/v1/sso/settings are admin-only and Pro. PUT replaces the
 * whole list. The client secret is write-only: the server never returns it,
 * and a provider sent without one keeps the stored secret.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { Toggle } from '@mustardseednetworks/ui-shared/Toggle';
import type React from 'react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api/client';
import { useLicense } from '../../../contexts/LicenseContext';
import type { SSOSettingsRequest } from '../../../types/generated/sso-settings-request';
import type {
  SSOProviderSettings,
  SSORoleMapping,
  SSOSettingsResponse,
} from '../../../types/generated/sso-settings-response';
import { Key, Plus, Trash2 } from '../../ui/Icons';

type Role = SSORoleMapping['role'];
const ROLES: readonly Role[] = ['viewer', 'operator', 'admin'];

function callbackUrl(): string {
  return `${window.location.origin}/api/v1/sso/callback`;
}

function newProvider(existing: readonly SSOProviderSettings[]): SSOProviderSettings {
  let n = existing.length + 1;
  while (existing.some((p) => p.id === `idp-${n}`)) n++;
  return {
    id: `idp-${n}`,
    displayName: '',
    enabled: false,
    issuer: '',
    clientId: '',
    clientSecret: '',
    hasClientSecret: false,
    clientSecretNeedsReentry: false,
    redirectUrl: callbackUrl(),
    scopes: [],
    groupsClaim: '',
    roleMap: [],
  };
}

export function SsoSettings(): React.ReactElement {
  const { t } = useTranslation(['settings', 'errors', 'common']);
  const { status: licenseStatus } = useLicense();
  const canEdit = Boolean(licenseStatus?.features?.includes?.('sso'));

  const [providers, setProviders] = useState<SSOProviderSettings[]>([]);
  // Providers the server already holds keep their id: the server finds the
  // stored client secret by it.
  const [storedIds, setStoredIds] = useState<ReadonlySet<string>>(new Set());
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);

  const load = async (): Promise<void> => {
    setError(null);
    try {
      const resp = await api.get<SSOSettingsResponse>('/api/v1/sso/settings');
      const list = resp.providers.map((p) => ({ ...p, clientSecret: '' }));
      setProviders(list);
      setStoredIds(new Set(list.map((p) => p.id)));
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:sso.loadFailed'));
    }
    setLoading(false);
  };

  useEffect(() => {
    if (canEdit) {
      void load();
    } else {
      setLoading(false);
    }
  }, [canEdit, load]);

  const update = (index: number, patch: Partial<SSOProviderSettings>): void => {
    setSaved(false);
    setProviders((prev) => prev.map((p, i) => (i === index ? { ...p, ...patch } : p)));
  };

  const handleSave = async (): Promise<void> => {
    setSaving(true);
    setError(null);
    setSaved(false);
    const body: SSOSettingsRequest = { providers };
    try {
      await api.put('/api/v1/sso/settings', body);
      setSaved(true);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:sso.saveFailed'));
    }
    setSaving(false);
  };

  const disabled = !canEdit || saving;

  return (
    <CollapsibleSection
      title={
        <div className="inline-flex items-center gap-compact">
          <Key className="w-4 h-4" />
          <span>{t('settings:sso.title')}</span>
        </div>
      }
      defaultOpen={false}
    >
      <div className="stack-sm" data-testid="sso-settings-section">
        <p className="text-sm text-text-secondary">{t('settings:sso.description')}</p>

        {!canEdit && (
          <div className="rounded-lg border border-status-warning/30 bg-status-warning/5 pad-sm text-sm text-status-warning-strong">
            {t('errors:sso.featureRequired')}
          </div>
        )}

        {error ? (
          <div
            className="rounded-lg border border-status-error/30 bg-status-error/5 pad-sm text-sm text-status-error-strong"
            data-testid="sso-error"
          >
            {error}
          </div>
        ) : null}

        {saved ? (
          <div className="rounded-lg border border-status-success/30 bg-status-success/5 pad-sm text-sm text-status-success-strong">
            {t('settings:sso.status.saved')}
          </div>
        ) : null}

        {loading ? (
          <div className="text-sm text-text-muted">{t('common:status.loading')}</div>
        ) : (
          <div className="stack-sm">
            {providers.length === 0 && canEdit ? (
              <p className="text-sm text-text-muted">{t('settings:sso.none')}</p>
            ) : null}
            {providers.map((p, index) => (
              <ProviderCard
                key={index}
                provider={p}
                idLocked={storedIds.has(p.id)}
                disabled={disabled}
                onChange={(patch) => update(index, patch)}
                onRemove={() => {
                  setSaved(false);
                  setProviders((prev) => prev.filter((_, i) => i !== index));
                }}
              />
            ))}
            <div className="flex justify-between">
              <Button
                variant="secondary"
                size="sm"
                icon={<Plus className="w-4 h-4" />}
                disabled={disabled}
                onClick={() => setProviders((prev) => [...prev, newProvider(prev)])}
                data-testid="sso-add-provider"
              >
                {t('settings:sso.actions.addProvider')}
              </Button>
              <Button
                variant="primary"
                size="sm"
                disabled={disabled}
                loading={saving}
                onClick={() => void handleSave()}
                data-testid="sso-save"
              >
                {t('settings:sso.actions.save')}
              </Button>
            </div>
          </div>
        )}
      </div>
    </CollapsibleSection>
  );
}

interface ProviderCardProps {
  provider: SSOProviderSettings;
  idLocked: boolean;
  disabled: boolean;
  onChange: (patch: Partial<SSOProviderSettings>) => void;
  onRemove: () => void;
}

function ProviderCard({
  provider: p,
  idLocked,
  disabled,
  onChange,
  onRemove,
}: ProviderCardProps): React.ReactElement {
  const { t } = useTranslation(['settings', 'common']);
  const roleOptions = ROLES.map((r) => ({
    value: r,
    label: t(`settings:users.roles.${r}`),
  }));
  const setMapping = (index: number, patch: Partial<SSORoleMapping>): void =>
    onChange({
      roleMap: p.roleMap.map((m, i) => (i === index ? { ...m, ...patch } : m)),
    });

  return (
    <div
      className="rounded-lg border border-surface-border bg-surface-raised pad-sm stack-xs"
      data-testid={`sso-provider-${p.id}`}
    >
      <div className="flex-between">
        <h4 className="text-sm font-medium">{p.displayName || p.id}</h4>
        <div className="flex items-center gap-compact">
          <Toggle
            label={t('settings:sso.fields.enabled')}
            checked={p.enabled}
            disabled={disabled}
            onChange={(checked) => onChange({ enabled: checked })}
            data-testid={`sso-enable-${p.id}`}
          />
          <Button
            variant="destructive"
            size="sm"
            icon={<Trash2 className="w-3 h-3" />}
            disabled={disabled}
            onClick={onRemove}
            data-testid={`sso-remove-${p.id}`}
          >
            {t('settings:sso.actions.remove')}
          </Button>
        </div>
      </div>

      <FormField
        label={t('settings:sso.fields.id')}
        id={`sso-${p.id}-id`}
        hint={t('settings:sso.fields.idHint')}
      >
        {(control) => (
          <Input
            {...control}
            value={p.id}
            onChange={(e) => onChange({ id: e.target.value })}
            maxLength={32}
            disabled={disabled || idLocked}
            data-testid={`sso-id-${p.id}`}
          />
        )}
      </FormField>

      <FormField label={t('settings:sso.fields.displayName')} id={`sso-${p.id}-name`}>
        {(control) => (
          <Input
            {...control}
            value={p.displayName}
            onChange={(e) => onChange({ displayName: e.target.value })}
            maxLength={64}
            disabled={disabled}
            data-testid={`sso-display-name-${p.id}`}
          />
        )}
      </FormField>

      <FormField
        label={t('settings:sso.fields.issuer')}
        id={`sso-${p.id}-iss`}
        hint={t('settings:sso.fields.issuerHint')}
      >
        {(control) => (
          <Input
            {...control}
            value={p.issuer}
            onChange={(e) => onChange({ issuer: e.target.value })}
            placeholder="https://idp.example.com/application/o/seed/"
            disabled={disabled}
            data-testid={`sso-issuer-${p.id}`}
          />
        )}
      </FormField>

      <FormField label={t('settings:sso.fields.clientId')} id={`sso-${p.id}-cid`}>
        {(control) => (
          <Input
            {...control}
            value={p.clientId}
            onChange={(e) => onChange({ clientId: e.target.value })}
            disabled={disabled}
            data-testid={`sso-client-id-${p.id}`}
          />
        )}
      </FormField>

      <FormField
        label={t('settings:sso.fields.clientSecret')}
        id={`sso-${p.id}-cs`}
        {...(p.clientSecretNeedsReentry && !p.clientSecret
          ? { error: t('common:secret.needsReentry') }
          : {})}
      >
        {(control) => (
          <Input
            {...control}
            type="password"
            value={p.clientSecret ?? ''}
            onChange={(e) => onChange({ clientSecret: e.target.value })}
            placeholder={p.hasClientSecret ? t('settings:sso.fields.clientSecretMask') : ''}
            disabled={disabled}
            data-testid={`sso-client-secret-${p.id}`}
          />
        )}
      </FormField>

      <FormField
        label={t('settings:sso.fields.redirectUrl')}
        id={`sso-${p.id}-ru`}
        hint={t('settings:sso.fields.redirectUrlHint')}
      >
        {(control) => (
          <Input
            {...control}
            value={p.redirectUrl}
            onChange={(e) => onChange({ redirectUrl: e.target.value })}
            disabled={disabled}
            data-testid={`sso-redirect-${p.id}`}
          />
        )}
      </FormField>

      <FormField
        label={t('settings:sso.fields.groupsClaim')}
        id={`sso-${p.id}-gc`}
        hint={t('settings:sso.fields.groupsClaimHint')}
      >
        {(control) => (
          <Input
            {...control}
            value={p.groupsClaim}
            onChange={(e) => onChange({ groupsClaim: e.target.value })}
            placeholder="groups"
            disabled={disabled}
            data-testid={`sso-groups-claim-${p.id}`}
          />
        )}
      </FormField>

      <div className="stack-xs" data-testid={`sso-role-map-${p.id}`}>
        <h5 className="text-sm font-medium">{t('settings:sso.roleMap.title')}</h5>
        <p className="text-xs text-text-muted">{t('settings:sso.roleMap.hint')}</p>
        {p.roleMap.map((m, index) => (
          <div key={index} className="flex flex-wrap items-end gap-compact">
            <FormField
              label={t('settings:sso.roleMap.group')}
              id={`sso-${p.id}-group-${index}`}
              className="flex-1 min-w-[12rem]"
            >
              {(control) => (
                <Input
                  {...control}
                  value={m.group}
                  onChange={(e) => setMapping(index, { group: e.target.value })}
                  disabled={disabled}
                  data-testid={`sso-group-${p.id}-${index}`}
                />
              )}
            </FormField>
            <FormField label={t('settings:sso.roleMap.role')} className="min-w-[8rem]">
              {(control) => (
                <Select
                  {...control}
                  value={m.role}
                  options={roleOptions}
                  onValueChange={(value) =>
                    setMapping(index, {
                      role: ROLES.find((r) => r === value) ?? 'viewer',
                    })
                  }
                  disabled={disabled}
                  data-testid={`sso-role-${p.id}-${index}`}
                />
              )}
            </FormField>
            <Button
              iconOnly
              variant="secondary"
              size="sm"
              icon={<Trash2 className="w-3 h-3" />}
              disabled={disabled}
              onClick={() => onChange({ roleMap: p.roleMap.filter((_, i) => i !== index) })}
              aria-label={t('settings:sso.roleMap.remove')}
              data-testid={`sso-remove-mapping-${p.id}-${index}`}
            />
          </div>
        ))}
        <div>
          <Button
            variant="secondary"
            size="sm"
            icon={<Plus className="w-3 h-3" />}
            disabled={disabled}
            onClick={() =>
              onChange({
                roleMap: [...p.roleMap, { group: '', role: 'viewer' }],
              })
            }
            data-testid={`sso-add-mapping-${p.id}`}
          >
            {t('settings:sso.roleMap.add')}
          </Button>
        </div>
      </div>
    </div>
  );
}
