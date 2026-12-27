/** isIPv4 accepts a dotted quad; the backend checks it again. */
export function isIPv4(value: string): boolean {
  const octets = value.split('.');
  if (octets.length !== 4) {
    return false;
  }

  return octets.every((octet) => {
    const parsed = Number(octet);

    return /^\d{1,3}$/.test(octet) && Number.isInteger(parsed) && parsed >= 0 && parsed <= 255;
  });
}
