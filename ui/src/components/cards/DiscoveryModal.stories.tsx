import type { Meta, StoryObj } from '@storybook/react-vite';
import { useMemo, useState } from 'react';
import { expect, userEvent, waitFor, within } from 'storybook/test';
import { mockNetworkDiscoveryData } from '../../test/mockData';
import { must } from '../../test/must';
import { atViewport } from '../../test/storybook/layout';
import type { DiscoveredDevice } from '../../types/generated/engine-discovery-response';
import { DiscoveryModal } from './DiscoveryModal';

const meta = {
  title: 'Cards/DiscoveryModal',
  component: DiscoveryModal,
  parameters: { layout: 'fullscreen' },
} satisfies Meta<typeof DiscoveryModal>;

export default meta;

type Story = StoryObj<typeof meta>;

export const WithDevices: Story = {
  args: { isOpen: true, onClose: () => {}, data: null },
  render: () => {
    const [open, setOpen] = useState(true);
    return (
      <DiscoveryModal
        isOpen={open}
        onClose={() => setOpen(false)}
        data={mockNetworkDiscoveryData.withDevices}
        onScan={() => {}}
        onDeepScan={async () => {}}
      />
    );
  },
};

const LONG_VENDOR = 'Hewlett Packard Enterprise Networking';

/** The worst realistic widths: a full IPv6 address, a long OUI vendor, a long hostname. */
function device(i: number): DiscoveredDevice {
  const hex = (n: number): string => n.toString(16).padStart(2, '0');
  return {
    ip: `10.${Math.floor(i / 250)}.${i % 250}.${(i % 200) + 1}`,
    ...(i === 0 ? { ipv6: '2001:0db8:85a3:0000:0000:8a2e:0370:7334' } : {}),
    mac: `f0:9f:c2:${hex(Math.floor(i / 256) % 256)}:${hex(i % 256)}:11`,
    vendor: LONG_VENDOR,
    hostname: `access-switch-${i}.north-campus.corp.example.internal`,
    discoveryMethod: ['arp', 'snmp', 'lldp'],
    lastSeen: new Date().toISOString(),
    isLocal: true,
  };
}

function OpenWithDevices({ count }: { count: number }) {
  const [open, setOpen] = useState(true);
  const data = useMemo(
    () => ({
      devices: Array.from({ length: count }, (_, i) => device(i)),
      status: {
        scanning: false,
        deviceCount: count,
        lastScan: new Date().toISOString(),
        subnet: '10.0.0.0/16',
        localIP: '10.0.0.2',
        interface: 'eth0',
      },
    }),
    [count],
  );
  return (
    <DiscoveryModal
      isOpen={open}
      onClose={() => setOpen(false)}
      data={data}
      onScan={() => {}}
      onDeepScan={async () => {}}
    />
  );
}

function opened(count: number): Pick<Story, 'args' | 'render'> {
  return {
    args: { isOpen: true, onClose: () => {}, data: null },
    render: () => <OpenWithDevices count={count} />,
  };
}

// The modal renders in a portal, outside the canvas.
const screen = within(document.body);

function mountedRows(table: HTMLElement): HTMLElement[] {
  return Array.from(table.querySelectorAll<HTMLElement>('tbody[data-index]'));
}

async function openTable(): Promise<HTMLElement> {
  const table = await screen.findByTestId('discovery-table');
  // The rows must be on screen before anything is measured, or every
  // assertion passes against an empty table.
  await waitFor(() => expect(mountedRows(table).length).toBeGreaterThan(0));
  return table;
}

function scrollBox(table: HTMLElement): HTMLElement {
  return must(table.parentElement, 'the table scroll box');
}

function focusedRowIndex(): number {
  return Number(document.activeElement?.closest('tbody')?.getAttribute('data-index') ?? -1);
}

