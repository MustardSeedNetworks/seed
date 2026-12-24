/**
 * ApiTokensSettings Component
 *
 * Settings panel for personal-access API tokens (Phase D-2 of
 * LICENSE_STRATEGY). Free and Starter tiers can see the panel and
 * their existing tokens but cannot mint new ones — the mint button
 * is disabled with a tooltip explaining the Pro requirement.
 *
 * Token plaintext is shown ONLY at creation time (server-side: only
 * SHA-256 hex is stored). The freshly minted token stays visible in
 * the UI until the user dismisses it.
 */

import { CopyButton } from '@mustardseednetworks/ui-shared/CopyButton';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type React from 'react';
import { useCopyButton } from '../../../hooks/useCopyButton';

import type { MintTokenResponse } from '../../../types/generated/mint-token-response';

// The hand-typed mirror omitted `scope`, so a minted token's scope could not
// be shown or checked in this view (seed#2393).
export type { MintTokenResponse };

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import { useEffect, useState } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { api } from '../../../api/client';
import { useLicense } from '../../../contexts/LicenseContext';
import { useRole } from '../../../contexts/RoleContext';
import { useUpgradeHint } from '../../../hooks/useUpgradeHint';
import { Key, Plus, Trash2 } from '../../ui/Icons';

interface ApiToken {
  id: string;
  name: string;
  prefix: string;
  createdAt: string;
  lastUsedAt?: string;
  revokedAt?: string;
  /** Absent on a token made before every token had a scope: it has its owner's role. */
  scope?: string;
}

const SCOPES = ['viewer', 'operator', 'admin'] as const;
type Scope = (typeof SCOPES)[number];

function toScope(value: string | undefined): Scope | undefined {
  return SCOPES.find((scope) => scope === value);
}

const ZERO_TIME_PREFIX = '0001-01-01';

function isZeroTime(value: string | undefined): boolean {
  return !value || value.startsWith(ZERO_TIME_PREFIX);
}

function formatDate(value: string | undefined, locale: string): string {
  if (isZeroTime(value)) return '—';
  try {
    return new Date(value as string).toLocaleDateString(locale);
  } catch {
    return value as string;
  }
}

function listTokens(): Promise<ApiToken[]> {
  return api.get<ApiToken[] | null>('/api/v1/tokens').then((list) => list ?? []);
}

