/**
 * Safe wrappers around localStorage. Used by the persistent sidebar
 * to remember the collapsed state across reloads.
 */
import { describeThrown, LogComponents, logger } from '../lib/logger';

export function safeGetItem(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch (err) {
    logger.warn(LogComponents.UI, 'localStorage read failed', { key, error: describeThrown(err) });
    return null;
  }
}

export function safeSetItem(key: string, value: string): boolean {
  try {
    localStorage.setItem(key, value);
    return true;
  } catch (err) {
    logger.warn(LogComponents.UI, 'localStorage write failed', { key, error: describeThrown(err) });
    return false;
  }
}
