/**
 * TopologyPage had no coverage at all — no unit test, no E2E spec — which is
 * why these come before the archetype refactor rather than after it. The page
 * is List + detail in shape despite its name, so the rule under test is the
 * same one PollingTargetsPage locks: anything the poller has not measured must
 * read as unmeasured, never as healthy.
 *
 * The interface status pair is where that rule actually bites. RFC 2233 defines
 * ifOperStatus 1..7; only 1 is up and 2 is down. A `testing`, `dormant` or
 * `unknown` interface is NOT down and NOT up, and rendering it green would be a
 * confident lie about a port nobody has confirmed.
 */
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { must } from '../test/must';
import type {
  TopologyInterface,
  TopologyLink,
  TopologyNode,
  TopologyNodeDetailResponse,
} from '../types/generated/topology-node-detail-response';

function node(over: Partial<TopologyNode>): TopologyNode {
  return {
    id: 'n1',
    clientId: 'c',
    identityHash: 'h',
    displayName: '',
    deviceType: '',
    chassisId: '',
    sysName: '',
    primaryMac: '',
    primaryIp: '',
    firstSeen: '',
    lastSeen: '',
    metadata: {},
    ...over,
  };
}

function iface(over: Partial<TopologyInterface>): TopologyInterface {
  return {
    id: 1,
    nodeId: 'core',
    ifIndex: 1,
    ifName: 'Gi0/1',
    ifDescr: '',
    ifAlias: '',
    ifType: 6,
    ifAdminStatus: 1,
    ifOperStatus: 1,
    ifPhysAddr: '',
    speedBps: 0,
    lastSeen: '',
    ...over,
  };
}

function link(over: Partial<TopologyLink>): TopologyLink {
  return {
    id: 'l1',
    sourceNodeId: 'core',
    targetNodeId: 'edge',
    sourceInterface: 'Gi0/1',
    targetInterface: 'Gi0/2',
    linkType: 'lldp',
    status: '',
    speedMbps: 0,
    utilizationPct: 0,
    firstSeen: '',
    lastSeen: '',
    evidence: {},
    ...over,
  };
}

const nodes: TopologyNode[] = [
  node({ id: 'core', displayName: 'core-01', deviceType: 'switch', primaryIp: '10.44.10.2' }),
  // No displayName and no deviceType: the row must fall back to sysName and
  // the badge to 'n/a' rather than rendering an empty chip.
  node({ id: 'bare', sysName: 'sw-bare' }),
];

const detail: TopologyNodeDetailResponse = {
  node: node({
    id: 'core',
    displayName: 'core-01',
    // seed#2456: the type is the role; the vendor rides in metadata.
    deviceType: 'switch',
    metadata: { vendor: 'cisco' },
    sysName: 'core-01.msn.lab',
    primaryMac: '00:11:22:33:44:55',
    primaryIp: '10.44.10.2',
    firstSeen: '',
    lastSeen: '',
  }),
  interfaces: [
    iface({ id: 1, ifIndex: 1, ifName: 'Gi0/1', ifOperStatus: 1, speedBps: 1_000_000_000 }),
    iface({ id: 2, ifIndex: 2, ifName: 'Gi0/2', ifOperStatus: 2, speedBps: 100_000_000 }),
    // ifOperStatus 4 = unknown. Neither up nor down.
    iface({ id: 3, ifIndex: 3, ifName: 'Gi0/3', ifOperStatus: 4, speedBps: 0 }),
  ],
  links: [
    link({ id: 'l1', sourceNodeId: 'core', targetNodeId: 'edge-77' }),
    // Reversed direction — the far end is the SOURCE here.
    link({ id: 'l2', sourceNodeId: 'spine-9', targetNodeId: 'core' }),
  ],
};

const state = {
  nodes: nodes as TopologyNode[],
  fetchedAt: Date.parse('2026-08-19T12:00:00Z'),
  links: [] as TopologyLink[],
  linksError: null as string | null,
  listError: null as string | null,
  listLoading: false,
  detail: detail as TopologyNodeDetailResponse | null,
  detailError: null as string | null,
  detailLoading: false,
};

