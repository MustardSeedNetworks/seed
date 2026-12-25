/**
 * localStorage that never throws, with refusals reported through seed's
 * logger. Used by the persistent sidebar and the theme store.
 */
import { createSafeStorage, type StorageRefused } from '@mustardseednetworks/ui-shared/storage';
import { describeThrown, LogComponents, logger } from '../lib/logger';

export const logStorageRefused: StorageRefused = (access, key, error) => {
  logger.warn(LogComponents.UI, `localStorage ${access} failed`, {
    key,
    error: describeThrown(error),
  });
};

export const safeStorage = createSafeStorage(logStorageRefused);

export const { getItem: safeGetItem, setItem: safeSetItem } = safeStorage;
