/**
 * Sidebar navigation groups for Seed.
 *
 * Groups are labelled by FUNCTION, not by the botanical module metaphor
 * (Sap/Roots/Canopy/Shell/Harvest). This matches where the rest of the
 * product already landed after the strategy reset: code uses meaningful
 * tokens (`module-telemetry/path/wifi/security/reporting`), page copy never
 * used the metaphor, and the marketing site leads with the function and keeps
 * the botanical name only as a parenthetical aside ("Path analysis (Roots)").
 * The sidebar was the lone surface still leading with bare metaphors — and the
 * least self-evident one for a network engineer — so it now leads with the
 * function too (M1, #1452). The botanical names survive in marketing; they are
 * not sidebar headers, and the rail's icons carry no module colour.
 *
 * Grouping is by user intent (owner-approved layout, 2026-11-30):
 *   - Overview           — the dashboard and the alert feed, first.
 *   - This device        — what Seed's own port sees: link, connectivity, Wi-Fi.
 *   - Tests              — on-demand runs: discover & trace, performance, security.
 *   - Devices            — the SNMP devices Seed polls, their configs and lifecycle.
 *   - Network monitoring — what polling shows across them.
 *   - Results & reports  — reports.
 *   - System             — logs, last, above the rail footer.
 * The rail shows no heading over a single item, which would only repeat it.
 *
 * Every routable page in pageRegistry must appear here so it is reachable
 * from the sidebar; navGroups.test.ts asserts that parity (guards H3 drift).
 *
 * Item labels resolve from the same pages.{i18nKey}.label keys the page
 * registry uses, so the rail and the page header cannot disagree and a
 * translator sees one canonical label per route. Group headings live at
 * pages.groups.* rather than common.sections.*, whose keys name a grouping
 * this file stopped using.
 */
import type { AppNavGroup } from '@mustardseednetworks/ui-shared/AppNav';
import { productIcons } from '@mustardseednetworks/ui-shared/productIcons';
import {
  Activity,
  AppWindow,
  ArrowLeftRight,
  CalendarClock,
  ClipboardCheck,
  EthernetPort,
  FileDiff,
  Globe,
  Grid3X3,
  Network,
  Route,
  ScrollText,
  Shield,
  Timer,
  Wifi,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { NavGroupKey } from './pageRegistry';

/** A rail group whose id is its registry group, so tests can hold the two together. */
export interface SeedNavGroup extends AppNavGroup {
  id: NavGroupKey;
}

export function useNavGroups(): SeedNavGroup[] {
  const { t } = useTranslation('pages');
  return [
    {
      id: 'overview',
      label: t('groups.overview'),
      items: [
        {
          path: '/dashboard',
          label: t('dashboard.label'),
          icon: productIcons.dashboard,
        },
        { path: '/alerts', label: t('alerts.label'), icon: productIcons.alerts },
      ],
    },
    {
      id: 'thisDevice',
      label: t('groups.thisDevice'),
      items: [
        { path: '/link', label: t('link.label'), icon: Network },
        {
          path: '/network',
          label: t('network.label'),
          icon: Globe,
        },
        { path: '/wifi', label: t('wifi.label'), icon: Wifi },
      ],
    },
    {
      id: 'tests',
      label: t('groups.tests'),
      items: [
        {
          path: '/autotest',
          label: t('autotest.label'),
          icon: ClipboardCheck,
        },
        { path: '/path', label: t('path.label'), icon: Route },
        {
          path: '/performance',
          label: t('performance.label'),
          icon: Activity,
        },
        {
          path: '/security',
          label: t('security.label'),
          icon: Shield,
        },
      ],
    },
    {
      id: 'devices',
      label: t('groups.devices'),
      items: [
        { path: '/polling-targets', label: t('pollingTargets.label'), icon: productIcons.devices },
        { path: '/device-configs', label: t('deviceConfigs.label'), icon: FileDiff },
        { path: '/windows-inventory', label: t('windowsInventory.label'), icon: AppWindow },
        { path: '/lifecycle', label: t('lifecycle.label'), icon: CalendarClock },
      ],
    },
    {
      id: 'networkMonitoring',
      label: t('groups.networkMonitoring'),
      items: [
        { path: '/topology', label: t('topology.label'), icon: productIcons.topology },
        { path: '/interfaces', label: t('interfaces.label'), icon: EthernetPort },
        { path: '/flows', label: t('flows.label'), icon: ArrowLeftRight },
        { path: '/ip-sla', label: t('ipSla.label'), icon: Timer },
        { path: '/ipam', label: t('ipam.label'), icon: Grid3X3 },
      ],
    },
    {
      id: 'reports',
      label: t('groups.reports'),
      items: [
        {
          path: '/reports',
          label: t('reports.label'),
          icon: productIcons.reports,
        },
      ],
    },
    {
      id: 'system',
      label: t('groups.system'),
      items: [{ path: '/logs', label: t('logs.label'), icon: ScrollText }],
    },
  ];
}