// The device-problems card is licensed and fetches on its own; its tests are
// its own (DeviceAnomaliesCard.test.tsx).
vi.mock('../components/cards/DeviceAnomaliesCard', () => ({ DeviceAnomaliesCard: () => null }));

vi.mock('../hooks/useTopology', () => ({
  useTopologyNodes: () => ({
    nodes: state.nodes,
    fetchedAt: state.fetchedAt,
    loading: state.listLoading,
    error: state.listError,
    refresh: vi.fn(),
  }),
  useTopologyLinks: () => ({
    links: state.links,
    loading: state.listLoading,
    error: state.linksError,
    refresh: vi.fn(),
  }),
  useTopologyNode: (id: string) => ({
    detail: id ? state.detail : null,
    loading: id ? state.detailLoading : false,
    error: id ? state.detailError : null,
    refresh: vi.fn(),
  }),
}));

const { TopologyPage } = await import('./TopologyPage');

/** The list row for a node, found by what it shows. */
function nodeRow(name: string): HTMLElement {
  return screen.getByRole('row', { name: new RegExp(name) });
}

function reset(): void {
  state.nodes = nodes;
  state.links = [link({ id: 'l1', sourceNodeId: 'core', targetNodeId: 'bare' })];
  state.linksError = null;
  state.listError = null;
  state.listLoading = false;
  state.detail = detail;
  state.detailError = null;
  state.detailLoading = false;
}

describe('TopologyPage — honest state', () => {
  beforeEach(reset);

  it('does not colour an interface green unless it is genuinely up', async () => {
    render(<TopologyPage />);
    await userEvent.click(nodeRow('core-01'));

    const operOf = (name: string): HTMLElement => {
      const row = screen
        .getAllByRole('row')
        .find((r) => within(r).queryByText(name) && within(r).queryByText(/^Oper /));
      if (!row) throw new Error(`no row for ${name}`);
      return within(row).getByText(/^Oper /);
    };

    expect(operOf('Gi0/1')).toHaveTextContent('Oper up');
    expect(operOf('Gi0/1').className).toContain('text-status-success');
    expect(operOf('Gi0/2').className).toContain('text-status-error');
    // The whole point: 'unknown' is neutral, not green and not red.
    const unknown = operOf('Gi0/3');
    expect(unknown).toHaveTextContent('Oper unknown');
    expect(unknown.className).not.toContain('text-status-success');
    expect(unknown.className).not.toContain('text-status-error');
  });

  it('prints an em dash for a speed it does not know, not a zero', async () => {
    render(<TopologyPage />);
    await userEvent.click(nodeRow('core-01'));

    expect(screen.getByText('1.0 Gbps')).toBeTruthy();
    expect(screen.getByText('100 Mbps')).toBeTruthy();
    expect(screen.getAllByText('—').length).toBeGreaterThan(0);
    expect(screen.queryByText('0 bps')).toBeNull();
  });

  it("says 'Never' for an absent timestamp rather than inventing an epoch date", async () => {
    render(<TopologyPage />);
    await userEvent.click(nodeRow('core-01'));

    // firstSeen and lastSeen are both empty on this fixture.
    // The word comes from common:status.never (#1942/S1-14), so it is
    // capitalised and it moves with the locale.
    // Two facts and the two neighbor links' last-seen cells.
    expect(screen.getAllByText('Never')).toHaveLength(4);
    expect(screen.queryByText(/1970/)).toBeNull();
  });
});

