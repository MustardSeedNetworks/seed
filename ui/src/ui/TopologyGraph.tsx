/**
 * TopologyGraph — the visual map of what discovery found.
 *
 * Drawn here rather than by a graph library: the shared map core (niac-go
 * R-D) is not published yet, and the interim the row sanctions is a
 * self-contained graph over /topology/nodes + /topology/links. Plain SVG over
 * a pure layout (topologyLayout.ts) also keeps the whole drawing assertable
 * in a unit test and adds no dependency to seed's bundle.
 *
 * Two rules from the design system decide how it looks:
 *   - Only status is saturated. A node's colour never encodes its role — the
 *     role is the tier it sits in. Selection is the one accent on the map.
 *   - An FDB edge is an inference from a forwarding table, not a neighbour
 *     protocol's statement, so it is dashed and the legend says which is which.
 *
 * Each node is a real <button> inside a <foreignObject> rather than a <g> with
 * role="button": the browser then gives it focus, Enter and Space for free,
 * and its hit area scales with the drawing instead of being a bare 18px dot.
 *
 * The map lays out as many columns as its container holds, so it draws at full
 * size and its labels stay readable at 390px with no horizontal scroll.
 */

import { accessibleNameIncluding } from '@mustardseednetworks/ui-shared/accessibleName';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { TopologyLink, TopologyNode } from '../types/generated/topology-node-detail-response';
import {
  columnsFor,
  type GraphLinkInput,
  type GraphNodeInput,
  layoutTopology,
} from './topologyLayout';

/** The FDB reconciler's kind (internal/topology/edge_reconciler_fdb.go). Every
 * other kind — lldp, cdp, fdp — is a neighbour protocol and draws solid. */
const LEARNED_KIND = 'fdb';

/** The node's box in SVG user units: a dot with its label under it. Width sits
 * inside the layout's 64-unit column so two neighbours' names never touch, and
 * the whole box is the target. The label breaks over two lines, at a hyphen
 * where it can, or three when its letters are wide. */
const BOX_W = 58;
const BOX_H = 58;
const DOT = 18;
const LABEL_MAX = 16;

interface TopologyGraphProps {
  nodes: TopologyNode[];
  links: TopologyLink[];
  /** Why the edge read failed, if it did. A map drawn with no edges is the
   * same picture as a network with no edges, so the failure has to be on the
   * map rather than left to look like a finding. */
  linksError: string | null;
  selectedId: string;
  onSelect: (id: string) => void;
}

/** labelOf matches what the list row shows, so the same device reads the same
 * on both halves of the page. */
function labelOf(node: TopologyNode): string {
  return node.displayName || node.sysName || node.primaryIp || node.id;
}

/** shorten cuts the middle out: names on one network share how they start, and
 * the number that tells two of them apart is at the end. */
function shorten(label: string): string {
  if (label.length <= LABEL_MAX) return label;
  const kept = LABEL_MAX - 1;
  const head = Math.floor(kept / 2);
  return `${label.slice(0, head)}…${label.slice(head - kept)}`;
}

/** measureWidth is a ref that reports an element's inner width, now and after
 * every resize. */
function measureWidth(onWidth: (width: number) => void) {
  return (element: HTMLElement | null): (() => void) | undefined => {
    if (!element) return undefined;
    const observer = new ResizeObserver(([entry]) => {
      if (entry) onWidth(entry.contentRect.width);
    });
    observer.observe(element);
    return () => observer.disconnect();
  };
}

