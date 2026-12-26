/**
 * autotestHelp — the fix link for an AutoTest finding (seed#4132).
 *
 * Each reason a stage can report names the HelpDrawer section that explains
 * what to check. A reason that means the same thing whatever stage gave it
 * (no carrier, a VLAN mismatch) names its section directly; a reason several
 * stages share with different fixes (`slow` is a resolver for DNS and the
 * gateway's latency for the gateway, `unreachable` is the gateway or the
 * internet) is `null`, and the link goes to the stage's own section.
 *
 * Both tables are typed over the generated enums, so a reason or stage added
 * to the Go side fails the build until it is mapped here;
 * autotestHelp.test.ts also checks every target exists in the drawer.
 */
import type { StageReport } from '../../types/generated/autotest-response';

export type AutotestStage = StageReport['stage'];
export type AutotestReason = StageReport['reason'];

export const STAGE_HELP: Record<AutotestStage, string> = {
  link: 'link',
  wifi: 'wifiTroubleshooting',
  cable: 'cable',
  dhcp: 'dhcp',
  dns: 'dns',
  gateway: 'gateway',
  vlan: 'vlan',
  internet: 'internet',
};

export const REASON_HELP: Record<AutotestReason, string | null> = {
  ok: null,
  noCarrier: 'troubleshooting',
  halfDuplex: 'link',
  linkUp: 'cable',
  unsupported: 'cable',
  cableFault: 'cable',
  incompleteLease: 'dhcp',
  noAddress: 'dhcp',
  leaseExpired: 'dhcp',
  noLeaseFound: 'dhcp',
  slow: null,
  noResolvers: 'dns',
  noAnswer: 'dns',
  lossy: 'gateway',
  noGateway: 'gateway',
  unreachable: null,
  notAdvertised: 'vlan',
  vlanMismatch: 'vlan',
  partial: 'internet',
  noTargets: 'internet',
  // The check did not run: the AutoTest section says what unknown means and
  // what to try; the stage's message names the cause.
  cancelled: 'autotest',
  timeout: 'autotest',
  error: 'autotest',
  wired: 'autotest',
  notAssociated: 'wifi',
  withheld: 'wifi',
  signalUnknown: 'autotest',
  weakSignal: 'wifiTroubleshooting',
  lowSnr: 'wifiTroubleshooting',
  slowerBand: 'wifiTroubleshooting',
  strongerBss: 'wifiTroubleshooting',
};

/** helpSectionFor returns the HelpDrawer section that explains a stage's finding. */
export function helpSectionFor(stage: AutotestStage, reason: AutotestReason): string {
  return REASON_HELP[reason] ?? STAGE_HELP[stage];
}
