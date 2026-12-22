/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface AuditTrailResponse {
  entries: AuditEntryResponse[];
  nextBefore?: number;
}
export interface AuditEntryResponse {
  id: number;
  timestamp: string;
  action: string;
  user?: string;
  resourceType?: string;
  resourceId?: string;
  before?: unknown;
  after?: unknown;
  ipAddress?: string;
  userAgent?: string;
}
