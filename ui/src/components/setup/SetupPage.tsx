/**
 * First-run setup: the shared wizard from auth-ui, with Seed's copy, test IDs
 * and capabilities. Account, then the update choice, whose submit claims the
 * install with that choice, then (signed in) the second factor, the approval
 * of the interface Seed uses, the SNMP community, and the EoX feed and vendor API questions.
 *
 * Shown while setup is pending, before the sign-in gate; the app keeps it
 * mounted until onComplete, so the session the claim opens does not end it.
 */

import { takeSetupCode } from '@mustardseednetworks/auth-ui/firstrun';
import {
  type SetupAdapter,
  type SetupCopy,
  type SetupTestIds,
  SetupWizard,
} from '@mustardseednetworks/auth-ui/setup';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { Activity } from 'lucide-react';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { LoginOutcome } from '../../hooks/useAuth';
import { cn, layout, spacing } from '../../styles/theme';
import { SetupEoxStep } from './SetupEoxStep';
import { SetupIntegrationsStep } from './SetupIntegrationsStep';
import { SetupSnmpStep } from './SetupSnmpStep';
import { claimSetup, fetchSetupStatus } from './setupApi';
import {
  createPasskeyCapability,
  createTotpCapability,
  interfaceReadiness,
} from './setupCapabilities';

// Read once, when the setup chunk loads: it clears the code from the address
// bar and history, so a second read finds nothing.
const linkCode = takeSetupCode(window.location, window.history);

export const SETUP_TEST_IDS: SetupTestIds = {
  wizard: 'setup-wizard',
  progress: 'setup-progress',
  loading: 'setup-loading',
  statusError: 'setup-status-error',
  retry: 'setup-retry',
  stepHeading: 'setup-step-heading',
  codeInput: 'setup-token',
  codeStep: 'setup-code-step',
  codeStepCopy: 'setup-code-step-copy',
  usernameInput: 'setup-username',
  passwordInput: 'setup-password',
  accountContinue: 'setup-account-continue',
  updatesOn: 'setup-updates-on',
  updatesOff: 'setup-updates-off',
  updatesBack: 'setup-updates-back',
  updatesSubmit: 'setup-submit',
  stepError: 'setup-step-error',
  totpStart: 'setup-totp-start',
  passkeyStart: 'setup-passkey-start',
  secureSkip: 'setup-secure-skip',
  totpSecret: 'setup-totp-secret',
  totpCodeInput: 'setup-totp-code',
  totpConfirm: 'setup-totp-confirm',
  secureContinue: 'setup-secure-continue',
  readinessItem: 'setup-readiness-item',
  readinessApprove: 'setup-readiness-approve',
  readinessPassword: 'setup-readiness-password',
  readinessApproveSubmit: 'setup-readiness-approve-submit',
  readinessRecheck: 'setup-readiness-recheck',
  readinessContinue: 'setup-readiness-continue',
  productStep: 'setup-product-step',
};

