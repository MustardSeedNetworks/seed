// SPDX-License-Identifier: BUSL-1.1

#ifndef SEED_NETIF_SETTINGS_DARWIN_H
#define SEED_NETIF_SETTINGS_DARWIN_H

// ipv4_settings returns the IPv4 and DNS settings of the network service named
// service on the interface ifname, as "<key>\t<value>\n" lines:
//
//   method\t<ConfigMethod, or Off>
//   client\t<the DHCP client ID>
//   address\t, mask\t, router\t, dns\t<one address, once for each>
//
// They come from the network preferences, which networksetup writes too. The
// result is NULL when there is no such service or it cannot be read. The caller
// frees it.
char *ipv4_settings(const char *ifname, const char *service);

#endif
