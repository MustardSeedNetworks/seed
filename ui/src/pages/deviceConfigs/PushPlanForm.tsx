/** PushPlanForm: the change to plan, and whether it adds to the configuration or replaces it. */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { RadioGroup } from '@mustardseednetworks/ui-shared/RadioGroup';
import { Textarea } from '@mustardseednetworks/ui-shared/Textarea';
import { type FormEvent, type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { DeviceConfigTarget, PushMode, PushPlanRequest } from '../../types/deviceConfigs';

export function PushPlanForm({
  target,
  onClose,
  onSubmit,
}: {
  target: DeviceConfigTarget;
  onClose: () => void;
  onSubmit: (request: PushPlanRequest) => void;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const [mode, setMode] = useState<PushMode>('merge');
  const [candidate, setCandidate] = useState('');

  const submit = (e: FormEvent): void => {
    e.preventDefault();
    onSubmit({ targetId: target.id, mode, candidate });
  };

  return (
    <Modal
      open
      onClose={onClose}
      closeLabel={t('common:buttons.close')}
      title={t('deviceConfigs.push.planTitle', { name: target.name })}
      size="lg"
      // A stray click outside would throw away a pasted configuration.
      closeOnBackdrop={false}
      footer={
        <>
          <Button onClick={onClose}>{t('common:buttons.cancel')}</Button>
          <Button
            type="submit"
            form="config-push-plan-form"
            variant="primary"
            disabled={!candidate.trim()}
            data-testid="config-push-plan-submit"
          >
            {t('deviceConfigs.push.planSubmit')}
          </Button>
        </>
      }
    >
      <form id="config-push-plan-form" className="space-y-4" onSubmit={submit}>
        <p className="text-sm text-text-secondary">{t('deviceConfigs.push.planHint')}</p>
        <RadioGroup
          name="config-push-mode"
          label={t('deviceConfigs.push.labelMode')}
          value={mode}
          onValueChange={(value): void => setMode(value as PushMode)}
          options={[
            {
              value: 'merge',
              label: t('deviceConfigs.push.mode.merge'),
              description: t('deviceConfigs.push.modeMergeHint'),
            },
            {
              value: 'replace',
              label: t('deviceConfigs.push.mode.replace'),
              description: t('deviceConfigs.push.modeReplaceHint'),
            },
          ]}
        />
        <FormField
          size="lg"
          required
          label={t('deviceConfigs.push.labelCandidate')}
          hint={
            target.platform === 'netconf'
              ? t('deviceConfigs.push.candidateHintXml')
              : t('deviceConfigs.push.candidateHint')
          }
        >
          {(control) => (
            <Textarea
              {...control}
              rows={12}
              value={candidate}
              onChange={(e): void => setCandidate(e.target.value)}
              spellCheck={false}
              className="font-mono text-xs"
              data-testid="config-push-candidate"
            />
          )}
        </FormField>
      </form>
    </Modal>
  );
}