export function ApiTokensSettings({
  defaultOpen = false,
}: {
  defaultOpen?: boolean;
}): React.ReactElement {
  const { t } = useTranslation(['settings', 'common']);
  const copyButton = useCopyButton();
  const locale = useLocale();
  // License state is sourced from the shared LicenseProvider so every
  // tier-aware UI surface stays in sync; this panel used to fetch it
  // inline (pre-PR-A4).
  const { status: licenseStatus, refresh: refreshLicense } = useLicense();
  // #1226: viewers are read-only — block the mint flow regardless of tier.
  const { canWrite, isAdmin } = useRole();
  const [tokens, setTokens] = useState<ApiToken[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [newTokenName, setNewTokenName] = useState('');
  const [newTokenScope, setNewTokenScope] = useState<Scope>('viewer');
  const [minting, setMinting] = useState(false);
  const [mintedToken, setMintedToken] = useState<MintTokenResponse | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<ApiToken | null>(null);
  const labels = useTableLabels<ApiToken>({ loading: t('apiTokens.title') });

  const columns: DataTableColumn<ApiToken>[] = [
    {
      key: 'name',
      header: t('apiTokens.colName'),
      sortValue: (token) => token.name,
      // One column, so Revoke needs no sideways scroll in the drawer or on a phone.
      cell: (token) => {
        const scope = toScope(token.scope);
        const details = [
          {
            label: t('apiTokens.access'),
            value: scope ? t(`users.roles.${scope}`) : t('apiTokens.accessOwner'),
          },
          { label: t('apiTokens.colCreated'), value: formatDate(token.createdAt, locale) },
          { label: t('apiTokens.lastUsed'), value: formatDate(token.lastUsedAt, locale) },
        ];
        return (
          <div className="max-w-40 break-words sm:max-w-72">
            <div className="text-text-primary">{token.name}</div>
            <div className="font-mono text-xs text-text-muted">{token.prefix}…</div>
            <dl className="pt-1 text-xs">
              {details.map(({ label, value }) => (
                <div key={label} className="flex gap-tight">
                  <dt className="shrink-0 text-text-muted">{label}</dt>
                  <dd className="min-w-0">{value}</dd>
                </div>
              ))}
            </dl>
          </div>
        );
      },
    },
  ];

  const refresh = async (): Promise<void> => {
    setError(null);
    try {
      const [, tokenList] = await Promise.all([refreshLicense(), listTokens()]);
      setTokens(tokenList.sort((a, b) => b.createdAt.localeCompare(a.createdAt)));
    } catch (err) {
      setError(err instanceof Error ? err.message : t('apiTokens.loadFailed'));
    }
    setLoading(false);
  };

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const handleMint = async (): Promise<void> => {
    const trimmed = newTokenName.trim();
    if (!trimmed) return;
    setMinting(true);
    setError(null);
    try {
      const created = await api.post<MintTokenResponse>('/api/v1/tokens', {
        name: trimmed,
        scope: newTokenScope,
      });
      setMintedToken(created);
      setNewTokenName('');
      setNewTokenScope('viewer');
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('apiTokens.mintFailed'));
    }
    setMinting(false);
  };

  const handleRevoke = async (token: ApiToken): Promise<void> => {
    setRevokeTarget(null);
    setError(null);
    try {
      await api.delete(`/api/v1/tokens/${token.id}`);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : t('apiTokens.revokeFailed'));
    }
  };

  const upgradeHint = useUpgradeHint('Pro');
  const canMint = licenseStatus?.canMintTokens ?? false;
  const tierLabel = licenseStatus?.tier ?? 'Free';

  return (
    <CollapsibleSection
      title={
        <div className="inline-flex items-center gap-compact">
          <Key className="w-4 h-4" />
          <span>{t('apiTokens.title')}</span>
        </div>
      }
      defaultOpen={defaultOpen}
    >
      <div className="stack-sm">
        <p className="text-sm text-text-secondary">
          <Trans
            i18nKey="apiTokens.description"
            ns="settings"
            components={{ strong: <strong /> }}
          />
        </p>

        {!canMint && (
          <div className="rounded-lg border border-status-warning/30 bg-status-warning/5 pad-sm text-sm text-status-warning-strong">
            <Trans
              i18nKey="apiTokens.tierWarning"
              ns="settings"
              values={{ tier: tierLabel }}
              components={{ tier: <strong /> }}
            />{' '}
            {upgradeHint}
          </div>
        )}

        {error ? (
          <div className="rounded-lg border border-status-error/30 bg-status-error/5 pad-sm text-sm text-status-error-strong">
            {error}
          </div>
        ) : null}

        {mintedToken ? (
          <div className="rounded-lg border border-status-success/40 bg-status-success/5 pad-sm stack-xs">
            <div className="text-sm font-medium text-status-success-strong">
              {t('apiTokens.created')}
            </div>
            <code
              className="block break-all rounded bg-surface-raised px-cell py-compact text-xs"
              data-testid="api-token-secret"
            >
              {mintedToken.token}
            </code>
            <div className="flex gap-compact">
              <CopyButton {...copyButton} text={mintedToken.token} data-testid="api-token-copy" />
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setMintedToken(null)}
                data-testid="api-token-saved"
              >
                {t('apiTokens.saved')}
              </Button>
            </div>
          </div>
        ) : null}

        <FormField label={t('apiTokens.tokenName')} id="api-token-name">
          {(control) => (
            <Input
              {...control}
              data-testid="api-token-name"
              value={newTokenName}
              onChange={(e) => setNewTokenName(e.target.value)}
              placeholder={t('apiTokens.namePlaceholder')}
              maxLength={64}
              disabled={!canMint || !canWrite || minting}
            />
          )}
        </FormField>
        <div className="flex items-end gap-compact">
          <FormField label={t('apiTokens.access')} id="api-token-scope" className="flex-1">
            {(control) => (
              <Select
                {...control}
                value={newTokenScope}
                onValueChange={(value): void => setNewTokenScope(toScope(value) ?? 'viewer')}
                options={SCOPES.filter((scope) => isAdmin || scope !== 'admin').map((scope) => ({
                  value: scope,
                  label: t(`users.roles.${scope}`),
                }))}
                disabled={!canMint || !canWrite || minting}
              />
            )}
          </FormField>
          <Tooltip
            text={
              !canWrite
                ? t('apiTokens.mintNeedsOperator')
                : !canMint
                  ? t('apiTokens.mintNeedsPro')
                  : undefined
            }
          >
            <Button
              variant="primary"
              icon={<Plus className="w-4 h-4" />}
              disabled={!canMint || !canWrite || minting || newTokenName.trim().length === 0}
              loading={minting}
              onClick={() => void handleMint()}
              data-testid="api-token-create"
            >
              {t('apiTokens.createToken')}
            </Button>
          </Tooltip>
        </div>

        <p className="caption text-text-muted">{t('apiTokens.accessHint')}</p>

        {loading ? (
          <div className="text-sm text-text-muted">{t('common:status.loading')}</div>
        ) : tokens.length === 0 ? (
          <div className="text-sm text-text-muted">{t('apiTokens.none')}</div>
        ) : (
          <DataTable
            rows={tokens}
            columns={columns}
            getRowKey={(token) => token.id}
            caption={t('apiTokens.title')}
            empty={null}
            labels={labels}
            pageSize={10}
            rowActions={(token) =>
              isZeroTime(token.revokedAt) ? (
                <Tooltip text={canWrite ? undefined : t('apiTokens.revokeNeedsOperator')}>
                  <Button
                    variant="destructive"
                    size="sm"
                    icon={<Trash2 className="w-3 h-3" />}
                    disabled={!canWrite}
                    onClick={() => setRevokeTarget(token)}
                    data-testid={`api-token-revoke-${token.id}`}
                  >
                    {t('apiTokens.revoke')}
                  </Button>
                </Tooltip>
              ) : (
                <StatusPill tone="error" label={t('apiTokens.statusRevoked')} />
              )
            }
          />
        )}
      </div>
      <ConfirmDialog
        open={revokeTarget !== null}
        title={t('apiTokens.confirmRevokeTitle', { name: revokeTarget?.name ?? '' })}
        message={t('apiTokens.confirmRevoke')}
        confirmLabel={t('apiTokens.revoke')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={() => {
          if (revokeTarget) void handleRevoke(revokeTarget);
        }}
        onCancel={() => setRevokeTarget(null)}
      />
    </CollapsibleSection>
  );
}