function insideBox(el: Element, box: Element): boolean {
  const r = el.getBoundingClientRect();
  const b = box.getBoundingClientRect();
  return r.top >= b.top && r.bottom <= b.bottom && r.left >= b.left && r.right <= b.right;
}

/**
 * The table used to be `min-w-[900px]`, so below that it scrolled sideways
 * inside the modal; lower-priority columns now fold into each row's details
 * panel as the modal narrows (#461).
 */
async function expectTableFitsModal(): Promise<void> {
  const table = await openTable();
  const box = scrollBox(table);
  const overflow = Math.max(box.scrollWidth - box.clientWidth, table.scrollWidth - box.clientWidth);
  expect(overflow, 'the table scrolls sideways').toBeLessThanOrEqual(0);
  const dialog = await screen.findByRole('dialog');
  expect(dialog.scrollWidth - dialog.clientWidth, 'the modal scrolls sideways').toBeLessThanOrEqual(
    0,
  );
}

export const FitsAt480: Story = {
  ...opened(12),
  ...atViewport(480),
  play: expectTableFitsModal,
};

export const FitsAt768: Story = {
  ...opened(12),
  ...atViewport(768),
  play: expectTableFitsModal,
};

export const FitsAt1280: Story = {
  ...opened(12),
  ...atViewport(1280),
  play: expectTableFitsModal,
};

export const FitsAt1440: Story = {
  ...opened(12),
  ...atViewport(1440),
  play: expectTableFitsModal,
};

export const FoldedColumnsAtMinimumWidth: Story = {
  ...opened(12),
  ...atViewport(480),
  play: async () => {
    const table = await openTable();
    for (const name of ['MAC', 'Vendor']) {
      await expect(within(table).getByText(name, { selector: 'th *' })).not.toBeVisible();
    }
    await expect(within(table).getByText(device(0).mac)).not.toBeVisible();

    const toggle = must(screen.getAllByTestId('discovery-row-toggle')[0]);
    await userEvent.click(toggle);
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    const summary = must(screen.getAllByTestId('discovery-row-summary')[0]);
    await expect(within(summary).getByText(device(0).mac)).toBeVisible();
    await expect(within(summary).getByText(LONG_VENDOR)).toBeVisible();
  },
};

export const EveryColumnAtFullWidth: Story = {
  ...opened(12),
  ...atViewport(1440),
  play: async () => {
    const table = await openTable();
    for (const name of ['MAC', 'Vendor', 'Discovery', 'Ports', 'CVEs', 'Last Seen']) {
      await expect(within(table).getByRole('columnheader', { name })).toBeVisible();
    }
    // Every device with a hardware address can be classed, so its panel opens
    // at full width too, without repeating a column. Stories render as a
    // viewer, who reads what the class means.
    await userEvent.click(must(screen.getAllByTestId('discovery-row-toggle')[0]));
    await expect(await screen.findByTestId('device-authorization-meaning')).toBeVisible();
    await expect(must(screen.getAllByTestId('discovery-row-summary')[0])).not.toBeVisible();
  },
};

export const SortsAndExpandsFromTheKeyboard: Story = {
  ...opened(12),
  ...atViewport(768),
  play: async () => {
    const table = await openTable();
    const header = within(table).getByRole('columnheader', { name: 'Hostname' });
    await expect(header).toHaveAttribute('aria-sort', 'none');
    must(within(header).getByRole('button')).focus();
    await userEvent.keyboard('{Enter}');
    await expect(header).toHaveAttribute('aria-sort', 'ascending');
    await userEvent.keyboard('{Enter}');
    await expect(header).toHaveAttribute('aria-sort', 'descending');

    const toggle = must(screen.getAllByTestId('discovery-row-toggle')[0]);
    toggle.focus();
    await userEvent.keyboard('{Enter}');
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    await expect(must(screen.getAllByTestId('discovery-row-summary')[0])).toBeVisible();
    await userEvent.keyboard(' ');
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  },
};

