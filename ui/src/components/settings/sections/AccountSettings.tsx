/**
 * Settings > Account: the signed-in user's password, passkeys, authenticator
 * app and sign-out, on the shared screen (auth-ui `account`). An account
 * single sign-on created has none of them here: its identity provider manages
 * how it signs in, and the server refuses to add a factor to it.
 */

import { AccountSecurity } from '@mustardseednetworks/auth-ui/account';
import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { useAuthGate } from '@mustardseednetworks/auth-ui/signin';
import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { UserRound } from 'lucide-react';
import { type JSX, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { fetchStepUpMethod, type StepUpMethod } from '../../../api/stepUp';
import { useRole } from '../../../contexts/RoleContext';
import { createAccountAdapter } from '../../auth/accountAdapter';
import { SettingsSectionHeader } from '../SettingsSectionHeader';

interface AccountSettingsProps {
  /** Follows a password change that revoked the user's API tokens. */
  onTokensRevoked: () => void;
}

function LocalAccount({ onTokensRevoked }: AccountSettingsProps): JSX.Element {
  const { t } = useTranslation(['security', 'recovery']);
  const { recheck } = useAuthGate();
  // The daemon lists API tokens to operators and administrators only.
  const { canWrite } = useRole();
  const adapter = useMemo(
    () => createAccountAdapter(t, canWrite ? onTokensRevoked : undefined),
    [t, canWrite, onTokensRevoked],
  );
  return <AccountSecurity adapter={adapter} onSignedOut={recheck} embedded />;
}

export function AccountSettings({ onTokensRevoked }: AccountSettingsProps): JSX.Element {
  const { t } = useTranslation('security');
  const [method, setMethod] = useState<StepUpMethod>();
  const [failure, setFailure] = useState<string>();

  useEffect(() => {
    let live = true;
    fetchStepUpMethod().then(
      (answer) => live && setMethod(answer),
      (err: unknown) => live && setFailure(toApiError(err).message),
    );
    return () => {
      live = false;
    };
  }, []);

  return (
    <CollapsibleSection
      title={
        <SettingsSectionHeader icon={UserRound} namespace="security" titleKey="account.title" />
      }
      defaultOpen
      data-testid="account-settings-section"
    >
      {failure === undefined ? null : (
        <Alert tone="error" data-testid="account-unavailable">
          {failure}
        </Alert>
      )}
      {method?.method === 'password' ? <LocalAccount onTokensRevoked={onTokensRevoked} /> : null}
      {method?.method === 'sso' ? (
        <p className="text-sm text-text-secondary" data-testid="account-managed">
          {method.provider === ''
            ? t('account.managedUnnamed')
            : t('account.managed', { provider: method.provider })}
        </p>
      ) : null}
    </CollapsibleSection>
  );
}
