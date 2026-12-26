/**
 * ConfigPush: plan a configuration change, read its diff, and apply it
 * (P-D3, ADR-0035). Pushing is off until an admin gives the device a second
 * login for it. A plan changes nothing on the device; an apply sends exactly
 * the diff that was shown. An operator reads the plans, an admin makes them.
 */

import { Alert, type AlertProps } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { StatusPill, type StatusPillProps } from '@mustardseednetworks/ui-shared/StatusPill';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import { type JSX, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiActionError, useApiActionError } from '../../components/ui/ApiActionError';
import { useRole } from '../../contexts/RoleContext';
import {
  applyConfigPush,
  disableConfigPush,
  planConfigPush,
  usePushJob,
  usePushPlan,
  usePushPlans,
} from '../../hooks/useConfigPush';
import type { JobRunState } from '../../hooks/useJobRun';
import type {
  DeviceConfigTarget,
  PushApplyOutcome,
  PushApplyResult,
  PushPlan,
  PushPlanResult,
} from '../../types/deviceConfigs';
import { DetailFacts } from '../../ui/ListDetail';
import { DiffView } from './DiffView';
import { PushLoginForm } from './PushLoginForm';
import { PushPlanForm } from './PushPlanForm';

interface ConfigPushProps {
  target: DeviceConfigTarget;
  /** Pushing was turned on or off. */
  onTargetChanged: () => void;
  /** A plan or an apply saved a fresh backup. */
  onBackedUp: () => void;
}

export function ConfigPush(props: ConfigPushProps): JSX.Element {
  const { t } = useTranslation(['pages']);
  return (
    <section data-testid="config-push" className="space-y-3">
      <div className="space-y-1">
        <h3 className="kicker">{t('deviceConfigs.push.heading')}</h3>
        <p className="text-sm text-text-secondary">{t('deviceConfigs.push.intro')}</p>
      </div>
      {props.target.platform === 'cisco-nxos' ? (
        <p data-testid="config-push-unsupported" className="text-sm text-text-secondary">
          {t('deviceConfigs.push.unsupported')}
        </p>
      ) : (
        <PushManager {...props} />
      )}
    </section>
  );
}

function PushManager({ target, onTargetChanged, onBackedUp }: ConfigPushProps): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const { isAdmin } = useRole();
  const plans = usePushPlans(target.id);
  const [open, setOpen] = useState<'login' | 'plan' | 'off' | null>(null);
  const [pickedId, setPickedId] = useState<string | null>(null);
  const action = useApiActionError([]);

  const planning = usePushJob<PushPlanResult>(target.id, (state) => {
    if (state.kind === 'finished' && state.result.planId) {
      setPickedId(state.result.planId);
    }
    onBackedUp();
  });
  const applying = usePushJob<PushApplyResult>(
    target.id,
    onBackedUp,
    t('deviceConfigs.stoppedHint'),
  );
  const busy = planning.run.kind === 'running' || applying.run.kind === 'running';

  const pushOn = Boolean(target.pushCredentialsId);
  const list = plans.data?.plans ?? [];
  const picked = list.find((plan) => plan.id === pickedId) ?? null;

  const turnOff = async (): Promise<void> => {
    setOpen(null);
    const result = await action.run(() => disableConfigPush(target.id));
    if (result.ok) {
      onTargetChanged();
    }
  };

  return (
    <>
      <PushState target={target} isAdmin={isAdmin} />
      {isAdmin ? (
        <div className="flex flex-wrap gap-2">
          {pushOn ? (
            <>
              <Button
                data-testid="config-push-plan"
                size="sm"
                disabled={busy || !target.hostKeySha256}
                onClick={(): void => setOpen('plan')}
              >
                {t('deviceConfigs.push.plan')}
              </Button>
              <Button
                data-testid="config-push-off"
                size="sm"
                disabled={busy}
                onClick={(): void => setOpen('off')}
              >
                {t('deviceConfigs.push.turnOff')}
              </Button>
            </>
          ) : (
            <Button data-testid="config-push-on" size="sm" onClick={(): void => setOpen('login')}>
              {t('deviceConfigs.push.turnOn')}
            </Button>
          )}
        </div>
      ) : null}
      <ApiActionError error={action.error} />
      <PlanningStatus run={planning.run} />
      <ApplyStatus run={applying.run} />

      {plans.error ? (
        <Alert tone="error">
          {t('deviceConfigs.push.plansFailed', { reason: plans.error.message })}
        </Alert>
      ) : pushOn || list.length > 0 ? (
        <PlanList plans={plans.data ? list : null} pickedId={pickedId} onPick={setPickedId} />
      ) : null}
      {picked ? (
        <PlanDetail
          key={picked.id}
          plan={picked}
          target={target}
          canApply={isAdmin && pushOn && !busy}
          onApply={(plan): void => void applying.start(() => applyConfigPush(plan))}
        />
      ) : null}

      {open === 'login' ? (
        <PushLoginForm
          target={target}
          onClose={(): void => setOpen(null)}
          onSaved={(): void => {
            setOpen(null);
            onTargetChanged();
          }}
        />
      ) : null}
      {open === 'plan' ? (
        <PushPlanForm
          target={target}
          onClose={(): void => setOpen(null)}
          onSubmit={(request): void => {
            setOpen(null);
            void planning.start(() => planConfigPush(request));
          }}
        />
      ) : null}
      <ConfirmDialog
        open={open === 'off'}
        title={t('deviceConfigs.push.offTitle', { name: target.name })}
        message={t('deviceConfigs.push.offMessage')}
        confirmLabel={t('deviceConfigs.push.turnOff')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={(): void => void turnOff()}
        onCancel={(): void => setOpen(null)}
      />
    </>
  );
}