function useSetupCopy(): SetupCopy {
  const { t } = useTranslation('setup');
  const locale = useLocale();
  return {
    progress: t('wizard.progress'),
    stepOf: (step, total) => t('wizard.stepOf', { step, total }),
    loading: t('wizard.loading'),
    continue: t('wizard.continue'),
    back: t('wizard.back'),
    retry: t('wizard.retry'),
    statusErrorTitle: t('wizard.statusErrorTitle'),
    rateLimited: (seconds) =>
      seconds === undefined ? t('wizard.rateLimitedNoWait') : t('wizard.rateLimited', { seconds }),
    account: {
      title: t('account.title'),
      intro: t('account.intro'),
      code: t('account.code'),
      codeStep: {
        posix: t('account.codeStepPosix'),
        'powershell-admin': t('account.codeStepPowershell'),
      },
      copy: t('account.copy'),
      copied: t('account.copied'),
      codeFromLink: t('account.codeFromLink'),
      expires: (at) => t('account.expires', { time: at.toLocaleTimeString(locale) }),
      username: t('account.username'),
      password: t('account.password'),
      passwordHint: t('account.passwordHint'),
      required: t('account.required'),
    },
    updates: {
      title: t('updates.title'),
      label: t('updates.label'),
      on: t('updates.on'),
      onDescription: t('updates.onDescription'),
      off: t('updates.off'),
      offDescription: t('updates.offDescription'),
      submit: t('updates.submit'),
    },
    secure: {
      title: t('secure.title'),
      intro: t('secure.intro'),
      totp: t('secure.totp'),
      passkey: t('secure.passkey'),
      skip: t('secure.skip'),
      totpSecret: t('secure.totpSecret'),
      totpCode: t('secure.totpCode'),
      totpConfirm: t('secure.totpConfirm'),
      totpDone: t('secure.totpDone'),
      passkeyDone: t('secure.passkeyDone'),
      passkeyRecovers: t('secure.passkeyRecovers'),
      passkeyUnsupported: t('secure.passkeyUnsupported'),
      passkeyCancelled: t('secure.passkeyCancelled'),
    },
    readiness: {
      title: t('readiness.title'),
      intro: t('readiness.intro'),
      allReady: t('readiness.allReady'),
      pending: t('readiness.pending'),
      state: {
        ready: t('readiness.stateReady'),
        missing: t('readiness.stateMissing'),
        approve: t('readiness.stateApprove'),
        consent: t('readiness.stateConsent'),
      },
      installer: t('readiness.installer'),
      approve: t('readiness.approve'),
      approvePassword: t('readiness.approvePassword'),
      approveSubmit: t('readiness.approveSubmit'),
      consentOn: (os) => t('readiness.consentOn', { os }),
      openSettings: t('readiness.openSettings'),
      recheck: t('readiness.recheck'),
    },
  };
}

interface SetupPageProps {
  /** Signs in with the account the claim created. */
  onLogin: (username: string, password: string) => Promise<LoginOutcome>;
  /** Setup is over: finished, already done, or claimed without a session. */
  onDone: () => void;
}

export function SetupPage({ onLogin, onDone }: SetupPageProps): React.JSX.Element {
  const { t } = useTranslation('setup');
  const copy = useSetupCopy();
  // The enrolment keeps the QR image begin returned, so it outlives renders.
  const [totp] = useState(createTotpCapability);

  const adapter: SetupAdapter = {
    status: fetchSetupStatus,
    complete: (request, signal) => claimSetup(request, signal, onLogin),
    totp,
    passkey: createPasskeyCapability(t('secure.passkeyDefaultName')),
    readiness: interfaceReadiness({
      title: (name) => t('readiness.interfaceTitle', { name }),
      detail: t('readiness.interfaceDetail'),
    }),
    productSteps: [
      {
        id: 'snmp',
        title: t('snmp.title'),
        render: (next) => <SetupSnmpStep onDone={next} />,
      },
      {
        id: 'eox',
        title: t('eox.title'),
        render: (next) => <SetupEoxStep onDone={next} />,
      },
      {
        id: 'integrations',
        title: t('integrations.title'),
        render: (next) => <SetupIntegrationsStep onDone={next} />,
      },
    ],
    onAlreadySetUp: onDone,
    onComplete: onDone,
    copy,
    testIds: SETUP_TEST_IDS,
  };

  return (
    <div className={cn('min-h-screen bg-surface-base', layout.flex.center, 'pad')}>
      <div className="w-full max-w-xl">
        <div className={cn('text-center', spacing.margin.bottom.sectionLg)}>
          <div className="w-16 h-16 mx-auto flex-center rounded-2xl bg-brand-primary text-on-brand">
            <Activity className="w-8 h-8" />
          </div>
          <h1 className={cn('heading-2', spacing.margin.top.heading)}>{t('welcome.title')}</h1>
          <p className={cn('body-small', spacing.margin.top.inline)}>{t('welcome.subtitle')}</p>
        </div>
        <SetupWizard adapter={adapter} code={linkCode} />
      </div>
    </div>
  );
}
