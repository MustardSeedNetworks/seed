/**
 * How this install gets the features of a higher edition: a restart once a
 * license that includes them is saved, the trial while it can still have it, a
 * new key once a license that included them has expired, or else a key. Only an
 * administrator can do any of these, so everyone else is told to ask one. The
 * server's refusals choose the same way (Server.upgradeHint).
 */

import { useTranslation } from 'react-i18next';
import { useLicense } from '../contexts/LicenseContext';
import { useRole } from '../contexts/RoleContext';

/** A step and what its text names. */
type Step =
  | [step: 'restartFor', values: { edition: string }]
  | [step: 'trialHint' | 'keyHint', values: { tier: string }]
  | [
      step: 'renewHint' | 'newKeyHint' | 'newerVersionHint' | 'clockHint',
      values?: Record<string, never>,
    ];

/** The text of a step, for an administrator or for someone who has to ask one. */
export function useLicenseStep(): (...step: Step) => string {
  const { t } = useTranslation('errors');
  const { isAdmin } = useRole();
  return (step, values = {}) => t(isAdmin ? `license.${step}` : `license.askAdmin.${step}`, values);
}

export function useUpgradeHint(tier: 'Starter' | 'Pro'): string {
  const step = useLicenseStep();
  const { status } = useLicense();
  const saved = status?.restartFor;
  if (saved) {
    return saved !== 'Starter' || tier === 'Starter'
      ? step('restartFor', { edition: saved })
      : step('keyHint', { tier });
  }
  if (status?.expiredTier === tier || status?.expiredTier === 'Pro') {
    return step('renewHint');
  }
  return step(status?.trialAvailable ? 'trialHint' : 'keyHint', { tier });
}
