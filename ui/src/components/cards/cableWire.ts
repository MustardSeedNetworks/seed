/**
 * T568A/B wire-pair colours, by lower-case pair label. The `wire` tokens are
 * the real insulation colours, so they never follow the brand or a status.
 */
export const wireColorMap: Record<string, string> = {
  'white/orange': 'bg-wire-orange-stripe border-wire-orange',
  orange: 'bg-wire-orange',
  'white/green': 'bg-wire-green-stripe border-wire-green',
  green: 'bg-wire-green',
  'white/blue': 'bg-wire-blue-stripe border-wire-blue',
  blue: 'bg-wire-blue',
  'white/brown': 'bg-wire-brown-stripe border-wire-brown',
  brown: 'bg-wire-brown',
};
