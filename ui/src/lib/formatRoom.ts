/**
 * Room that has to be free on a disk. It rounds up: with less than it names,
 * whatever asked for the room refuses again.
 */
export function formatRoom(bytes: number, locale: string): string {
  const mb = bytes / 1024 / 1024;
  if (mb < 1024) {
    return `${Math.ceil(mb).toLocaleString(locale)} MB`;
  }
  return `${(Math.ceil((mb / 1024) * 10) / 10).toLocaleString(locale)} GB`;
}
