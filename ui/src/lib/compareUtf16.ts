/**
 * UTF-16 code-unit order, the same order as `Array#sort()` with no comparator.
 * `localeCompare` would reorder mixed-case strings.
 */
export function compareUtf16(left: string, right: string): number {
  if (left < right) {
    return -1;
  }
  if (left > right) {
    return 1;
  }
  return 0;
}
