import type { Meta, StoryObj } from '@storybook/react-vite';
import { useState } from 'react';
import { expect, userEvent, within } from 'storybook/test';
import type { TopologyLink, TopologyNode } from '../types/generated/topology-node-detail-response';
import { TopologyGraph } from './TopologyGraph';

/**
 * The map is where the a11y gate earns its keep: every node is a control, so
 * each one needs a name, a focus ring and a target big enough to hit. These
 * stories put a real-shaped fixture in front of axe.
 */
const meta = {
  title: 'Archetypes/TopologyGraph',
  component: TopologyGraph,
  parameters: { layout: 'padded' },
} satisfies Meta<typeof TopologyGraph>;

export default meta;

type Story = StoryObj<typeof meta>;

function node(id: string, label: string, deviceType: string): TopologyNode {
  return {
    id,
    clientId: 'default',
    identityHash: id,
    displayName: label,
    deviceType,
    chassisId: '',
    sysName: label,
    primaryMac: '',
    primaryIp: '',
    firstSeen: '',
    lastSeen: '2026-09-17T06:00:00Z',
    metadata: {},
  };
}

function link(id: string, source: string, target: string, linkType: string): TopologyLink {
  return {
    id,
    sourceNodeId: source,
    targetNodeId: target,
    sourceInterface: '',
    targetInterface: '',
    linkType,
    status: 'up',
    speedMbps: 1000,
    utilizationPct: 0,
    firstSeen: '',
    lastSeen: '2026-09-17T06:00:00Z',
    evidence: {},
  };
}

const nodes: TopologyNode[] = [
  node('edge-01', 'edge-01', 'router'),
  node('fw-01', 'fw-01', 'firewall'),
  node('wlc-01', 'wlc-01', 'wireless-controller'),
  node('acc-01', 'acc-01', 'switch'),
  node('acc-02', 'acc-02', 'switch'),
  node('ap-01', 'ap-01', 'access-point'),
  node('ap-02', 'ap-02', 'access-point'),
  node('srv-01', 'srv-01', 'server'),
  node('ws-114', 'ws-114', 'unknown'),
];

const links: TopologyLink[] = [
  link('l1', 'edge-01', 'fw-01', 'lldp'),
  link('l2', 'fw-01', 'acc-01', 'lldp'),
  link('l3', 'acc-01', 'acc-02', 'cdp'),
  link('l4', 'acc-01', 'wlc-01', 'lldp'),
  link('l5', 'acc-02', 'ap-01', 'lldp'),
  link('l6', 'acc-02', 'ap-02', 'lldp'),
  link('l7', 'acc-01', 'srv-01', 'fdb'),
  link('l8', 'acc-02', 'ws-114', 'fdb'),
];

export const Default: Story = {
  args: { nodes, links, linksError: null, selectedId: '', onSelect: () => {} },
};

export const Selected: Story = {
  args: { nodes, links, linksError: null, selectedId: 'acc-01', onSelect: () => {} },
};

export const LinksUnavailable: Story = {
  args: {
    nodes,
    links: [],
    linksError: 'Failed to load links',
    selectedId: '',
    onSelect: () => {},
  },
};

export const Empty: Story = {
  args: { nodes: [], links: [], linksError: null, selectedId: '', onSelect: () => {} },
};

const PHONE_WIDTH = 390;

/** A core, access switches with three APs each, servers and a floor of
 * endpoints: the ~250-device size the demo packs settled on. */
function hospital(): { nodes: TopologyNode[]; links: TopologyLink[] } {
  const all: TopologyNode[] = [node('core-01', 'core-01', 'router')];
  const edges: TopologyLink[] = [];
  for (let i = 0; i < 16; i++) {
    const sw = `acc-${String(i).padStart(2, '0')}`;
    all.push(node(sw, sw, 'switch'));
    edges.push(link(`l-${sw}`, 'core-01', sw, 'lldp'));
    for (let a = 0; a < 3; a++) {
      all.push(node(`${sw}-ap-${a}`, `${sw}-ap-${a}`, 'access-point'));
      edges.push(link(`l-${sw}-ap-${a}`, sw, `${sw}-ap-${a}`, 'lldp'));
    }
  }
  for (let e = 0; e < 190; e++) {
    const host = `ws-${String(e).padStart(3, '0')}`;
    all.push(node(host, host, 'unknown'));
    edges.push(link(`l-${host}`, `acc-${String(e % 16).padStart(2, '0')}`, host, 'fdb'));
  }
  return { nodes: all, links: edges };
}

/**
 * On a phone 250 nodes are laid out in the width there is and scroll down in the
 * map's own frame. Labels stay readable, nodes stay big enough to tap, and the
 * page never scrolls sideways.
 */
export const HospitalOnAPhone: Story = {
  args: { ...hospital(), linksError: null, selectedId: '', onSelect: () => {} },
  render: (args) => {
    const [selectedId, setSelectedId] = useState('');
    return (
      <div data-testid="phone" style={{ width: PHONE_WIDTH, overflowX: 'auto' }}>
        <TopologyGraph {...args} selectedId={selectedId} onSelect={setSelectedId} />
      </div>
    );
  },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    const phone = canvas.getByTestId('phone');
    const graph = canvas.getByTestId('topology-graph');
    expect(graph.getBoundingClientRect().width).toBeLessThanOrEqual(PHONE_WIDTH);
    expect(phone.scrollWidth).toBeLessThanOrEqual(phone.clientWidth);
    expect(canvasElement.querySelectorAll('[data-testid^="topology-graph-node-"]')).toHaveLength(
      args.nodes.length,
    );

    const target = canvas.getByTestId('topology-graph-node-acc-00');
    const label = within(target).getByText('acc-00');
    const scale = label.getBoundingClientRect().width / label.offsetWidth;
    const fontSize = Number.parseFloat(getComputedStyle(label).fontSize);
    expect(scale * fontSize, 'the 12px label is drawn smaller').toBeGreaterThanOrEqual(11.9);
    const { width, height } = target.getBoundingClientRect();
    expect(Math.min(width, height), 'the node is too small to tap').toBeGreaterThanOrEqual(43.5);

    await userEvent.click(target);
    expect(canvas.getByTestId('topology-graph-selected')).toHaveTextContent('acc-00');
  },
};
