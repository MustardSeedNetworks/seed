/**
 * App Drawers State Hook
 *
 * Manages the open/close state for all drawer and modal components
 * in the application (profiles, settings, help).
 *
 * Extracted from App.tsx to reduce component complexity (#889).
 */

import { useState } from 'react';

/** A settings section the drawer can open on. */
export type SettingsSection = 'apiTokens';

interface UseAppDrawersReturn {
  /** Whether the profiles drawer is open */
  profilesOpen: boolean;
  /** Whether the settings drawer is open */
  settingsOpen: boolean;
  /** The settings section the current open was requested on, if any. Cleared on close. */
  settingsSection: SettingsSection | undefined;
  /** Whether the help modal is open */
  helpOpen: boolean;
  /**
   * Help section the current open was requested on, or undefined when help
   * was opened without a target. Cleared on close so that reopening the same
   * page's help re-applies it.
   */
  helpSection: string | undefined;
  /** Open the profiles drawer */
  openProfiles: () => void;
  /** Close the profiles drawer */
  closeProfiles: () => void;
  /** Open the settings drawer */
  openSettings: () => void;
  /** Open the settings drawer with API Tokens unfolded */
  openApiTokens: () => void;
  /** Close the settings drawer */
  closeSettings: () => void;
  /** Open the help modal, optionally on a specific section */
  openHelp: (section?: string) => void;
  /** Close the help modal */
  closeHelp: () => void;
}

/**
 * Hook for managing drawer and modal visibility state.
 *
 * @returns Object with drawer states and toggle functions
 */
export function useAppDrawers(): UseAppDrawersReturn {
  const [profilesOpen, setProfilesOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsSection, setSettingsSection] = useState<SettingsSection | undefined>(undefined);
  const [helpOpen, setHelpOpen] = useState(false);
  const [helpSection, setHelpSection] = useState<string | undefined>(undefined);

  const openProfiles = () => setProfilesOpen(true);
  const closeProfiles = () => setProfilesOpen(false);
  const openSettings = () => setSettingsOpen(true);
  const openApiTokens = () => {
    setSettingsSection('apiTokens');
    setSettingsOpen(true);
  };
  const closeSettings = () => {
    setSettingsOpen(false);
    setSettingsSection(undefined);
  };
  const openHelp = (section?: string) => {
    setHelpSection(section);
    setHelpOpen(true);
  };
  const closeHelp = () => {
    setHelpOpen(false);
    setHelpSection(undefined);
  };

  return {
    profilesOpen,
    settingsOpen,
    settingsSection,
    helpOpen,
    helpSection,
    openProfiles,
    closeProfiles,
    openSettings,
    openApiTokens,
    closeSettings,
    openHelp,
    closeHelp,
  };
}

export default useAppDrawers;
