/**
 * Seed's theme: the shared light/dark/system store under seed's storage key.
 *
 * Persistence is a deliberate exception (#458): every other setting persists
 * through `/api/v1/settings`, the theme stays per-browser. Seed is driven from
 * whatever laptop or phone is to hand, so a choice made in a dim IDF should
 * not follow the operator to a bright office monitor. Do not move it into the
 * settings API without revisiting that decision.
 */
import {
  createThemeStore,
  type ThemeState,
  useTheme as useSharedTheme,
} from '@mustardseednetworks/ui-shared/themeStore';
import { logStorageRefused } from '../utils/storage';

/** main.tsx calls `applyStoredTheme()` before the first paint. */
export const themeStore = createThemeStore({
  storageKey: 'seed-theme',
  onStorageRefused: logStorageRefused,
});

export function useTheme(): ThemeState {
  return useSharedTheme(themeStore);
}
