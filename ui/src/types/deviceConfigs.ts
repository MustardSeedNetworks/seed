/**
 * Wire shapes of the configuration backup reads (P-D1, P-D2). The routes put
 * internal/deviceconfig's Target, Backup and Diff on the wire directly and
 * publish no schema, so these mirror deviceconfig.go by hand.
 */

export type DeviceConfigPlatform =
  | 'cisco-ios'
  | 'cisco-nxos'
  | 'arista-eos'
  | 'juniper-junos'
  | 'netconf';

export type DeviceConfigStatus =
  | 'ok'
  | 'auth_failed'
  | 'host_key_mismatch'
  | 'host_key_unconfirmed'
  | 'unreachable'
  | 'command_failed'
  | 'error';

export interface DeviceConfigTarget {
  id: string;
  name: string;
  host: string;
  port: number;
  platform: DeviceConfigPlatform;
  /** The SSH credential in the vault the backup signs in with. */
  credentialsId: string;
  /** The SSH host key fingerprint every backup must match. */
  hostKeySha256?: string;
  /** The key the device presented while none was pinned, awaiting confirmation. */
  pendingHostKeySha256?: string;
  /** The login a push signs in with. Absent means pushing is off. */
  pushCredentialsId?: string;
  updatedAt: string;
}

/** The target POST/PUT body. A port left out takes the platform's default. */
export interface DeviceConfigTargetInput {
  name: string;
  host: string;
  port?: number;
  platform: DeviceConfigPlatform;
  credentialsId: string;
}

export interface DeviceConfigTargetList {
  count: number;
  targets: DeviceConfigTarget[];
}

/** One backup attempt; a list leaves the configuration out. */
export interface DeviceConfigBackup {
  id: string;
  targetId: string;
  takenAt: string;
  status: DeviceConfigStatus;
  error?: string;
  sha256?: string;
}

/** One backup read on its own, which carries the configuration. */
export interface DeviceConfigBackupRead extends DeviceConfigBackup {
  config: string;
}

export interface DeviceConfigBackupList {
  count: number;
  backups: DeviceConfigBackup[];
}

/** The finished backup run's job result. */
export interface DeviceConfigRunResult {
  succeeded: number;
  failed: number;
}

/** A backup's change from the target's previous configuration. */
export interface DeviceConfigDiff {
  targetId: string;
  backupId: string;
  takenAt: string;
  previousBackupId: string;
  previousTakenAt: string;
  added: number;
  removed: number;
  /** The change in unified diff format. */
  unified: string;
}

export type PushMode = 'merge' | 'replace';

export type PushApplyOutcome =
  | 'confirmed'
  | 'rolled_back'
  | 'reverting'
  | 'config_drifted'
  | 'failed';

/** A stored dry run (internal/deviceconfig push.go). A list leaves the diff out. */
export interface PushPlan {
  id: string;
  targetId: string;
  createdBy: string;
  createdAt: string;
  expiresAt: string;
  mode: PushMode;
  /** `predicted` when Seed worked the diff out because the device cannot. */
  diffSource: 'device' | 'predicted';
  diffSha256: string;
  added: number;
  removed: number;
  diff?: string;
  /** Set once an apply claims the plan; the outcome follows when it ends. */
  appliedAt?: string;
  applyOutcome?: PushApplyOutcome;
}

export interface PushPlanList {
  count: number;
  plans: PushPlan[];
}

export interface PushPlanRequest {
  targetId: string;
  mode: PushMode;
  candidate: string;
}

/** The planning job's result. */
export interface PushPlanResult {
  outcome: 'ready' | 'no_change' | 'refused';
  planId?: string;
  reason?: string;
}

/** The apply job's result. */
export interface PushApplyResult {
  outcome: PushApplyOutcome;
  reason?: string;
}
