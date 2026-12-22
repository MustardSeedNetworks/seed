/**
 * reporting.tsx — Where results are recorded, watched, and escalated.
 *
 * Content module for the HelpDrawer. Section bodies are typed `HelpBlock`s
 * (see helpModel.ts) so one generic renderer presents every section. Content
 * is FACTUAL — drawn from Seed's real feature set. No invented features, no
 * banned vocabulary.
 *
 * @copyright 2026 Mustard Seed Networks. All rights reserved.
 */

import {
  AlertTriangle,
  AppWindow,
  ArrowLeftRight,
  BarChart3,
  Boxes,
  CalendarClock,
  EthernetPort,
  FileDiff,
  Grid3X3,
  Network,
  Route,
  ScrollText,
  Server,
  Timer,
} from '../../ui/Icons';
import type { HelpSection } from '../helpModel';

const ICON = 'w-4 h-4';

export const reportingSections: HelpSection[] = [
  {
    id: 'path',
    titleKey: 'sections.path',
    icon: <Route className={ICON} />,
    keywords: [
      'discover',
      'trace',
      'path',
      'traceroute',
      'route',
      'hops',
      'arp',
      'l2',
      'l3',
      'gateway',
      'discovery',
      'packet capture',
      'pcap',
    ],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.path.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.path.terms.hop.term',
            description: 'content.path.terms.hop.description',
          },
          {
            term: 'content.path.terms.protocol.term',
            description: 'content.path.terms.protocol.description',
          },
          {
            term: 'content.path.terms.local.term',
            description: 'content.path.terms.local.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'cards:pathDiscovery.title',
            description: 'content.cardHelp.PathDiscoveryCard.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'cards:pathMonitor.title',
            description: 'content.cardHelp.PathMonitorCard.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'cards:multiPath.title',
            description: 'content.cardHelp.MultiPathCard.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'cards:pathMtu.title',
            description: 'content.cardHelp.PathMTUCard.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'cards:discovery.title',
            description: 'content.cardHelp.NetworkDiscoveryCard.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'cards:packetCapture.title',
            description: 'content.cardHelp.PacketCaptureCard.description',
          },
        ],
      },
    ],
  },
  {
    id: 'reports',
    titleKey: 'sections.reports',
    icon: <BarChart3 className={ICON} />,
    keywords: [
      'reports',
      'sla',
      'compliance',
      'history',
      'export',
      'csv',
      'json',
      'pdf',
      'schedule',
    ],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.reports.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.reports.terms.sla.term',
            description: 'content.reports.terms.sla.description',
          },
          {
            term: 'content.reports.terms.export.term',
            description: 'content.reports.terms.export.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'cards:slaDashboard.title',
            description: 'content.cardHelp.SlaDashboardCard.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'cards:reports.title',
            description: 'content.cardHelp.ReportsCard.description',
          },
          {
            term: 'cards:reportSchedules.title',
            description: 'content.cardHelp.ScheduledReportsCard.description',
          },
        ],
      },
    ],
  },
  {
    id: 'logs',
    titleKey: 'sections.logs',
    icon: <ScrollText className={ICON} />,
    keywords: ['logs', 'log', 'stream', 'tail', 'daemon', 'level', 'source', 'debug'],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.logs.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.logs.terms.level.term',
            description: 'content.logs.terms.level.description',
          },
          {
            term: 'content.logs.terms.source.term',
            description: 'content.logs.terms.source.description',
          },
          {
            term: 'content.logs.terms.stream.term',
            description: 'content.logs.terms.stream.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'cards:system.title',
            description: 'content.cardHelp.SystemHealthCard.description',
          },
        ],
      },
      {
        kind: 'terms',
        items: [
          {
            term: 'common:logs.title',
            description: 'content.cardHelp.LogViewerCard.description',
          },
        ],
      },
    ],
  },
  {
    id: 'alerts',
    titleKey: 'sections.alerts',
    icon: <AlertTriangle className={ICON} />,
    keywords: ['alerts', 'alert', 'acknowledge', 'resolve', 'severity', 'notification', 'incident'],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.alerts.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.alerts.terms.severity.term',
            description: 'content.alerts.terms.severity.description',
          },
          {
            term: 'content.alerts.terms.ack.term',
            description: 'content.alerts.terms.ack.description',
          },
          {
            term: 'content.alerts.terms.resolve.term',
            description: 'content.alerts.terms.resolve.description',
          },
        ],
      },
    ],
  },
  {
    id: 'pollingTargets',
    titleKey: 'sections.pollingTargets',
    icon: <Server className={ICON} />,
    keywords: [
      'polling',
      'targets',
      'snmp',
      'monitor',
      'device',
      'collector',
      'add',
      'edit',
      'mib',
      'walk',
      'oid',
    ],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.pollingTargets.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.pollingTargets.terms.target.term',
            description: 'content.pollingTargets.terms.target.description',
          },
          {
            term: 'content.pollingTargets.terms.collectors.term',
            description: 'content.pollingTargets.terms.collectors.description',
          },
          {
            term: 'content.pollingTargets.terms.snmp.term',
            description: 'content.pollingTargets.terms.snmp.description',
          },
          {
            term: 'content.pollingTargets.terms.walk.term',
            description: 'content.pollingTargets.terms.walk.description',
          },
        ],
      },
    ],
  },
  {
    id: 'deviceGroups',
    titleKey: 'sections.deviceGroups',
    icon: <Boxes className={ICON} />,
    keywords: ['groups', 'device groups', 'members', 'scope', 'alert rules', 'reports'],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.deviceGroups.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.deviceGroups.terms.member.term',
            description: 'content.deviceGroups.terms.member.description',
          },
          {
            term: 'content.deviceGroups.terms.scope.term',
            description: 'content.deviceGroups.terms.scope.description',
          },
        ],
      },
    ],
  },
  {
    id: 'ipam',
    titleKey: 'sections.ipam',
    icon: <Grid3X3 className={ICON} />,
    keywords: ['ipam', 'ip addresses', 'subnet', 'utilization', 'dhcp', 'scope', 'exhaustion'],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.ipam.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.ipam.terms.scope.term',
            description: 'content.ipam.terms.scope.description',
          },
          {
            term: 'content.ipam.terms.utilization.term',
            description: 'content.ipam.terms.utilization.description',
          },
        ],
      },
    ],
  },
  {
    id: 'lifecycle',
    titleKey: 'sections.lifecycle',
    icon: <CalendarClock className={ICON} />,
    keywords: [
      'lifecycle',
      'eox',
      'end of life',
      'end of sale',
      'end of support',
      'cisco',
      'inventory',
    ],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.lifecycle.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.lifecycle.terms.status.term',
            description: 'content.lifecycle.terms.status.description',
          },
          {
            term: 'content.lifecycle.terms.notListed.term',
            description: 'content.lifecycle.terms.notListed.description',
          },
        ],
      },
    ],
  },
  {
    id: 'ipSla',
    titleKey: 'sections.ipSla',
    icon: <Timer className={ICON} />,
    keywords: ['ip sla', 'sla', 'rtt', 'round trip', 'jitter', 'loss', 'mos', 'cisco', 'rttmon'],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.ipSla.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.ipSla.terms.threshold.term',
            description: 'content.ipSla.terms.threshold.description',
          },
          {
            term: 'content.ipSla.terms.completed.term',
            description: 'content.ipSla.terms.completed.description',
          },
        ],
      },
    ],
  },
  {
    id: 'topology',
    titleKey: 'sections.topology',
    icon: <Network className={ICON} />,
    keywords: [
      'topology',
      'graph',
      'nodes',
      'links',
      'neighbors',
      'map',
      'interfaces',
      'problems',
      'duplicate ip',
      'rogue dhcp',
    ],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.topology.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.topology.terms.node.term',
            description: 'content.topology.terms.node.description',
          },
          {
            term: 'content.topology.terms.link.term',
            description: 'content.topology.terms.link.description',
          },
          {
            term: 'content.topology.terms.interface.term',
            description: 'content.topology.terms.interface.description',
          },
          {
            term: 'content.topology.terms.deviceProblems.term',
            description: 'content.topology.terms.deviceProblems.description',
          },
        ],
      },
    ],
  },
  {
    id: 'interfaces',
    titleKey: 'sections.interfaces',
    icon: <EthernetPort className={ICON} />,
    keywords: ['interfaces', 'ports', 'errors', 'discards', 'utilization', 'traffic', 'snmp'],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.interfaces.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.interfaces.terms.errors.term',
            description: 'content.interfaces.terms.errors.description',
          },
          {
            term: 'content.interfaces.terms.discards.term',
            description: 'content.interfaces.terms.discards.description',
          },
          {
            term: 'content.interfaces.terms.utilization.term',
            description: 'content.interfaces.terms.utilization.description',
          },
        ],
      },
    ],
  },
  {
    id: 'deviceConfigs',
    titleKey: 'sections.deviceConfigs',
    icon: <FileDiff className={ICON} />,
    keywords: ['configuration', 'backup', 'diff', 'changes', 'ssh', 'netconf', 'tftp', 'host key'],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.deviceConfigs.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.deviceConfigs.terms.backup.term',
            description: 'content.deviceConfigs.terms.backup.description',
          },
          {
            term: 'content.deviceConfigs.terms.diff.term',
            description: 'content.deviceConfigs.terms.diff.description',
          },
          {
            term: 'content.deviceConfigs.terms.hostKey.term',
            description: 'content.deviceConfigs.terms.hostKey.description',
          },
          {
            term: 'content.deviceConfigs.terms.plan.term',
            description: 'content.deviceConfigs.terms.plan.description',
          },
          {
            term: 'content.deviceConfigs.terms.image.term',
            description: 'content.deviceConfigs.terms.image.description',
          },
          {
            term: 'content.deviceConfigs.terms.tftp.term',
            description: 'content.deviceConfigs.terms.tftp.description',
          },
        ],
      },
    ],
  },
  {
    id: 'flows',
    titleKey: 'sections.flows',
    icon: <ArrowLeftRight className={ICON} />,
    keywords: ['flows', 'netflow', 'ipfix', 'sflow', 'talkers', 'conversations', 'applications'],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.flows.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.flows.terms.talker.term',
            description: 'content.flows.terms.talker.description',
          },
          {
            term: 'content.flows.terms.conversation.term',
            description: 'content.flows.terms.conversation.description',
          },
          {
            term: 'content.flows.terms.application.term',
            description: 'content.flows.terms.application.description',
          },
        ],
      },
    ],
  },
  {
    id: 'windowsInventory',
    titleKey: 'sections.windowsInventory',
    icon: <AppWindow className={ICON} />,
    keywords: ['windows', 'winrm', 'wmi', 'inventory', 'software', 'certificate', 'server'],
    blocks: [
      {
        kind: 'paragraph',
        text: 'content.windowsInventory.description',
      },
      {
        kind: 'terms',
        heading: 'content.common.terms',
        items: [
          {
            term: 'content.windowsInventory.terms.certificate.term',
            description: 'content.windowsInventory.terms.certificate.description',
          },
          {
            term: 'content.windowsInventory.terms.login.term',
            description: 'content.windowsInventory.terms.login.description',
          },
        ],
      },
    ],
  },
];
