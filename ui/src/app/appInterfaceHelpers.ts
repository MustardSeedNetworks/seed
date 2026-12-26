/**
 * Which interface switching the page to Ethernet or Wi-Fi uses. Pulled out of
 * useAppOrchestration to keep it slim.
 */

import type { InterfaceInfo } from '../types/generated/categorized-interfaces-response';

export type { InterfaceInfo };

/**
 * Find the best interface of a given type from available interfaces.
 * Prefers link-up interfaces, otherwise returns the first one.
 */
export function findBestInterface(
  interfaces: InterfaceInfo[],
  type: 'ethernet' | 'wifi',
): InterfaceInfo | null {
  const candidates = interfaces.filter((iface) => iface.type === type);
  if (candidates.length === 0) {
    return null;
  }
  return candidates.find((iface) => iface.up) ?? candidates.at(0) ?? null;
}
