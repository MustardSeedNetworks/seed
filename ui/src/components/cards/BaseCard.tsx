import { Card, type CardStatus, CardValue } from '@mustardseednetworks/ui-shared/Card';
import { Skeleton } from '@mustardseednetworks/ui-shared/Skeleton';
import type { JSX, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { cn, layout, spacing } from '../../styles/theme';

interface BaseCardProps<T> {
  title: string;
  subtitle?: string;
  icon?: ReactNode;
  data: T | null;
  loading?: boolean;
  error?: string | null;
  getStatus: (data: T) => CardStatus;
  children: (data: T) => ReactNode;
  loadingContent?: ReactNode;
  emptyMessage?: string;
  className?: string;
  onClick?: () => void;
}

/**
 * BaseCard provides a consistent wrapper for data-driven cards with:
 * - Loading state handling (skeleton or custom loading content)
 * - Error state display
 * - Empty/no-data state
 * - Status derivation from data
 *
 * Usage:
 * ```tsx
 * <BaseCard
 *   title="My Card"
 *   data={myData}
 *   loading={isLoading}
 *   getStatus={(data) => data.isHealthy ? 'success' : 'error'}
 * >
 *   {(data) => (
 *     <>
 *       <CardValue value={data.value} />
 *       <CardRow label="Label" value={data.info} />
 *     </>
 *   )}
 * </BaseCard>
 * ```
 */
export function BaseCard<T>({
  title,
  subtitle,
  icon,
  data,
  loading = false,
  error = null,
  getStatus,
  children,
  loadingContent,
  emptyMessage,
  className,
  onClick,
}: BaseCardProps<T>): JSX.Element {
  const { t } = useTranslation('common');
  const labelFor = useCardStatusLabel();
  const resolvedEmptyMessage = emptyMessage ?? t('status.noDataAvailable');

  // Loading state
  if (loading) {
    return (
      <Card
        title={title}
        subtitle={subtitle}
        icon={icon}
        status="loading"
        statusLabel={labelFor('loading')}
        className={className}
        liveRegion
        data-testid="card"
      >
        {loadingContent || <DefaultLoadingSkeleton />}
      </Card>
    );
  }

  // Error state
  if (error) {
    return (
      <Card
        title={title}
        subtitle={subtitle}
        icon={icon}
        status="error"
        statusLabel={labelFor('error')}
        className={className}
        liveRegion
        data-testid="card"
      >
        <CardValue value={t('status.error')} size="md" status="error" />
        <p className={cn('caption text-status-error', spacing.margin.top.tight)}>{error}</p>
      </Card>
    );
  }

  // No data state
  if (!data) {
    return (
      <Card
        title={title}
        subtitle={subtitle}
        icon={icon}
        status="unknown"
        statusLabel={labelFor('unknown')}
        className={className}
        liveRegion
        data-testid="card"
      >
        <CardValue value={resolvedEmptyMessage} size="md" />
      </Card>
    );
  }

  // Normal state with data (fixes #674: enable live region for dynamic updates)
  const status = getStatus(data);

  return (
    <Card
      title={title}
      subtitle={subtitle}
      icon={icon}
      status={status}
      statusLabel={labelFor(status)}
      className={className}
      onClick={onClick}
      liveRegion
      data-testid="card"
    >
      {children(data)}
    </Card>
  );
}

/**
 * Default skeleton for loading state.
 * Cards can override with custom loadingContent prop.
 */
function DefaultLoadingSkeleton(): JSX.Element {
  return (
    <>
      <Skeleton className={cn('h-8 w-32', spacing.margin.bottom.heading)} />
      <div className={cn(spacing.stack.sm, spacing.margin.top.content)}>
        <div className={layout.flex.between}>
          <Skeleton className="h-3 w-16" />
          <Skeleton className="h-3 w-20" />
        </div>
        <div className={layout.flex.between}>
          <Skeleton className="h-3 w-12" />
          <Skeleton className="h-3 w-16" />
        </div>
        <div className={layout.flex.between}>
          <Skeleton className="h-3 w-20" />
          <Skeleton className="h-3 w-12" />
        </div>
      </div>
    </>
  );
}

/**
 * Simpler BaseCard variant for cards that just need loading/error handling
 * without the render prop pattern.
 */
interface SimpleBaseCardProps {
  title: string;
  subtitle?: string;
  icon?: ReactNode;
  status: CardStatus;
  loading?: boolean;
  error?: string | null;
  children: ReactNode;
  loadingContent?: ReactNode;
  className?: string;
  onClick?: () => void;
}

/**
 * Simplified card wrapper for basic display without data loading logic.
 */
export function SimpleBaseCard({
  title,
  subtitle,
  icon,
  status,
  loading = false,
  error = null,
  children,
  loadingContent,
  className,
  onClick,
}: SimpleBaseCardProps): JSX.Element {
  const { t } = useTranslation('common');
  const labelFor = useCardStatusLabel();

  // Loading state (fixes #674: enable live region for dynamic updates)
  if (loading) {
    return (
      <Card
        title={title}
        subtitle={subtitle}
        icon={icon}
        status="loading"
        statusLabel={labelFor('loading')}
        className={className}
        liveRegion
        data-testid="card"
      >
        {loadingContent || <DefaultLoadingSkeleton />}
      </Card>
    );
  }

  // Error state (fixes #674: enable live region for dynamic updates)
  if (error) {
    return (
      <Card
        title={title}
        subtitle={subtitle}
        icon={icon}
        status="error"
        statusLabel={labelFor('error')}
        className={className}
        liveRegion
        data-testid="card"
      >
        <CardValue value={t('status.error')} size="md" status="error" />
        <p className={cn('caption text-status-error', spacing.margin.top.tight)}>{error}</p>
      </Card>
    );
  }

  return (
    <Card
      title={title}
      subtitle={subtitle}
      icon={icon}
      status={status}
      statusLabel={labelFor(status)}
      className={className}
      onClick={onClick}
      liveRegion
      data-testid="card"
    >
      {children}
    </Card>
  );
}
