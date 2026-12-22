/**
 * The signed-in user's account on the Security page: password, passkeys,
 * authenticator app and sign-out, on the shared screen (auth-ui `account`).
 */

import { AccountSecurity } from '@mustardseednetworks/auth-ui/account';
import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import { useAuthGate } from '@mustardseednetworks/auth-ui/signin';
import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { type JSX, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { fetchStepUpMethod, type StepUpMethod } from '../../api/stepUp';
import { createAccountAdapter } from './accountAdapter';

export function AccountSecurityCard(): JSX.Element | null {
  const { t } = useTranslation(['security', 'recovery']);
  const { recheck } = useAuthGate();
  const [method, setMethod] = useState<StepUpMethod['method']>();
  const [failure, setFailure] = useState<string>();

  useEffect(() => {
    let live = true;
    fetchStepUpMethod().then(
      (answer) => live && setMethod(answer.method),
      (err: unknown) => live && setFailure(toApiError(err).message),
    );
    return () => {
      live = false;
    };
  }, []);

  const adapter = useMemo(
    () => (method === undefined ? undefined : createAccountAdapter(t, method)),
    [t, method],
  );
  if (failure !== undefined) {
    return (
      <Alert tone="error" data-testid="account-unavailable">
        {failure}
      </Alert>
    );
  }
  return adapter === undefined ? null : <AccountSecurity adapter={adapter} onSignedOut={recheck} />;
}
