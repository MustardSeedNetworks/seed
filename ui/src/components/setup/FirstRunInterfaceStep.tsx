/**
 * FirstRunInterfaceStep: the new administrator approves the interface Seed
 * will use (D-SEED-128). A fresh install approves nothing, so without this
 * every capture, sweep and test on the host is refused until someone finds
 * the approval elsewhere.
 *
 * The choice opens on the interface Seed already uses. Approving it asks for
 * the password again (the step-up every host action takes), so the dialog is
 * mounted here: the signed-in shell that normally hosts it is not up yet. A
 * refusal shows the server's reason and next step, which names the exact
 * command when this install cannot record approvals itself. Skipping is a
 * first-class answer, and an interface already approved, or a list that
 * cannot be read, is not asked about.
 */

import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { Network } from 'lucide-react';
import type React from 'react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { LogComponents, logger } from '../../lib/logger';
import { button, card, cn, layout, spacing } from '../../styles/theme';
import type { CategorizedInterfacesResponse } from '../../types/generated/categorized-interfaces-response';
import type { InterfaceApprovalResponse } from '../../types/generated/interface-approval-response';
import { StepUpDialog } from '../auth/StepUpDialog';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';

interface FirstRunInterfaceStepProps {
  /** Moves on, once the administrator has approved or skipped. */
  onDone: () => void;
}

export function FirstRunInterfaceStep({ onDone }: FirstRunInterfaceStepProps): React.JSX.Element {
  const { t } = useTranslation('setup');
  const [names, setNames] = useState<string[] | null>(null);
  const [chosen, setChosen] = useState('');
  const [isApproving, setIsApproving] = useState(false);
  const approveAction = useApiActionError([chosen]);

  useEffect((): (() => void) => {
    let live = true;
    api
      .get<CategorizedInterfacesResponse>('/api/v1/interfaces')
      .then((list): void => {
        if (!live) {
          return;
        }
        const all = [...list.ethernet, ...list.wifi];
        if (all.some((iface) => iface.name === list.currentInterface && iface.approved)) {
          onDone();
          return;
        }
        setNames(all.map((iface) => iface.name));
        setChosen(list.currentInterface || (all[0]?.name ?? ''));
      })
      .catch((err: unknown): void => {
        logger.warn(LogComponents.SETUP, 'Interface list unreadable; approval left for later', {
          error: err instanceof Error ? err.message : String(err),
        });
        if (live) {
          onDone();
        }
      });
    return (): void => {
      live = false;
    };
  }, [onDone]);

  const handleApprove = async (): Promise<void> => {
    setIsApproving(true);
    const result = await approveAction.run(() =>
      api.post<InterfaceApprovalResponse>('/api/v1/interfaces/approvals', { name: chosen }),
    );
    setIsApproving(false);
    if (!result.ok) {
      logger.error(LogComponents.SETUP, 'First-run interface approval failed', null, {
        code: result.error.code,
        requestId: result.error.requestId,
      });
      return;
    }
    logger.info(LogComponents.SETUP, 'First-run interface approved', { interface: chosen });
    onDone();
  };

  // Nothing until the list is read: an approved interface moves straight on,
  // and the question should not flash up first.
  if (names === null) {
    return <div className="min-h-screen bg-surface-base" />;
  }

  return (
    <div className={cn('min-h-screen bg-surface-base', layout.flex.center, 'pad')}>
      <div className="w-full max-w-md">
        <div className={cn('text-center', spacing.margin.bottom.sectionLg)}>
          <div className="w-16 h-16 mx-auto flex-center rounded-2xl bg-brand-primary text-on-brand">
            <Network className="w-8 h-8" />
          </div>
          <h1 className={cn('heading-2', spacing.margin.top.heading)}>{t('interface.title')}</h1>
          <p className={cn('body-small', spacing.margin.top.inline)}>{t('interface.subtitle')}</p>
        </div>

        <div
          data-testid="setup-interface-step"
          className={cn(card.base, card.variant.default, card.padding.lg, 'stack')}
        >
          <FormField id="setup-interface" label={t('interface.label')} hint={t('interface.help')}>
            {(control) => (
              <Select
                {...control}
                value={chosen}
                onValueChange={setChosen}
                options={names.map((name) => ({ value: name, label: name }))}
                data-testid="setup-interface-choice"
              />
            )}
          </FormField>

          <ApiActionError error={approveAction.error} data-testid="setup-interface-action-error" />

          <div className="stack-sm">
            <button
              type="button"
              data-testid="setup-interface-approve"
              disabled={chosen === '' || isApproving}
              onClick={(): void => {
                void handleApprove();
              }}
              className={cn(button.base, button.variant.primary, button.size.md, 'w-full')}
            >
              {isApproving ? t('interface.buttons.approving') : t('interface.buttons.approve')}
            </button>
            <button
              type="button"
              data-testid="setup-interface-skip"
              onClick={onDone}
              className={cn(button.base, button.variant.secondary, button.size.md, 'w-full')}
            >
              {t('interface.buttons.skip')}
            </button>
          </div>

          <p className="caption text-text-muted text-center">{t('interface.later')}</p>
        </div>
      </div>
      <StepUpDialog />
    </div>
  );
}

export default FirstRunInterfaceStep;
