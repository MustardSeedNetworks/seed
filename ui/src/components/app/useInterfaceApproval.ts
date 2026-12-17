/**
 * Seed sends and captures only on host interfaces an administrator approved
 * (ADR 0036). An administrator choosing one that is not approved approves it
 * there: the API client asks for the password (the step-up), the approval is
 * recorded, and the interface list is read again so the label goes. Anyone
 * else may still choose it; the actions that need approval then say so.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { api } from '../../api/client';
import { useRole } from '../../contexts/RoleContext';
import type { InterfaceInfo } from '../../types/generated/categorized-interfaces-response';
import type { InterfaceApprovalResponse } from '../../types/generated/interface-approval-response';
import { useApiActionError } from '../ui/ApiActionError';

interface InterfaceApprovalArgs {
  interfaces: InterfaceInfo[];
  refreshInterfaces: () => Promise<void>;
}

export interface InterfaceApproval {
  /** Resolves false when the choice should stop: the approval failed or was cancelled. */
  approve: (name: string) => Promise<boolean>;
  error: ActionErrorValue | null;
}

export function useInterfaceApproval({
  interfaces,
  refreshInterfaces,
}: InterfaceApprovalArgs): InterfaceApproval {
  const { isAdmin } = useRole();
  const action = useApiActionError([]);

  const approve = async (name: string): Promise<boolean> => {
    // A refusal belongs to the choice that caused it: the next choice clears
    // it, so it never hides what that choice's own switch reports.
    action.clear();
    const needsApproval = interfaces.some((iface) => iface.name === name && !iface.approved);
    if (!(needsApproval && isAdmin)) {
      return true;
    }
    const result = await action.run(() =>
      api.post<InterfaceApprovalResponse>('/api/v1/interfaces/approvals', { name }),
    );
    if (!result.ok) {
      return false;
    }
    await refreshInterfaces();
    return true;
  };

  return { approve, error: action.error };
}