function PushState({
  target,
  isAdmin,
}: {
  target: DeviceConfigTarget;
  isAdmin: boolean;
}): JSX.Element {
  const { t } = useTranslation(['pages']);
  const text = !target.pushCredentialsId
    ? isAdmin
      ? t('deviceConfigs.push.off')
      : t('deviceConfigs.push.offOperator')
    : !target.hostKeySha256
      ? t('deviceConfigs.push.needsHostKey')
      : t('deviceConfigs.push.on');
  return (
    <p data-testid="config-push-state" className="text-sm text-text-secondary">
      {text}
    </p>
  );
}

function PlanningStatus({ run }: { run: JobRunState<PushPlanResult> }): JSX.Element | null {
  const { t } = useTranslation(['pages']);
  switch (run.kind) {
    case 'idle':
      return null;
    case 'running':
      return (
        <div data-testid="config-push-plan-status">
          <Alert tone="info">{t('deviceConfigs.push.planning')}</Alert>
        </div>
      );
    case 'failed':
      return <ApiActionError data-testid="config-push-plan-status" error={run.error} />;
    case 'finished': {
      const { outcome, reason } = run.result;
      return (
        <div data-testid="config-push-plan-status">
          {outcome === 'refused' ? (
            <Alert tone="warning">{t('deviceConfigs.push.refused', { reason })}</Alert>
          ) : outcome === 'no_change' ? (
            <Alert tone="info">{t('deviceConfigs.push.noChange')}</Alert>
          ) : (
            <Alert tone="success">{t('deviceConfigs.push.ready')}</Alert>
          )}
        </div>
      );
    }
  }
}

const APPLY_TONE: Record<PushApplyOutcome, NonNullable<AlertProps['tone']>> = {
  confirmed: 'success',
  rolled_back: 'warning',
  reverting: 'warning',
  config_drifted: 'warning',
  failed: 'error',
};

function ApplyStatus({ run }: { run: JobRunState<PushApplyResult> }): JSX.Element | null {
  const { t } = useTranslation(['pages']);
  switch (run.kind) {
    case 'idle':
      return null;
    case 'running':
      return (
        <div data-testid="config-push-apply-status">
          <Alert tone="info">{t('deviceConfigs.push.applying')}</Alert>
        </div>
      );
    case 'failed':
      return <ApiActionError data-testid="config-push-apply-status" error={run.error} />;
    case 'finished': {
      const { outcome, reason } = run.result;
      return (
        <div data-testid="config-push-apply-status">
          <Alert tone={APPLY_TONE[outcome]}>
            {t(`deviceConfigs.push.applyOutcome.${outcome}`)}
            {reason ? ` ${t('deviceConfigs.push.reason', { reason })}` : null}
          </Alert>
        </div>
      );
    }
  }
}

type PlanState = 'ready' | 'expired' | 'applying' | PushApplyOutcome;

const STATE_TONE: Record<PlanState, StatusPillProps['tone']> = {
  ready: 'info',
  expired: 'unknown',
  applying: 'info',
  confirmed: 'success',
  rolled_back: 'warning',
  reverting: 'warning',
  config_drifted: 'warning',
  failed: 'error',
};

function planState(plan: PushPlan, now: number): PlanState {
  if (plan.appliedAt) {
    return plan.applyOutcome || 'applying';
  }
  return Date.parse(plan.expiresAt) <= now ? 'expired' : 'ready';
}

