/**
 * Which interface the page shows, and the ways to change it. The daemon keeps
 * the choice; the page follows what it says it uses.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { api } from '../api';
import { useApiActionError } from '../components/ui/ApiActionError';
import { interfaceSelectionKey, useInterfaceSelection } from '../hooks/useInterfaceSelection';
import type { InterfaceMode, InterfaceState } from '../hooks/useInterfaceState';
import { LogComponents, logger } from '../lib/logger';
import type { InterfaceInfo } from '../types/generated/categorized-interfaces-response';
import type { InterfaceSelectionResponse } from '../types/generated/interface-selection-response';
import type { SetInterfaceRequest } from '../types/generated/set-interface-request';
import type { SetInterfaceResponse } from '../types/generated/set-interface-response';
import { findBestInterface } from './appInterfaceHelpers';

interface InterfaceSwitchArgs {
  isAuthenticated: boolean;
  interfaces: InterfaceInfo[];
  state: InterfaceState;
  /** What is read again on another interface. Each handles its own failure. */
  refresh: (() => Promise<void>)[];
}

export interface InterfaceSwitch {
  selection: InterfaceSelectionResponse | undefined;
  changeInterface: (name: string) => Promise<void>;
  selectAutomatically: () => Promise<void>;
  switchToInterfaceType: (type: InterfaceMode) => Promise<void>;
  warning: ActionErrorValue | null;
  error: ActionErrorValue | null;
}

export function useInterfaceSwitch({
  isAuthenticated,
  interfaces,
  state,
  refresh,
}: InterfaceSwitchArgs): InterfaceSwitch {
  const { data: selection } = useInterfaceSelection(isAuthenticated);
  const queryClient = useQueryClient();
  const [warning, setWarning] = useState<ActionErrorValue | null>(null);
  const action = useApiActionError([state.currentInterface]);

  const shownRef = useRef('');
  const show = (name: string, isWireless: boolean, read = true): void => {
    const wifi = isWireless || interfaces.some((i) => i.name === name && i.type === 'wifi');
    (wifi ? state.setWifiInterfaceState : state.setEthernetInterfaceState)(name);
    state.setActiveMode(wifi ? 'wifi' : 'ethernet');
    shownRef.current = name;
    if (!read || state.currentInterfaceRef.current === name) {
      return;
    }
    // Update ref immediately so fetch functions use the new interface (#754)
    // React state updates are async, but fetch functions read from ref synchronously
    state.currentInterfaceRef.current = name;
    for (const again of refresh) {
      again().catch((): void => {
        /* handled */
      });
    }
  };

  // Each answer counts once. After a change the last one is from before it, and
  // acting on that again would show the old interface.
  const handledRef = useRef<InterfaceSelectionResponse | undefined>(undefined);
  useEffect(() => {
    if (!selection?.interface || handledRef.current === selection) {
      return;
    }
    handledRef.current = selection;
    // An answer that differs in something else, such as the link, must not end the
    // Wi-Fi view of a computer without Wi-Fi.
    if (shownRef.current !== selection.interface) {
      // The page loads its data on its own the first time.
      show(selection.interface, selection.isWireless, shownRef.current !== '');
    }
  }, [selection, show]);

  const select = async (choice: SetInterfaceRequest): Promise<void> => {
    setWarning(null);
    await queryClient.cancelQueries({ queryKey: interfaceSelectionKey });
    const result = await action.run(() =>
      api.put<SetInterfaceResponse>('/api/v1/interface', choice),
    );
    if (!result.ok) {
      logger.error(LogComponents.NETWORK, 'Failed to change interface', result.error);
      await queryClient.invalidateQueries({ queryKey: interfaceSelectionKey });
      return;
    }
    if (!result.value) {
      return;
    }
    const { interface: name, isWireless, warning: message, warningHint: hint } = result.value;
    if (message) {
      setWarning({ message, ...(hint ? { hint } : {}) });
    }
    show(name, isWireless);
    await queryClient.invalidateQueries({ queryKey: interfaceSelectionKey });
  };

  const changeInterface = (name: string): Promise<void> => select({ interface: name });

  const switchToInterfaceType = async (type: InterfaceMode): Promise<void> => {
    state.setActiveMode(type);

    // The one last used for this mode, else the best there is. With none, just
    // show the view anyway.
    const target =
      (type === 'wifi' ? state.wifiInterface : state.ethernetInterface) ||
      findBestInterface(interfaces, type)?.name;
    if (target) {
      await changeInterface(target);
    }
  };

  return {
    selection,
    changeInterface,
    selectAutomatically: () => select({ automatic: true }),
    switchToInterfaceType,
    warning,
    error: action.error,
  };
}