describe('TopologyPage — list and selection', () => {
  beforeEach(reset);

  it('shows nothing selected until a node is clicked', () => {
    render(<TopologyPage />);

    expect(screen.getByText('Select a node to see interfaces and links.')).toBeTruthy();
  });

  it('falls back to sysName and an n/a badge when a node has no display name', () => {
    render(<TopologyPage />);
    const row = within(nodeRow('sw-bare'));

    expect(row.getByText('sw-bare')).toBeTruthy();
    expect(row.getByText('n/a')).toBeTruthy();
  });

  // seed#2456 split one field into two: the detail panel has to show
  // the role AND keep showing the vendor that used to sit in its place.
  // Scoped to the fact's own <dt>/<dd> pair, because the role also
  // appears as the list row's badge.
  const factValue = (label: string): string =>
    must(screen.getByText(label).parentElement, `fact ${label}`).textContent ?? '';

  it('shows the role and the vendor as separate facts', async () => {
    render(<TopologyPage />);
    await userEvent.click(nodeRow('core-01'));

    expect(factValue('Device type')).toBe('Device typeswitch');
    expect(factValue('Vendor')).toBe('Vendorcisco');
  });

  it('shows n/a for a vendor the poll never derived', async () => {
    state.detail = { ...detail, node: { ...detail.node, metadata: {} } };
    render(<TopologyPage />);
    await userEvent.click(nodeRow('core-01'));

    expect(factValue('Vendor')).toBe('Vendorn/a');
  });

  it('clears the selection back to the empty state', async () => {
    render(<TopologyPage />);
    await userEvent.click(nodeRow('core-01'));
    expect(screen.getByRole('heading', { name: 'core-01' })).toBeTruthy();

    await userEvent.click(screen.getByRole('button', { name: 'Clear' }));

    expect(screen.getByText('Select a node to see interfaces and links.')).toBeTruthy();
  });

  it('names the far end of a link regardless of which way it was recorded', async () => {
    render(<TopologyPage />);
    await userEvent.click(nodeRow('core-01'));

    expect(screen.getByText('↔ edge-77')).toBeTruthy();
    expect(screen.getByText('↔ spine-9')).toBeTruthy();
    expect(screen.queryByText('↔ core')).toBeNull();
  });

  it('counts nodes with correct pluralisation', () => {
    state.nodes = [must(nodes[0], 'first node')];
    render(<TopologyPage />);

    expect(screen.getByText('1 node')).toBeTruthy();
  });
});

describe('TopologyPage — archetype rules', () => {
  beforeEach(reset);

  // The shared parts enforce that a record's colour comes from its state and
  // never its category. The old page coloured a vendor badge from a cat-* ramp,
  // which read as status to anyone scanning the column.
  it('shows the device type as a neutral chip, not a status colour', () => {
    render(<TopologyPage />);

    const chip = within(nodeRow('core-01')).getByText('switch');
    expect(chip.className).not.toMatch(/status-|cat-/);
  });

  // Green only while the node is polled on schedule (seed#2525). Every dated
  // node used to render ok, so a switch that stopped answering stayed green;
  // and a node never dated is unmeasured, not healthy.
  it('marks a node by the age of its last poll, not by having one', () => {
    state.nodes = [
      node({
        id: 'fresh',
        displayName: 'fresh',
        lastSeen: '2026-08-19T11:58:00Z',
        pollIntervalSeconds: 300,
      }),
      node({
        id: 'late',
        displayName: 'late',
        lastSeen: '2026-08-19T11:00:00Z',
        pollIntervalSeconds: 600,
      }),
      node({
        id: 'gone',
        displayName: 'gone',
        lastSeen: '2026-08-12T12:00:00Z',
        pollIntervalSeconds: 300,
      }),
      node({ id: 'unpolled', displayName: 'unpolled', lastSeen: '2026-08-19T11:59:00Z' }),
      node({
        id: 'unseen',
        displayName: 'unseen',
        lastSeen: '',
        pollIntervalSeconds: 300,
      }),
    ];
    render(<TopologyPage />);

    const statusOf = (name: string): string =>
      (within(nodeRow(name)).getAllByRole('cell').at(-1) as HTMLElement).textContent ?? '';
    expect(statusOf('fresh')).toBe('On schedule');
    // Stale is a warning and named; only a node within ten intervals is stale.
    expect(statusOf('late')).toBe('Missed polls');
    expect(statusOf('gone')).toBe('Not measured');
    expect(statusOf('unpolled')).toBe('Not measured');
    expect(statusOf('unseen')).toBe('Not measured');

    // A node that missed polls must not wear the green a node on schedule gets.
    const toneOf = (name: string): string | null =>
      nodeRow(name).querySelectorAll('[data-tone]').item(0)?.getAttribute('data-tone') ?? null;
    expect(toneOf('fresh')).toBe('success');
    expect(toneOf('late')).toBe('warning');
    expect(toneOf('gone')).toBe('unknown');
  });

  it('sorts the list by a column header', async () => {
    render(<TopologyPage />);
    await userEvent.click(screen.getByRole('button', { name: 'Address' }));

    const first = screen.getAllByRole('row')[1] as HTMLElement;
    // A node with no address sorts first ascending; the cell reads as an em dash.
    expect(first).toHaveTextContent('sw-bare');
  });
});

