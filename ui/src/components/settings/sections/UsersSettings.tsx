/**
 * UsersSettings Component
 *
 * Settings → Users panel for the multi_user feature (seed#1191). Admin
 * accounts can list / create / promote / demote / deactivate / reactivate /
 * delete users; non-
 * admins see their own row only via /api/v1/users/me. Creating users
 * is Pro-gated server-side via the multi_user feature; the Create
 * button is disabled with an explanatory tooltip on Free / Starter.
 *
 * The Auth column tells local accounts from ones single sign-on created
 * (msn-owner-decisions §33). A single sign-on account's role comes from its
 * provider's group-to-role map at every sign-in, so it is not edited here. An
 * admin can link an identity (issuer + subject) to a local account, which then
 * signs in through the provider and keeps its own role.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CategoryChip } from '@mustardseednetworks/ui-shared/CategoryChip';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { StatusPill, type StatusTone } from '@mustardseednetworks/ui-shared/StatusPill';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import type { TFunction } from 'i18next';
import type React from 'react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api/client';
import { useLicense } from '../../../contexts/LicenseContext';
import type { SSOSettingsResponse } from '../../../types/generated/sso-settings-response';
import type { UserResponse } from '../../../types/generated/user-response';
import { Link2, Plus, Trash2, Unlink, Users } from '../../ui/Icons';

const ROLES = ['admin', 'operator', 'viewer'] as const;
type Role = (typeof ROLES)[number];
type UserRow = Omit<UserResponse, 'role'> & { role: Role };

function formatLastLogin(value: string | undefined, locale: string): string {
  if (!value) return '—';
  try {
    return new Date(value).toLocaleString(locale);
  } catch {
    return value;
  }
}

// i18next's TFunction carries the namespace tuple as a generic so the
// keys are typed against the loaded resource bundles. Use the project's
// concrete TFunction type rather than the loose (k: string) => string
// signature — that older helper signature is no longer assignable from
// useTranslation's return value under stricter TS.
type StatusT = TFunction<readonly ['settings', 'errors']>;

function statusOf(u: UserRow, t: StatusT): string {
  if (!u.isActive) return t('settings:users.status.disabled');
  if (u.lockedUntilFuture) return t('settings:users.status.locked');
  return t('settings:users.status.active');
}

function statusTone(u: UserRow): StatusTone {
  if (!u.isActive) return 'unknown';
  return u.lockedUntilFuture ? 'warning' : 'success';
}

function toRole(value: string): Role {
  return ROLES.find((r) => r === value) ?? 'viewer';
}

function toRow(u: UserResponse): UserRow {
  return { ...u, role: toRole(u.role) };
}

function listUsers(): Promise<UserRow[]> {
  return api.get<UserResponse[] | null>('/api/v1/users').then((list) => (list ?? []).map(toRow));
}

function providerLabel(u: UserRow, t: StatusT): string {
  if (u.authProvider === 'oidc') return t('settings:users.providers.oidc');
  return u.ssoSubject ? t('settings:users.providers.linked') : t('settings:users.providers.local');
}

export function UsersSettings(): React.ReactElement {
  const { t } = useTranslation(['settings', 'errors', 'common']);
  const locale = useLocale();
  const { status: licenseStatus, refresh: refreshLicense } = useLicense();

  const [users, setUsers] = useState<UserRow[]>([]);
  const [me, setMe] = useState<UserRow | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Create-user form
  const [newUsername, setNewUsername] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [newRole, setNewRole] = useState<Role>('viewer');
  const [creating, setCreating] = useState(false);

  const [deleteTarget, setDeleteTarget] = useState<UserRow | null>(null);
  const [resetTarget, setResetTarget] = useState<UserRow | null>(null);
  const [resetDone, setResetDone] = useState<string | null>(null);

  // Linking an identity to a local account.
  const [issuers, setIssuers] = useState<{ value: string; label: string }[]>([]);
  const [linkTarget, setLinkTarget] = useState<UserRow | null>(null);
  const [linkIssuer, setLinkIssuer] = useState('');
  const [linkSubject, setLinkSubject] = useState('');
  const [linking, setLinking] = useState(false);
  const labels = useTableLabels<UserRow>({ loading: t('settings:users.title') });

  const isAdmin = me?.role === 'admin';
  const roleOptions = [
    { value: 'admin', label: t('settings:users.roles.admin') },
    { value: 'operator', label: t('settings:users.roles.operator') },
    { value: 'viewer', label: t('settings:users.roles.viewer') },
  ];

  const columns: DataTableColumn<UserRow>[] = [
    {
      key: 'username',
      header: t('settings:users.columns.username'),
      sortValue: (u) => u.username,
      cell: (u) => (
        <span data-testid={`user-row-${u.username}`}>
          {u.username}
          {me?.username === u.username && (
            <span className="ml-1 text-xs text-text-muted">{t('settings:users.currentUser')}</span>
          )}
        </span>
      ),
    },
    {
      key: 'role',
      header: t('settings:users.columns.role'),
      sortValue: (u) => u.role,
      cell: (u) =>
        isAdmin && me?.username !== u.username && u.authProvider === 'local' ? (
          <Select
            aria-label={t('settings:users.columns.role')}
            value={u.role}
            options={roleOptions}
            onValueChange={(value) => void handleRoleChange(u, toRole(value))}
            data-testid={`role-select-${u.username}`}
          />
        ) : (
          t(`settings:users.roles.${u.role}`)
        ),
    },
    {
      key: 'authProvider',
      header: t('settings:users.columns.authProvider'),
      sortValue: (u) => u.authProvider,
      cell: (u) => <CategoryChip label={providerLabel(u, t)} />,
    },
    {
      key: 'lastLogin',
      header: t('settings:users.columns.lastLogin'),
      sortValue: (u) => u.lastLogin ?? '',
      cell: (u) => formatLastLogin(u.lastLogin, locale),
    },
    {
      key: 'status',
      header: t('settings:users.columns.status'),
      sortValue: (u) => statusOf(u, t),
      cell: (u) => <StatusPill tone={statusTone(u)} label={statusOf(u, t)} />,
    },
  ];
  const canCreate =
    isAdmin && licenseStatus !== null && Boolean(licenseStatus?.features?.includes?.('multi_user'));
  const canLink = isAdmin && Boolean(licenseStatus?.features?.includes?.('sso'));

  const refresh = async (): Promise<void> => {
    setError(null);
    try {
      await refreshLicense();
      const meRow = toRow(await api.get<UserResponse>('/api/v1/users/me'));
      setMe(meRow);
      if (meRow.role === 'admin') {
        setUsers(await listUsers());
      } else {
        setUsers([meRow]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:users.loadFailed'));
    }
    setLoading(false);
  };

  useEffect(() => {
    void refresh();
  }, [refresh]);

  // An identity is linked under one of the configured providers' issuers.
  useEffect(() => {
    if (!canLink) return;
    api
      .get<SSOSettingsResponse>('/api/v1/sso/settings')
      .then((resp) =>
        setIssuers(resp.providers.map((p) => ({ value: p.issuer, label: p.displayName || p.id }))),
      )
      .catch(() => setIssuers([]));
  }, [canLink]);

  const openLink = (target: UserRow): void => {
    setLinkTarget(target);
    setLinkIssuer(issuers[0]?.value ?? '');
    setLinkSubject('');
  };

  const handleLink = async (): Promise<void> => {
    if (!linkTarget || !linkIssuer || !linkSubject.trim()) return;
    setLinking(true);
    setError(null);
    try {
      await api.put(`/api/v1/users/${encodeURIComponent(linkTarget.username)}/sso-identity`, {
        issuer: linkIssuer,
        subject: linkSubject.trim(),
      });
      setLinkTarget(null);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:users.linkFailed'));
    }
    setLinking(false);
  };

  const handleUnlink = async (target: UserRow): Promise<void> => {
    setError(null);
    try {
      await api.delete(`/api/v1/users/${encodeURIComponent(target.username)}/sso-identity`);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:users.linkFailed'));
    }
  };

  const handleCreate = async (): Promise<void> => {
    if (!newUsername.trim() || !newPassword) return;
    setCreating(true);
    setError(null);
    try {
      await api.post('/api/v1/users', {
        username: newUsername.trim(),
        password: newPassword,
        role: newRole,
      });
      setNewUsername('');
      setNewPassword('');
      setNewRole('viewer');
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:users.createFailed'));
    }
    setCreating(false);
  };

  const handleRoleChange = async (target: UserRow, role: Role): Promise<void> => {
    if (role === target.role) return;
    setError(null);
    try {
      await api.patch(`/api/v1/users/${encodeURIComponent(target.username)}`, { role });
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:users.updateRoleFailed'));
    }
  };

  const handleActiveChange = async (target: UserRow, isActive: boolean): Promise<void> => {
    setError(null);
    try {
      await api.patch(`/api/v1/users/${encodeURIComponent(target.username)}`, { isActive });
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:users.updateActiveFailed'));
    }
  };

  const handleDelete = async (target: UserRow): Promise<void> => {
    setDeleteTarget(null);
    setError(null);
    try {
      await api.delete(`/api/v1/users/${encodeURIComponent(target.username)}`);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:users.deleteFailed'));
    }
  };

  const handleResetFactors = async (target: UserRow): Promise<void> => {
    setResetTarget(null);
    setResetDone(null);
    setError(null);
    try {
      await api.delete(`/api/v1/users/${encodeURIComponent(target.username)}/factors`);
      setResetDone(target.username);
    } catch (err) {
      setError(err instanceof Error ? err.message : t('errors:users.resetFactorsFailed'));
    }
  };

  const tierLabel = licenseStatus?.tier ?? 'Free';

  return (
    <CollapsibleSection
      title={
        <div className="inline-flex items-center gap-compact">
          <Users className="w-4 h-4" />
          <span>{t('settings:users.title')}</span>
        </div>
      }
      defaultOpen={false}
    >
      <div className="stack-sm" data-testid="users-settings-section">
        <p className="text-sm text-text-secondary">{t('settings:users.description')}</p>

        {isAdmin && !canCreate && (
          <div className="rounded-lg border border-status-warning/30 bg-status-warning/5 pad-sm text-sm text-status-warning-strong">
            {t('errors:users.featureRequired')} <strong>{tierLabel}</strong>
          </div>
        )}

        {error ? (
          <div
            className="rounded-lg border border-status-error/30 bg-status-error/5 pad-sm text-sm text-status-error-strong"
            data-testid="users-settings-error"
          >
            {error}
          </div>
        ) : null}

        {resetDone ? (
          <p
            role="status"
            className="text-sm text-text-secondary"
            data-testid="users-factors-reset"
          >
            {t('settings:users.factorsReset', { username: resetDone })}
          </p>
        ) : null}

        {isAdmin && (
          <div className="flex flex-wrap items-end gap-compact">
            <FormField
              label={t('settings:users.columns.username')}
              id="new-username"
              className="flex-1 min-w-[12rem]"
            >
              {(control) => (
                <Input
                  {...control}
                  value={newUsername}
                  onChange={(e) => setNewUsername(e.target.value)}
                  placeholder="alice"
                  maxLength={64}
                  disabled={!canCreate || creating}
                  data-testid="new-username-input"
                />
              )}
            </FormField>
            <FormField
              label={t('common:labels.password')}
              id="new-password"
              className="flex-1 min-w-[12rem]"
            >
              {(control) => (
                <Input
                  {...control}
                  type="password"
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  placeholder="≥ 12 chars, mixed case + digit + symbol"
                  disabled={!canCreate || creating}
                  data-testid="new-password-input"
                />
              )}
            </FormField>
            <FormField label={t('settings:users.columns.role')} className="min-w-[8rem]">
              {(control) => (
                <Select
                  {...control}
                  value={newRole}
                  options={roleOptions}
                  onValueChange={(value) => setNewRole(toRole(value))}
                  disabled={!canCreate || creating}
                  data-testid="new-role-select"
                />
              )}
            </FormField>
            <Tooltip text={canCreate ? undefined : t('errors:users.featureRequired')}>
              <Button
                variant="primary"
                icon={<Plus className="w-4 h-4" />}
                disabled={!canCreate || creating || !newUsername.trim() || !newPassword}
                loading={creating}
                onClick={() => void handleCreate()}
                data-testid="create-user-button"
              >
                {t('settings:users.addUser')}
              </Button>
            </Tooltip>
          </div>
        )}

        {loading ? (
          <div className="text-sm text-text-muted">{t('common:status.loading')}</div>
        ) : users.length === 0 ? (
          <div className="text-sm text-text-muted">{t('settings:users.none')}</div>
        ) : (
          <DataTable
            rows={users}
            columns={columns}
            getRowKey={(u) => String(u.id)}
            caption={t('settings:users.title')}
            empty={null}
            labels={labels}
            pageSize={10}
            defaultSort={{ key: 'username', direction: 'asc' }}
            data-testid="users-table"
            rowActions={(u) => (
              <div className="flex gap-compact">
                {canLink && u.authProvider === 'local' && issuers.length > 0 ? (
                  u.ssoSubject ? (
                    <Button
                      variant="secondary"
                      size="sm"
                      icon={<Unlink className="w-3 h-3" />}
                      onClick={() => void handleUnlink(u)}
                      data-testid={`unlink-sso-${u.username}`}
                    >
                      {t('settings:users.unlinkSso')}
                    </Button>
                  ) : (
                    <Button
                      variant="secondary"
                      size="sm"
                      icon={<Link2 className="w-3 h-3" />}
                      onClick={() => openLink(u)}
                      data-testid={`link-sso-${u.username}`}
                    >
                      {t('settings:users.linkSso')}
                    </Button>
                  )
                ) : null}
                {isAdmin && me?.username !== u.username ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => void handleActiveChange(u, !u.isActive)}
                    data-testid={`${u.isActive ? 'deactivate' : 'reactivate'}-user-${u.username}`}
                  >
                    {u.isActive
                      ? t('settings:users.deactivateUser')
                      : t('settings:users.reactivateUser')}
                  </Button>
                ) : null}
                {isAdmin && me?.username !== u.username ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => setResetTarget(u)}
                    data-testid={`reset-factors-${u.username}`}
                  >
                    {t('settings:users.resetFactors')}
                  </Button>
                ) : null}
                {isAdmin && me?.username !== u.username ? (
                  <Button
                    variant="destructive"
                    size="sm"
                    icon={<Trash2 className="w-3 h-3" />}
                    onClick={() => setDeleteTarget(u)}
                    data-testid={`delete-user-${u.username}`}
                  >
                    {t('settings:users.deleteUser')}
                  </Button>
                ) : null}
              </div>
            )}
          />
        )}

        {linkTarget ? (
          <div
            className="rounded-lg border border-surface-border bg-surface-raised pad-sm stack-xs"
            data-testid="link-sso-form"
          >
            <h4 className="text-sm font-medium">
              {t('settings:users.linkTitle', { username: linkTarget.username })}
            </h4>
            <p className="text-sm text-text-secondary">{t('settings:users.linkHint')}</p>
            <FormField label={t('settings:users.linkProvider')}>
              {(control) => (
                <Select
                  {...control}
                  value={linkIssuer}
                  options={issuers}
                  onValueChange={setLinkIssuer}
                  disabled={linking}
                  data-testid="link-sso-issuer"
                />
              )}
            </FormField>
            <FormField label={t('settings:users.linkSubject')} id="link-sso-subject">
              {(control) => (
                <Input
                  {...control}
                  value={linkSubject}
                  onChange={(e) => setLinkSubject(e.target.value)}
                  maxLength={255}
                  disabled={linking}
                  data-testid="link-sso-subject"
                />
              )}
            </FormField>
            <div className="flex justify-end gap-compact">
              <Button variant="secondary" size="sm" onClick={() => setLinkTarget(null)}>
                {t('common:buttons.cancel')}
              </Button>
              <Button
                variant="primary"
                size="sm"
                loading={linking}
                disabled={linking || !linkIssuer || !linkSubject.trim()}
                onClick={() => void handleLink()}
                data-testid="link-sso-save"
              >
                {t('settings:users.linkSso')}
              </Button>
            </div>
          </div>
        ) : null}
      </div>
      <ConfirmDialog
        open={deleteTarget !== null}
        title={t('settings:users.confirmDelete', { username: deleteTarget?.username ?? '' })}
        message={t('settings:users.confirmDeletePrompt', {
          username: deleteTarget?.username ?? '',
        })}
        confirmLabel={t('settings:users.deleteUser')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={() => {
          if (deleteTarget) void handleDelete(deleteTarget);
        }}
        onCancel={() => setDeleteTarget(null)}
      />
      <ConfirmDialog
        open={resetTarget !== null}
        title={t('settings:users.confirmResetFactors', { username: resetTarget?.username ?? '' })}
        message={t('settings:users.confirmResetFactorsPrompt', {
          username: resetTarget?.username ?? '',
        })}
        confirmLabel={t('settings:users.resetFactors')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={() => {
          if (resetTarget) void handleResetFactors(resetTarget);
        }}
        onCancel={() => setResetTarget(null)}
      />
    </CollapsibleSection>
  );
}
