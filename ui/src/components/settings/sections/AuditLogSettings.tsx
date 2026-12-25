/**
 * The audit log (D-SEED-166): who changed a setting, an account, a token or
 * the licence, when, from where, and the masked values on both sides. Read
 * only, and mounted for administrators, as GET /audit is.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { useInfiniteQuery } from '@tanstack/react-query';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api/client';
import type { SettingsTranslations } from '../../../i18n/types';
import type {
  AuditEntryResponse,
  AuditTrailResponse,
} from '../../../types/generated/audit-trail-response';
import { ApiActionError } from '../../ui/ApiActionError';
import { ScrollText } from '../../ui/Icons';

export function AuditLogSettings(): React.ReactElement {
  const { t } = useTranslation(['settings', 'common']);
  const [open, setOpen] = useState(false);
  const { data, error, isLoading, isFetchingNextPage, hasNextPage, fetchNextPage, refetch } =
    useInfiniteQuery({
      queryKey: ['audit'],
      queryFn: ({ pageParam }) =>
        api.get<AuditTrailResponse>(
          pageParam ? `/api/v1/audit?before=${pageParam}` : '/api/v1/audit',
        ),
      initialPageParam: 0,
      getNextPageParam: (last) => last.nextBefore,
      enabled: open,
      // Other settings on this page write to the log, so reopening re-reads it.
      staleTime: 0,
    });
  const entries = data?.pages.flatMap((page) => page.entries);

  return (
    <CollapsibleSection
      title={
        <div className="inline-flex items-center gap-compact">
          <ScrollText className="w-4 h-4" />
          <span>{t('auditLog.title')}</span>
        </div>
      }
      open={open}
      onOpenChange={setOpen}
      data-testid="audit-log"
    >
      <div className="stack-sm">
        <p className="text-sm text-text-secondary">{t('auditLog.description')}</p>
        <ApiActionError
          error={error ? toApiError(error) : null}
          onRetry={() => void refetch()}
          data-testid="audit-log-error"
        />
        {isLoading ? (
          <div className="text-sm text-text-muted">{t('common:status.loading')}</div>
        ) : null}
        {entries?.length === 0 ? (
          <div className="text-sm text-text-muted">{t('auditLog.none')}</div>
        ) : null}
        {entries && entries.length > 0 ? (
          // A list, not a DataTable: action names are too wide for a table's
          // columns in the drawer, and scrolled out of sight.
          <ul className="divide-y divide-hairline" data-testid="audit-log-entries">
            {entries.map((entry) => (
              <li key={entry.id}>
                <AuditEntry entry={entry} />
              </li>
            ))}
          </ul>
        ) : null}
        {hasNextPage ? (
          <Button
            variant="secondary"
            size="sm"
            loading={isFetchingNextPage}
            onClick={() => void fetchNextPage()}
            data-testid="audit-log-older"
          >
            {t('auditLog.older')}
          </Button>
        ) : null}
      </div>
    </CollapsibleSection>
  );
}

type AuditLogTexts = SettingsTranslations['auditLog'];

// The API's tests require a name in each language for every credential.
interface CredentialChange {
  field: keyof AuditLogTexts['credentialName'];
  of?: string;
  change: keyof AuditLogTexts['credentialChange'];
}

/**
 * Takes the credentials that changed out of the values after a change. Their
 * values are not in the log, so without this line the two sides look the same.
 */
function splitAfter(after: unknown): { changes: CredentialChange[]; after: unknown } {
  if (typeof after !== 'object' || after === null || !('credentialChanges' in after)) {
    return { changes: [], after };
  }
  const { credentialChanges, ...rest } = after;
  return {
    changes: Array.isArray(credentialChanges) ? credentialChanges : [],
    after: Object.keys(rest).length > 0 ? rest : undefined,
  };
}

function AuditEntry({ entry }: { entry: AuditEntryResponse }): React.ReactElement {
  const { t } = useTranslation('settings');
  const locale = useLocale();
  const { changes, after } = splitAfter(entry.after);
  const resource = [entry.resourceType, entry.resourceId].filter(Boolean).join(' / ');
  return (
    <details className="py-2" data-testid="audit-log-entry">
      <summary className="cursor-pointer">
        <span className="font-mono text-xs break-all">{entry.action}</span>
        <span className="block text-xs text-text-muted">
          {t('auditLog.byAt', {
            user: entry.user || t('auditLog.noUser'),
            time: new Date(entry.timestamp).toLocaleString(locale),
          })}
        </span>
      </summary>
      <dl className="stack-xs pt-2 text-xs">
        <Detail label={t('auditLog.resource')} value={resource} />
        <Detail label={t('auditLog.address')} value={entry.ipAddress} />
        <Detail label={t('auditLog.client')} value={entry.userAgent} />
        <CredentialChanges changes={changes} />
        <Values label={t('auditLog.before')} value={entry.before} />
        <Values label={t('auditLog.after')} value={after} />
      </dl>
    </details>
  );
}

function CredentialChanges({
  changes,
}: {
  changes: CredentialChange[];
}): React.ReactElement | null {
  const { t } = useTranslation('settings');
  // Two checks can have one name, and their lines are then the same.
  const lines = new Set(
    changes.map(({ field, of, change }) => {
      const name = t(`auditLog.credentialName.${field}`);
      return t(`auditLog.credentialChange.${change}`, {
        name: of ? t('auditLog.credentialOf', { name, of }) : name,
      });
    }),
  );
  return lines.size === 0 ? null : (
    <div data-testid="audit-log-credentials">
      <dt className="text-text-muted">{t('auditLog.credentials')}</dt>
      {[...lines].map((line) => (
        <dd key={line} className="break-all">
          {line}
        </dd>
      ))}
    </div>
  );
}

function Detail({ label, value }: { label: string; value?: string }): React.ReactElement | null {
  return value ? (
    <div>
      <dt className="text-text-muted">{label}</dt>
      <dd className="break-all">{value}</dd>
    </div>
  ) : null;
}

function Values({ label, value }: { label: string; value: unknown }): React.ReactElement | null {
  return value === undefined ? null : (
    <div>
      <dt className="text-text-muted">{label}</dt>
      <dd>
        <pre className="whitespace-pre-wrap break-all font-mono">
          {JSON.stringify(value, null, 2)}
        </pre>
      </dd>
    </div>
  );
}
