/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface DeviceGroupSummaryResponse {
  id: string;
  name: string;
  members: DeviceGroupMemberResponse[];
  openAlerts: DeviceGroupAlertCounts;
}
export interface DeviceGroupMemberResponse {
  target: PollingTargetResponse;
  openAlerts: number;
}
export interface PollingTargetResponse {
  id: string;
  clientId: string;
  name: string;
  ipAddress: string;
  addressUsable: boolean;
  snmpVersion: string;
  credentialsId: string;
  pollIntervalSeconds: number;
  enabled: boolean;
  collectorChain: string[];
  rest?: 'superseded' | 'unheard' | 'unmatched' | 'undecided' | 'router' | 'elsewhere';
  lastStatus: string;
  lastError: string;
  lastPolledAt?: string;
  lastSuccessAt?: string;
  createdAt: string;
  updatedAt: string;
}
export interface DeviceGroupAlertCounts {
  total: number;
  critical: number;
  error: number;
  warning: number;
  info: number;
}
