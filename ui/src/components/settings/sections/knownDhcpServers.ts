/**
 * The operator's decision which devices are the real one behind the address of
 * a known DHCP server.
 */
import type { KnownDHCPServer } from '../../../types/generated/rogue-dhcp-config-response';

export interface OfferingDevice {
  ip: string;
  mac: string;
}

export interface Decisions {
  known: KnownDHCPServer[];
  /** Devices called "not mine" since the last save. */
  rejected: OfferingDevice[];
}

const same = (a: OfferingDevice, b: OfferingDevice): boolean => a.ip === b.ip && a.mac === b.mac;

/** The decision about a device, or '' while nobody has decided. */
export function choiceFor(
  { known, rejected }: Decisions,
  device: OfferingDevice,
): 'mine' | 'notMine' | '' {
  const macs = known.find((server) => server.address === device.ip)?.hardwareAddresses ?? [];
  if (macs.includes(device.mac)) {
    return 'mine';
  }
  return macs.length > 0 || rejected.some((other) => same(other, device)) ? 'notMine' : '';
}

/**
 * Applies a decision. A server keeps the devices that are the operator's own. If
 * none of the devices offering as it is, it leaves the list: an entry without a
 * hardware address would let every device through.
 */
export function decide(
  { known, rejected }: Decisions,
  offering: OfferingDevice[],
  device: OfferingDevice,
  mine: boolean,
): Decisions {
  const others = rejected.filter((other) => !same(other, device));
  const nextRejected = mine ? others : [...others, device];
  const nextKnown = known.map((server) => {
    if (server.address !== device.ip) {
      return server;
    }
    const macs = server.hardwareAddresses.filter((mac) => mac !== device.mac);
    return { ...server, hardwareAddresses: mine ? [...macs, device.mac] : macs };
  });
  const allRejected = offering
    .filter((other) => other.ip === device.ip)
    .every((other) => nextRejected.some((no) => same(no, other)));
  const entry = nextKnown.find((server) => server.address === device.ip);
  if (allRejected && entry?.hardwareAddresses.length === 0) {
    return {
      known: nextKnown.filter((server) => server !== entry),
      rejected: nextRejected.filter((other) => other.ip !== device.ip),
    };
  }
  return { known: nextKnown, rejected: nextRejected };
}

/** The servers with a device that is not the operator's own, but none that is. */
export function undecided({ known, rejected }: Decisions): string[] {
  return known
    .filter(
      (server) =>
        server.hardwareAddresses.length === 0 &&
        rejected.some((device) => device.ip === server.address),
    )
    .map((server) => server.address);
}
