/**
 * Seed's signed-in capabilities for the shared first-run wizard: the
 * authenticator app and passkey enrolment the Security page uses, and host
 * readiness, which for Seed is the approval of the interface it runs on
 * (D-SEED-128). A fresh install approves nothing, so without it every
 * capture, sweep and test on the host is refused until someone finds the
 * approval elsewhere.
 */

import type {
  PasskeyCapability,
  ReadinessCapability,
  TotpCapability,
} from '@mustardseednetworks/auth-ui/setup';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { api, STEP_UP_HEADER } from '../../api';
import { requestStepUp } from '../../api/stepUp';
import { LogComponents, logger } from '../../lib/logger';
import { beginPasskeyRegistration, finishPasskeyRegistration } from '../../lib/webauthn';
import type { CategorizedInterfacesResponse } from '../../types/generated/categorized-interfaces-response';
import type { TOTPSetupResponse } from '../../types/generated/totp-setup-response';

const INTERFACES_PATH = '/api/v1/interfaces';
/** The approval route the readiness item names; it takes the password step-up. */
export const INTERFACE_APPROVAL_ROUTE = '/api/v1/interfaces/approvals';

function TotpQr({ png }: { png: string }): JSX.Element {
  const { t } = useTranslation('setup');
  return (
    <img
      src={`data:image/png;base64,${png}`}
      alt={t('secure.qrAlt')}
      width={200}
      height={200}
      className="self-start"
      data-testid="setup-totp-qr"
    />
  );
}

/**
 * The authenticator-app enrolment. The daemon renders the QR code itself, so
 * the image begin returned is kept for the URI it encodes.
 */
export function createTotpCapability(): TotpCapability {
  const qrByUri = new Map<string, string>();
  return {
    // Enrolment needs a step-up: the wizard hands begin the password it just
    // claimed with, traded here for the grant.
    async begin(password, signal) {
      const grant = await requestStepUp(password);
      const setup = await api.post<TOTPSetupResponse>(
        '/api/v1/auth/totp/setup',
        {},
        { signal, headers: { [STEP_UP_HEADER]: grant.token } },
      );
      qrByUri.set(setup.provisioningUri, setup.qrCodePngBase64);
      return { secret: setup.secret, uri: setup.provisioningUri };
    },
    async confirm(code, signal) {
      await api.post<unknown>('/api/v1/auth/totp/verify', { code }, { signal });
    },
    renderQr(uri) {
      const png = qrByUri.get(uri);
      return png === undefined ? null : <TotpQr png={png} />;
    },
  };
}

/** Passkey enrolment; the wizard asks no name, so the passkey gets defaultName. */
export function createPasskeyCapability(defaultName: string): PasskeyCapability {
  return {
    async begin(password, signal) {
      const grant = await requestStepUp(password);
      return beginPasskeyRegistration(signal, { [STEP_UP_HEADER]: grant.token });
    },
    finish: (credential, signal) => finishPasskeyRegistration(credential, defaultName, signal),
  };
}

/** The interface Seed runs on, or the first it has when it has not chosen one. */
function interfaceToApprove(list: CategorizedInterfacesResponse): string | undefined {
  return list.currentInterface || [...list.ethernet, ...list.wifi][0]?.name;
}

interface InterfaceReadinessCopy {
  title: (name: string) => string;
  detail: string;
}

/**
 * One readiness item: the interface Seed uses now, ready once approved; with
 * no interface at all there is nothing to approve and the host is not ready.
 * Approving rereads the list, so the approval names the interface Seed uses
 * at that moment, then trades the password for a step-up grant and posts it
 * with the approval. Neither request is retried.
 */
export function interfaceReadiness(copy: InterfaceReadinessCopy): ReadinessCapability {
  return {
    async load(signal) {
      const list = await api.get<CategorizedInterfacesResponse>(INTERFACES_PATH, { signal });
      const name = interfaceToApprove(list);
      if (name === undefined) {
        return { ready: false, items: [] };
      }
      const approved = [...list.ethernet, ...list.wifi].some(
        (iface) => iface.name === name && iface.approved,
      );
      return {
        ready: approved,
        items: [
          approved
            ? { id: 'interface', state: 'ready', title: copy.title(name), detail: copy.detail }
            : {
                id: 'interface',
                state: 'approve',
                title: copy.title(name),
                detail: copy.detail,
                action: { route: INTERFACE_APPROVAL_ROUTE },
              },
        ],
      };
    },
    async approve(target, password, signal) {
      // Seed's readiness items name a route; it serves no procedures.
      if (target.route === undefined) {
        throw new Error(`Seed has no procedure ${target.procedure} to approve.`);
      }
      const name = interfaceToApprove(
        await api.get<CategorizedInterfacesResponse>(INTERFACES_PATH, { signal }),
      );
      const grant = await requestStepUp(password);
      await api.post<unknown>(
        target.route,
        { name },
        { signal, headers: { [STEP_UP_HEADER]: grant.token } },
      );
      logger.info(LogComponents.SETUP, 'First-run interface approved', { interface: name });
    },
  };
}
