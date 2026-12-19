/**
 * FlowConversationDetail — the flow explorer's drilldown (UI-SEED-23): one
 * conversation's traffic in each direction and its newest flows.
 *
 * Individual flows are kept for less time than the totals the lists come
 * from, so a conversation picked from a long window can show fewer flows than
 * its row counts; the pane says how far back flows go and how many it shows.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { type FlowConversationKey, useFlowConversation } from '../../hooks/useFlowConversation';
import type { FlowRange } from '../../hooks/useFlowTops';
import { formatBytes } from '../../lib/format';
import type {
  Direction,
  Flow,
  FlowConversationResponse,
} from '../../types/generated/flow-conversation-response';
import { DetailFacts, DetailPane } from '../../ui/ListDetail';

const PROTOCOL_TCP = 6;

/** Protocols whose flow records carry real port numbers. */
const PORTED_PROTOCOLS = new Set([PROTOCOL_TCP, 17, 132]);

/** TCP header flags, lowest bit first. */
const TCP_FLAGS = ['FIN', 'SYN', 'RST', 'PSH', 'ACK', 'URG', 'ECE', 'CWR'] as const;

function tcpFlags(bits: number): string {
  return TCP_FLAGS.filter((_, i) => (bits & (1 << i)) !== 0).join(' ');
}

/** An endpoint as host:port, bracketing IPv6 hosts so the port reads apart. */
function endpoint(addr: string, port: number, ported: boolean): string {
  if (!ported) {
    return addr;
  }
  return addr.includes(':') ? `[${addr}]:${port}` : `${addr}:${port}`;
}

interface FlowConversationDetailProps {
  conversation: FlowConversationKey;
  /** The protocol as the conversations list names it. */
  protocolName: string;
  range: FlowRange;
}

export function FlowConversationDetail({
  conversation,
  protocolName,
  range,
}: FlowConversationDetailProps): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const { detail, error } = useFlowConversation(conversation, range);
  const { addrA, addrB } = conversation;

  let body: JSX.Element;
  if (error) {
    body = (
      <div data-testid="flow-conversation-error">
        <Alert tone="error">{error}</Alert>
      </div>
    );
  } else if (detail === null) {
    body = (
      <p className="text-sm text-text-muted" data-testid="flow-conversation-loading">
        {t('common:status.loading')}
      </p>
    );
  } else {
    body = <ConversationBody detail={detail} protocol={conversation.protocol} />;
  }

  return (
    <div className="min-w-0" data-testid="flow-conversation">
      <DetailPane
        eyebrow={t('flows.detail.eyebrow')}
        title={`${addrA} ↔ ${addrB}`}
        meta={protocolName}
      >
        {body}
      </DetailPane>
    </div>
  );
}

function ConversationBody({
  detail,
  protocol,
}: {
  detail: FlowConversationResponse;
  protocol: number;
}): JSX.Element {
  const { t } = useTranslation('pages');
  const locale = useLocale();
  const count = new Intl.NumberFormat(locale);
  const total = detail.aToB.flows + detail.bToA.flows;
  const direction = (d: Direction): string =>
    t('flows.detail.directionValue', {
      bytes: formatBytes(d.bytes),
      packets: count.format(d.packets),
      flows: count.format(d.flows),
      count: d.flows,
    });

  return (
    <>
      {detail.window.clamped ? (
        <div data-testid="flow-conversation-clamped">
          <Alert tone="info">{t('flows.detail.rawOnly', { count: detail.window.days })}</Alert>
        </div>
      ) : null}
      <DetailFacts
        items={[
          {
            label: t('flows.detail.direction', { from: detail.addrA, to: detail.addrB }),
            value: direction(detail.aToB),
            testId: 'flow-conversation-a-to-b',
          },
          {
            label: t('flows.detail.direction', { from: detail.addrB, to: detail.addrA }),
            value: direction(detail.bToA),
            testId: 'flow-conversation-b-to-a',
          },
        ]}
      />
      {detail.flows.length < total ? (
        <p className="caption" data-testid="flow-conversation-shown">
          {t('flows.detail.shown', {
            shown: count.format(detail.flows.length),
            total: count.format(total),
            count: total,
          })}
        </p>
      ) : null}
      <FlowList flows={detail.flows} protocol={protocol} days={detail.window.days} />
    </>
  );
}

function FlowList({
  flows,
  protocol,
  days,
}: {
  flows: readonly Flow[];
  protocol: number;
  days: number;
}): JSX.Element {
  const { t } = useTranslation('pages');
  const locale = useLocale();
  const labels = useTableLabels<Flow>({ loading: t('flows.detail.flows') });
  const time = new Intl.DateTimeFormat(locale, { dateStyle: 'short', timeStyle: 'medium' });
  const packets = new Intl.NumberFormat(locale);
  const ported = PORTED_PROTOCOLS.has(protocol);

  const columns: DataTableColumn<Flow>[] = [
    {
      key: 'end',
      header: t('flows.detail.colEnded'),
      cell: (f) => time.format(Date.parse(f.end)),
      sortValue: (f) => f.end,
    },
    {
      key: 'from',
      header: t('flows.detail.colFrom'),
      cell: (f) => <span className="break-all">{endpoint(f.srcAddr, f.srcPort, ported)}</span>,
      sortValue: (f) => f.srcAddr,
    },
    {
      key: 'to',
      header: t('flows.detail.colTo'),
      cell: (f) => <span className="break-all">{endpoint(f.dstAddr, f.dstPort, ported)}</span>,
      sortValue: (f) => f.dstAddr,
    },
    {
      key: 'application',
      header: t('flows.colApplication'),
      cell: (f) => (f.application === 'unknown' ? t('flows.unknownApplication') : f.application),
    },
    ...(protocol === PROTOCOL_TCP
      ? [
          {
            key: 'flags',
            header: t('flows.detail.colFlags'),
            cell: (f: Flow): string => tcpFlags(f.tcpFlags),
          },
        ]
      : []),
    {
      key: 'bytes',
      header: t('flows.colBytes'),
      cell: (f) => formatBytes(f.bytes),
      sortValue: (f) => f.bytes,
      align: 'right',
    },
    {
      key: 'packets',
      header: t('flows.colPackets'),
      cell: (f) => packets.format(f.packets),
      sortValue: (f) => f.packets,
      align: 'right',
    },
  ];

  return (
    <div data-testid="flow-conversation-flows">
      <DataTable
        rows={flows}
        columns={columns}
        getRowKey={(f) => String(f.id)}
        caption={t('flows.detail.flows')}
        labels={labels}
        pageSize={10}
        empty={
          <div data-testid="flow-conversation-none">
            <EmptyState title={t('flows.detail.none', { count: days })} />
          </div>
        }
      />
    </div>
  );
}
