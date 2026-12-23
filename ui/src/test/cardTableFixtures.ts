import type { BrowseResult } from '../types/generated/bonjour-browse-response';
import type { NeighbourCacheResponse } from '../types/generated/neighbour-cache-response';

/** A full IPv6 address, the widest value a neighbour address cell holds. */
export const WIDE_IPV6 = '2001:0db8:85a3:0000:0000:8a2e:0370:7334';

/**
 * The widest realistic rows: a full IPv6 address, a 17-character MAC and a
 * long OUI vendor string. A test host has no deterministic neighbours, so the
 * real ARP table would often leave the table empty and a width check would
 * pass against nothing.
 */
export const NEIGHBOURS: NeighbourCacheResponse = {
  total: 4,
  entries: [
    {
      ip: '192.168.1.1',
      mac: 'a4:2b:8c:1d:5e:9f',
      vendor: 'Cisco Systems, Inc.',
      interface: 'en0',
      state: 'reachable',
      family: 'ipv4',
    },
    {
      ip: WIDE_IPV6,
      mac: 'f0:9f:c2:3a:7b:11',
      vendor: 'Hewlett Packard Enterprise Networking',
      interface: 'en0',
      state: 'stale',
      family: 'ipv6',
    },
    {
      ip: '192.168.1.42',
      mac: 'b8:27:eb:44:2c:d0',
      vendor: 'Raspberry Pi Roots',
      interface: 'bridge100',
      state: 'reachable',
      family: 'ipv4',
    },
    {
      ip: '192.168.1.77',
      mac: '3c:22:fb:90:1a:6e',
      vendor: 'Apple, Inc.',
      interface: 'en0',
      state: 'delay',
      family: 'ipv4',
    },
  ],
};

export const BONJOUR: BrowseResult = {
  serviceTypes: ['_http._tcp', '_ipp._tcp'],
  reflector: { state: 'off' },
  responsesObserved: 3,
  truncated: false,
  durationMs: 120,
  services: [
    {
      instance: 'Office Colour LaserJet MFP M480f',
      type: '_ipp._tcp.local.',
      host: 'office-laserjet-m480f.local.',
      port: 631,
      addresses: ['192.168.1.30'],
      origin: 'local',
    },
    {
      instance: 'Conference Room Display',
      type: '_airplay._tcp.local.',
      host: 'conference-room-display.local.',
      port: 7000,
      addresses: [WIDE_IPV6],
      origin: 'local',
    },
  ],
};
