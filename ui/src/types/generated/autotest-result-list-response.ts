/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface AutotestResultListResponse {
  count: number;
  results: Report[];
}
export interface Report {
  id: string;
  interface: string;
  jackLabel?: string;
  assetTag?: string;
  verdict: 'pass' | 'warn' | 'fail' | 'unknown';
  previousId?: string;
  startedAt: string;
  durationMs: number;
  stages: StageReport[];
}
export interface StageReport {
  stage: 'link' | 'wifi' | 'cable' | 'dhcp' | 'dns' | 'gateway' | 'vlan' | 'internet';
  outcome: 'pass' | 'warn' | 'fail' | 'unknown' | 'skipped';
  reason:
    | 'ok'
    | 'noCarrier'
    | 'halfDuplex'
    | 'linkUp'
    | 'unsupported'
    | 'cableFault'
    | 'incompleteLease'
    | 'noAddress'
    | 'leaseExpired'
    | 'noLeaseFound'
    | 'slow'
    | 'noResolvers'
    | 'noAnswer'
    | 'lossy'
    | 'noGateway'
    | 'unreachable'
    | 'notAdvertised'
    | 'vlanMismatch'
    | 'partial'
    | 'noTargets'
    | 'cancelled'
    | 'timeout'
    | 'error'
    | 'wired'
    | 'notAssociated'
    | 'withheld'
    | 'signalUnknown'
    | 'weakSignal'
    | 'lowSnr'
    | 'slowerBand'
    | 'strongerBss';
  message?: string;
  cause?:
    | 'timeout'
    | 'notPermitted'
    | 'nameNotFound'
    | 'noLease'
    | 'interfaceMissing'
    | 'addressInvalid'
    | 'locationServices'
    | 'windowsLocation'
    | 'wifiServiceOff'
    | 'wifiNoAdapter'
    | 'wifiFailed';
  readings?: Reading[];
  durationMs: number;
}
export interface Reading {
  label: string;
  value: string;
}
