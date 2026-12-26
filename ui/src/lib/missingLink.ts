import type { LinkData } from '../components/cards/LinkCard';

/** The link of an interface that this computer does not have now. */
export const MISSING_LINK: LinkData = {
  missing: true,
  linkUp: false,
  carrier: false,
  hasIP: false,
  speed: '',
  duplex: '',
  advertisedSpeeds: [],
};
