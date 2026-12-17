/**
 * AppContext — shared dashboard state for the routed pages.
 *
 * Seed pages (Link, Network, Path, Wi-Fi, Security, Performance,
 * Reports, Logs) all consume slices of the same backing state owned by
 * the top-level App component (cards, loading flag, interface
 * selection, etc.). Rather than thread props through every page, App
 * exposes the snapshot via this context.
 *
 * App.tsx still owns the hooks and fetchers; pages only read.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { createContext, useContext } from 'react';
import type { NetworkDiscoveryData } from '../components/cards/NetworkDiscoveryCard';
import type { TraceHopMessage } from '../components/cards/PathDiscoveryCard';
import type { CardState } from '../hooks/useCardState';
import type { PathMonitorUpdate } from '../hooks/usePathMonitor';
import type { WiFiChannelGraphResponse } from '../types/generated/wifi-channel-graph-response';
import type { CardSettings, DisplayOptions } from '../types/settings';

export interface AppContextValue {
  cards: CardState;
  loading: boolean;
  isWifi: boolean;
  currentInterface: string;
  cardSettings: CardSettings;
  displayOptions: DisplayOptions;
  networkDiscovery: NetworkDiscoveryData | null;
  /** Why the most recent device scan failed, if it did (#2394). */
  scanError: ActionErrorValue | null;
  triggerDeviceScan: () => Promise<void>;
  registerTraceHopHandler: (handler: (msg: TraceHopMessage) => void) => () => void;
  registerPathMonitorHandler: (handler: (update: PathMonitorUpdate) => void) => () => void;
  channelGraphData: WiFiChannelGraphResponse | null;
  channelGraphLoading: boolean;
  /**
   * Opens the settings drawer. Settings is a drawer rather than a route, so a
   * page that wants to send the operator to an option has nothing to link to;
   * before #2674 the only openers were AppShell's own chrome.
   */
  openSettings: () => void;
  /**
   * Opens the HelpDrawer on a section, the way the page header's (?) does. A
   * page uses it for a fix link that names the section explaining a finding.
   */
  openHelp: (section: string) => void;
}

export const AppContext = createContext<AppContextValue | null>(null);

export function useAppContext(): AppContextValue {
  const ctx = useContext(AppContext);
  if (!ctx) {
    throw new Error('useAppContext must be used inside <AppContext.Provider>');
  }
  return ctx;
}
