/** parseMac reads a hardware address with colons or hyphens; the backend checks it again. */
export function parseMac(value: string): string | null {
  const mac = value.trim().toLowerCase().replaceAll('-', ':');
  return /^[0-9a-f]{2}(:[0-9a-f]{2}){5}$/.test(mac) ? mac : null;
}

/** The address ranges of VRRP for IPv4 and IPv6, and of HSRP versions 1 and 2. */
const REDUNDANT_ROUTER = ['00:00:5e:00:01:', '00:00:5e:00:02:', '00:00:0c:07:ac:', '00:00:0c:9f:f'];

/** Whether redundant routers use this address. A sender can choose it too, so it proves nothing. */
export function isRedundantRouterMac(mac: string): boolean {
  return REDUNDANT_ROUTER.some((prefix) => mac.startsWith(prefix));
}