export const ShortListMountsEveryRow: Story = {
  ...opened(150),
  ...atViewport(1440),
  play: async () => {
    const table = await openTable();
    expect(mountedRows(table)).toHaveLength(150);
  },
};

export const LongListMountsOnlyTheRowsInView: Story = {
  ...opened(5000),
  ...atViewport(1440),
  play: async () => {
    const table = await openTable();
    expect(mountedRows(table).length, 'a 5,000-device list mounted too many rows').toBeLessThan(60);
    const lastMounted = Number(mountedRows(table).at(-1)?.dataset.index);

    // A row's controls are its Scan button and its details toggle. Tabbing well
    // past the rows mounted at first has to reach rows that were not in the DOM
    // when it started.
    must(
      within(mountedRows(table)[0] as HTMLElement).getByRole('button', { name: 'Scan' }),
    ).focus();
    for (let i = 0; i < 2 * (lastMounted + 10); i++) {
      await userEvent.tab();
    }
    await waitFor(() =>
      expect(
        focusedRowIndex(),
        'focus left the table instead of reaching later rows',
      ).toBeGreaterThan(lastMounted),
    );
    expect(insideBox(must(document.activeElement), scrollBox(table))).toBe(true);
    expect(mountedRows(table).length).toBeLessThan(60);
  },
};

/**
 * Focusing without scrolling leaves the next row unmounted, which is the moment
 * a fast Tab used to hit: native order had nowhere to go inside the table, so
 * the dialog's trap wrapped focus to the Rescan button (seen on WebKit under
 * load).
 */
export const TabCrossesTheEdgeOfTheMountedRows: Story = {
  ...opened(5000),
  ...atViewport(1440),
  play: async () => {
    const table = await openTable();
    const box = scrollBox(table);
    // Scan is a row's first stop and the details toggle its last.
    const lastStop = (row: HTMLElement): HTMLElement =>
      within(row).getByTestId('discovery-row-toggle');
    const firstStop = (row: HTMLElement): HTMLElement =>
      within(row).getByRole('button', { name: 'Scan' });

    const lastIndex = Number(mountedRows(table).at(-1)?.dataset.index);
    lastStop(must(mountedRows(table).at(-1))).focus({ preventScroll: true });
    // Every stop focus makes on the way, not only where it ends: a detour
    // through the Rescan button is announced by a screen reader even when focus
    // then lands on the right row.
    const stops: string[] = [];
    const record = (event: FocusEvent): void => {
      const target = event.target as HTMLElement;
      stops.push(target.closest('tbody[data-index]') ? 'row' : (target.textContent ?? '?'));
    };
    document.addEventListener('focusin', record);
    await userEvent.tab();
    await waitFor(() => expect(focusedRowIndex()).toBe(lastIndex + 1));
    document.removeEventListener('focusin', record);
    expect(insideBox(must(document.activeElement), box)).toBe(true);
    expect(
      stops.filter((stop) => stop !== 'row'),
      'focus stopped outside the rows',
    ).toEqual([]);

    box.scrollTop = 30000;
    // 30,000 px is some 490 rows down; anything short of that is mid-update.
    await waitFor(() => expect(Number(mountedRows(table)[0]?.dataset.index)).toBeGreaterThan(400));
    // Chromium's scroll anchoring used to move the list a second time once the
    // virtualiser had swapped the rows (30,000 px landed near 58,000), and how
    // late that came decided whether the reads below saw the rows before or
    // after it (#2962). Reading the offset lays the page out, so a pending move
    // has landed by then.
    expect(box.scrollTop, 'the list moved again after it was scrolled').toBe(30000);
    const firstIndex = Number(mountedRows(table)[0]?.dataset.index);
    firstStop(must(mountedRows(table)[0])).focus({ preventScroll: true });
    await userEvent.tab({ shift: true });
    await waitFor(() => expect(focusedRowIndex()).toBe(firstIndex - 1));
    expect(insideBox(must(document.activeElement), box)).toBe(true);
  },
};