function PlanList({
  plans,
  pickedId,
  onPick,
}: {
  plans: PushPlan[] | null;
  pickedId: string | null;
  onPick: (id: string) => void;
}): JSX.Element {
  const { t } = useTranslation(['pages']);
  const locale = useLocale();
  const labels = useTableLabels<PushPlan>({ loading: t('deviceConfigs.push.loadingPlans') });
  const columns: DataTableColumn<PushPlan>[] = [
    {
      key: 'createdAt',
      header: t('deviceConfigs.push.columnPlanned'),
      cell: (plan) => (
        <span data-testid={`config-push-plan-${plan.id}`} className="figure text-text-primary">
          {new Date(plan.createdAt).toLocaleString(locale)}
        </span>
      ),
      sortValue: (plan) => plan.createdAt,
    },
    {
      key: 'state',
      header: t('deviceConfigs.push.columnState'),
      cell: (plan) => {
        const state = planState(plan, Date.now());
        return (
          <StatusPill tone={STATE_TONE[state]} label={t(`deviceConfigs.push.state.${state}`)} />
        );
      },
    },
    {
      key: 'change',
      header: t('deviceConfigs.labelChanges'),
      cell: (plan) => t('deviceConfigs.changeCounts', { added: plan.added, removed: plan.removed }),
    },
  ];
  return (
    <DataTable
      rows={plans ?? []}
      columns={columns}
      getRowKey={(plan) => plan.id}
      caption={t('deviceConfigs.push.plansHeading')}
      labels={labels}
      loading={plans === null}
      defaultSort={{ key: 'createdAt', direction: 'desc' }}
      pageSize={5}
      onRowClick={(plan): void => onPick(plan.id)}
      {...(pickedId === null ? {} : { selectedRowKey: pickedId })}
      empty={<EmptyState title={t('deviceConfigs.push.noPlans')} />}
    />
  );
}

/** Whether the plan can still be applied, turning false when its time is up. */
function useUnexpired(expiresAt: string): boolean {
  const [left, setLeft] = useState(() => Date.parse(expiresAt) - Date.now());
  useEffect(() => {
    if (left <= 0) {
      return;
    }
    const timer = setTimeout(() => setLeft(0), left);
    return () => clearTimeout(timer);
  }, [left]);
  return left > 0;
}

function PlanDetail({
  plan,
  target,
  canApply,
  onApply,
}: {
  plan: PushPlan;
  target: DeviceConfigTarget;
  canApply: boolean;
  onApply: (plan: PushPlan) => void;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const locale = useLocale();
  const { data, error } = usePushPlan(plan);
  const unexpired = useUnexpired(plan.expiresAt);
  const [confirming, setConfirming] = useState(false);

  if (error) {
    return (
      <Alert tone="error">{t('deviceConfigs.push.planFailed', { reason: error.message })}</Alert>
    );
  }
  if (!data) {
    return <p className="text-sm text-text-secondary">{t('common:status.loading')}</p>;
  }
  return (
    <div data-testid="config-push-detail" className="space-y-3">
      <DetailFacts
        items={[
          {
            label: t('deviceConfigs.push.labelMode'),
            prose: true,
            value: t(`deviceConfigs.push.mode.${plan.mode}`),
          },
          { label: t('deviceConfigs.push.labelBy'), prose: true, value: plan.createdBy },
          {
            label: t('deviceConfigs.push.labelExpires'),
            testId: 'config-push-expires',
            value: new Date(plan.expiresAt).toLocaleTimeString(locale),
          },
          {
            label: t('deviceConfigs.push.labelSource'),
            testId: 'config-push-source',
            prose: true,
            value: t(`deviceConfigs.push.source.${plan.diffSource}`),
          },
        ]}
      />
      <DiffView unified={data.diff ?? ''} />
      {plan.appliedAt || !canApply ? null : (
        <Button
          data-testid="config-push-apply"
          variant="primary"
          size="sm"
          disabled={!unexpired}
          onClick={(): void => setConfirming(true)}
        >
          {t('deviceConfigs.push.apply')}
        </Button>
      )}
      {plan.appliedAt || unexpired ? null : (
        <p data-testid="config-push-expired" className="text-sm text-text-secondary">
          {t('deviceConfigs.push.expired')}
        </p>
      )}
      <ConfirmDialog
        open={confirming}
        title={t('deviceConfigs.push.applyTitle', { name: target.name })}
        message={t('deviceConfigs.push.applyMessage')}
        confirmLabel={t('deviceConfigs.push.apply')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={(): void => {
          setConfirming(false);
          onApply(plan);
        }}
        onCancel={(): void => setConfirming(false)}
      />
    </div>
  );
}
