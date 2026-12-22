import { createSocket, type Socket } from 'node:dgram';
import type { AddressInfo } from 'node:net';

/**
 * A read-only SNMP v2c agent serving the system group, so a spec can add a
 * device that answers. It speaks just enough BER for seed's poller: GET,
 * GETNEXT and GETBULK over one table of OIDs, with everything outside it
 * reported absent the way a real agent reports a MIB it does not implement.
 */

const TAG = {
  integer: 0x02,
  octets: 0x04,
  oid: 0x06,
  sequence: 0x30,
  timeTicks: 0x43,
  noSuchObject: 0x80,
  endOfMibView: 0x82,
  get: 0xa0,
  getNext: 0xa1,
  response: 0xa2,
  getBulk: 0xa5,
} as const;

function tlv(tag: number, body: Buffer): Buffer {
  const n = body.length;
  const length = n < 0x80 ? [n] : n < 0x100 ? [0x81, n] : [0x82, n >> 8, n & 0xff];
  return Buffer.concat([Buffer.from([tag, ...length]), body]);
}

function unsigned(tag: number, value: number): Buffer {
  const body = Buffer.alloc(5);
  body.writeUInt32BE(value, 1);
  let start = 0;
  // The shortest form that keeps the sign bit clear.
  while (start < 4 && body[start] === 0 && (body[start + 1] ?? 0) < 0x80) {
    start += 1;
  }
  return tlv(tag, body.subarray(start));
}

function encodeOID(oid: string): Buffer {
  const [first = 0, second = 0, ...rest] = oid.split('.').map(Number);
  const bytes = [first * 40 + second];
  for (const arc of rest) {
    const septets = [arc % 128];
    for (let left = Math.floor(arc / 128); left > 0; left = Math.floor(left / 128)) {
      septets.unshift((left % 128) + 128);
    }
    bytes.push(...septets);
  }
  return tlv(TAG.oid, Buffer.from(bytes));
}

function decodeOID(body: Buffer): string {
  const first = body[0] ?? 0;
  const arcs = [Math.min(Math.floor(first / 40), 2)];
  arcs.push(first - (arcs[0] ?? 0) * 40);
  let arc = 0;
  for (const byte of body.subarray(1)) {
    arc = arc * 128 + (byte & 0x7f);
    if (byte < 0x80) {
      arcs.push(arc);
      arc = 0;
    }
  }
  return arcs.join('.');
}

function compareOIDs(a: string, b: string): number {
  const left = a.split('.').map(Number);
  const right = b.split('.').map(Number);
  for (let i = 0; i < Math.min(left.length, right.length); i += 1) {
    const difference = (left[i] ?? 0) - (right[i] ?? 0);
    if (difference !== 0) {
      return difference;
    }
  }
  return left.length - right.length;
}

interface Element {
  tag: number;
  body: Buffer;
}

function elements(data: Buffer): Element[] {
  const found: Element[] = [];
  let at = 0;
  while (at < data.length) {
    const tag = data.readUInt8(at);
    let length = data.readUInt8(at + 1);
    at += 2;
    if (length > 0x80) {
      const size = length - 0x80;
      length = data.readUIntBE(at, size);
      at += size;
    }
    found.push({ tag, body: data.subarray(at, at + length) });
    at += length;
  }
  return found;
}

function element(from: Element[], index: number): Element {
  const found = from[index];
  if (!found) {
    throw new Error(`SNMP request has no element ${index}`);
  }
  return found;
}

const integerOf = (e: Element): number => e.body.readIntBE(0, e.body.length);

export class SnmpAgent {
  static readonly address = '127.0.0.1';
  readonly community = 'e2e-readonly';
  /** What the agent calls itself; seed names the topology node after it. */
  sysName = 'e2e-agent';
  readonly #socket: Socket = createSocket('udp4');

  async start(): Promise<void> {
    this.#socket.on('message', (request, from) => {
      const reply = this.#answer(request);
      if (reply) {
        this.#socket.send(reply, from.port, from.address);
      }
    });
    await new Promise<void>((resolve, reject) => {
      this.#socket.once('error', reject);
      this.#socket.bind(0, SnmpAgent.address, resolve);
    });
  }

  get port(): number {
    return (this.#socket.address() as AddressInfo).port;
  }

  async stop(): Promise<void> {
    await new Promise<void>((resolve) => this.#socket.close(() => resolve()));
  }

  #table(): [string, Buffer][] {
    return [
      ['1.3.6.1.2.1.1.1.0', tlv(TAG.octets, Buffer.from('Seed E2E SNMP agent'))],
      ['1.3.6.1.2.1.1.2.0', encodeOID('1.3.6.1.4.1.8072.3.2.10')],
      ['1.3.6.1.2.1.1.3.0', unsigned(TAG.timeTicks, 360_000)],
      ['1.3.6.1.2.1.1.4.0', tlv(TAG.octets, Buffer.from('e2e'))],
      ['1.3.6.1.2.1.1.5.0', tlv(TAG.octets, Buffer.from(this.sysName))],
      ['1.3.6.1.2.1.1.6.0', tlv(TAG.octets, Buffer.from('loopback'))],
      ['1.3.6.1.2.1.1.7.0', unsigned(TAG.integer, 2)],
    ];
  }

  /** The reply to one request, or null for a community the agent does not know. */
  #answer(request: Buffer): Buffer | null {
    const message = elements(element(elements(request), 0).body);
    const community = element(message, 1);
    if (community.body.toString() !== this.community) {
      return null;
    }
    const pdu = element(message, 2);
    const fields = elements(pdu.body);
    const requestID = element(fields, 0);
    const asked = elements(element(fields, 3).body).map((varbind) =>
      decodeOID(element(elements(varbind.body), 0).body),
    );
    const table = this.#table();
    const answer = (oid: string, value: Buffer): Buffer =>
      tlv(TAG.sequence, Buffer.concat([encodeOID(oid), value]));
    const after = (oid: string): [string, Buffer] | undefined =>
      table.find(([candidate]) => compareOIDs(candidate, oid) > 0);

    let answers: Buffer[];
    if (pdu.tag === TAG.get) {
      answers = asked.map((oid) =>
        answer(
          oid,
          table.find(([known]) => known === oid)?.[1] ?? tlv(TAG.noSuchObject, Buffer.alloc(0)),
        ),
      );
    } else {
      const repetitions = pdu.tag === TAG.getBulk ? integerOf(element(fields, 2)) : 1;
      answers = asked.flatMap((oid) => {
        const rows: Buffer[] = [];
        let at = oid;
        while (rows.length < repetitions) {
          const next = after(at);
          if (!next) {
            rows.push(answer(at, tlv(TAG.endOfMibView, Buffer.alloc(0))));
            break;
          }
          rows.push(answer(...next));
          [at] = next;
        }
        return rows;
      });
    }

    return tlv(
      TAG.sequence,
      Buffer.concat([
        unsigned(TAG.integer, 1),
        tlv(TAG.octets, community.body),
        tlv(
          TAG.response,
          Buffer.concat([
            tlv(TAG.integer, requestID.body),
            unsigned(TAG.integer, 0),
            unsigned(TAG.integer, 0),
            tlv(TAG.sequence, Buffer.concat(answers)),
          ]),
        ),
      ]),
    );
  }
}