describe('TopologyPage — degraded backends', () => {
  beforeEach(reset);

  it('surfaces a list error instead of an empty list that looks like no devices', () => {
    state.nodes = [];
    state.listError = 'topology store unavailable';
    render(<TopologyPage />);

    expect(screen.getByText('topology store unavailable')).toBeTruthy();
    expect(screen.queryByText('No nodes yet')).toBeNull();
  });

  it('distinguishes an empty topology from a broken one', () => {
    state.nodes = [];
    render(<TopologyPage />);

    expect(screen.getByText('No nodes yet')).toBeTruthy();
    expect(screen.getByText('Add a device and wait a poll cycle.')).toBeTruthy();
  });

  it('surfaces a detail error rather than rendering a blank panel', async () => {
    render(<TopologyPage />);
    state.detail = null;
    state.detailError = 'node fetch failed';
    await userEvent.click(nodeRow('core-01'));

    expect(screen.getByText('node fetch failed')).toBeTruthy();
  });

  it('says a node was not found when the detail comes back empty', async () => {
    render(<TopologyPage />);
    state.detail = null;
    await userEvent.click(nodeRow('core-01'));

    expect(screen.getByText('Node not found.')).toBeTruthy();
  });
});

describe('TopologyPage — the map', () => {
  beforeEach(reset);

  // seed#2700: the page was List + detail under a name that promises a map,
  // so 200 discovered nodes read as a scrollbar. The map is the page's
  // primary answer to "what does this network look like".
  it('draws the discovered nodes and links as a graph', () => {
    render(<TopologyPage />);

    expect(screen.getByTestId('topology-graph')).toBeTruthy();
    expect(screen.getByTestId('topology-graph-node-core')).toBeTruthy();
    expect(screen.getByTestId('topology-graph-link-l1')).toBeTruthy();
  });

  it('drives the same detail panel from a click on the map as from the list', async () => {
    render(<TopologyPage />);

    await userEvent.click(screen.getByTestId('topology-graph-node-core'));

    expect(screen.getByRole('heading', { name: 'core-01' })).toBeTruthy();
  });

  it('keeps the map and the list on one selection', async () => {
    render(<TopologyPage />);
    await userEvent.click(nodeRow('core-01'));

    expect(screen.getByTestId('topology-graph-node-core').getAttribute('aria-pressed')).toBe(
      'true',
    );
  });
});

describe('TopologyPage — the map under a failing backend', () => {
  beforeEach(reset);

  // A map drawn with no edges is the same picture as a network with no
  // edges. The page's whole rule is that it never says something it does
  // not know, so a failed edge read has to say so on the map itself.
  it('says the edges could not be read rather than drawing an edgeless network', () => {
    state.links = [];
    state.linksError = 'edges unavailable';
    render(<TopologyPage />);

    expect(screen.getByTestId('topology-graph-links-error')).toBeTruthy();
    expect(screen.getByText('edges unavailable')).toBeTruthy();
    // The nodes are still known, so the map still draws them.
    expect(screen.getByTestId('topology-graph-node-core')).toBeTruthy();
  });

  it('shows no such warning when the edges simply do not exist yet', () => {
    state.links = [];
    render(<TopologyPage />);

    expect(screen.queryByTestId('topology-graph-links-error')).toBeNull();
  });
});