export function TopologyGraph({
  nodes,
  links,
  linksError,
  selectedId,
  onSelect,
}: TopologyGraphProps): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const [columns, setColumns] = useState<number>();
  const [measure] = useState(() => measureWidth((width) => setColumns(columnsFor(width))));

  const graphNodes: GraphNodeInput[] = nodes.map((n) => ({
    id: n.id,
    label: labelOf(n),
    deviceType: n.deviceType,
  }));
  const graphLinks: GraphLinkInput[] = links.map((l) => ({
    id: l.id,
    source: l.sourceNodeId,
    target: l.targetNodeId,
    learned: l.linkType === LEARNED_KIND,
  }));
  const laid = layoutTopology(graphNodes, graphLinks, columns);
  const selectedNode = laid.nodes.find((n) => n.id === selectedId);

  if (laid.nodes.length === 0) {
    return (
      <div
        data-testid="topology-graph-empty"
        className="rounded-2xl border border-surface-border bg-surface-raised pad-lg text-center body-small text-text-muted"
      >
        {t('topology.graphEmpty')}
      </div>
    );
  }

  return (
    <div className="rounded-2xl border border-surface-border bg-surface-raised">
      <div className="flex-between flex-wrap gap-tight pad-sm border-b border-surface-border">
        <span className="kicker">{t('topology.graphTitle')}</span>
        {linksError ? (
          <span className="body-small text-status-error" data-testid="topology-graph-links-error">
            {linksError}
          </span>
        ) : null}
        <span
          className="flex flex-wrap items-center gap-x-4 body-small text-text-muted"
          data-testid="topology-graph-legend"
        >
          <span className="flex items-center gap-tight">
            <Swatch dashed={false} />
            {t('topology.graphLegendNeighbor')}
          </span>
          <span className="flex items-center gap-tight">
            <Swatch dashed={true} />
            {t('topology.graphLegendLearned')}
          </span>
        </span>
      </div>
      <div className="max-h-[32rem] overflow-y-auto pad-sm">
        <div ref={measure} />
        <svg
          data-testid="topology-graph"
          viewBox={`0 0 ${laid.width} ${laid.height}`}
          preserveAspectRatio="xMidYMid meet"
          className="mx-auto block h-auto w-full"
          style={{ maxWidth: `${laid.width}px` }}
        >
          <title>{t('topology.graphAria')}</title>
          {laid.links.map((link) => (
            <line
              key={link.id}
              data-testid={`topology-graph-link-${link.id}`}
              x1={link.x1}
              y1={link.y1}
              x2={link.x2}
              y2={link.y2}
              strokeWidth={1}
              // An FDB edge is an inference, so it is dashed. The attribute is
              // absent (not "none") on a neighbour edge — the test reads it.
              {...(link.learned ? { strokeDasharray: '4 3' } : {})}
              className={
                link.source === selectedId || link.target === selectedId
                  ? 'stroke-brand-primary'
                  : 'stroke-hairline-strong'
              }
            />
          ))}
          {laid.nodes.map((node) => {
            const selected = node.id === selectedId;
            return (
              <foreignObject
                key={node.id}
                x={node.x - BOX_W / 2}
                y={node.y - DOT / 2}
                width={BOX_W}
                height={BOX_H}
              >
                {/* raw-control: a graph node, a dot with its label under it */}
                <button
                  type="button"
                  data-testid={`topology-graph-node-${node.id}`}
                  aria-pressed={selected}
                  aria-label={accessibleNameIncluding(
                    t('topology.graphNodeAria', {
                      name: node.label,
                      type: node.deviceType || t('common:status.notApplicable'),
                    }),
                    shorten(node.label),
                  )}
                  title={node.label}
                  onClick={(): void => onSelect(node.id)}
                  className="flex min-h-11 w-full flex-col items-center gap-0.5"
                >
                  <span
                    aria-hidden="true"
                    style={{ width: `${DOT}px`, height: `${DOT}px` }}
                    className={
                      selected
                        ? 'rounded-full border-[3px] border-brand-primary bg-surface-base'
                        : 'rounded-full border border-hairline-strong bg-surface-base'
                    }
                  />
                  <span
                    aria-hidden="true"
                    className={`max-w-full wrap-anywhere bg-surface-raised text-center text-xs leading-none ${
                      selected ? 'text-text-primary' : 'text-text-muted'
                    }`}
                  >
                    {shorten(node.label)}
                  </span>
                </button>
              </foreignObject>
            );
          })}
        </svg>
      </div>
      {selectedNode ? (
        // On a phone the detail pane is a long scroll away, so the map itself
        // says which device was tapped.
        <p
          className="break-all border-t border-surface-border pad-sm body-small text-text-primary"
          data-testid="topology-graph-selected"
        >
          {selectedNode.label}
        </p>
      ) : null}
    </div>
  );
}

/** Swatch is the legend's line sample — the same dash the map draws. */
function Swatch({ dashed }: { dashed: boolean }): JSX.Element {
  return (
    <svg width="22" height="8" aria-hidden="true" className="inline-block shrink-0 align-middle">
      <line
        x1={1}
        y1={4}
        x2={21}
        y2={4}
        strokeWidth={1}
        {...(dashed ? { strokeDasharray: '4 3' } : {})}
        className="stroke-hairline-strong"
      />
    </svg>
  );
}
