// Keeps a debugger on every test page, so that a stuck one can say where it is.
import { writeFileSync } from 'node:fs';

interface Page {
  url: string;
  socket: WebSocket;
}
const pages = new Map<string, Page>();
const out: string[] = [];
writeFileSync('/tmp/sentinel.pid', String(process.pid));
writeFileSync('/tmp/sentinel.out', '');

async function look(): Promise<void> {
  const list = await fetch('http://127.0.0.1:9333/json/list')
    .then((r) => r.json())
    .catch(() => []);
  for (const t of list) {
    if (t.type !== 'page' || pages.has(t.id)) continue;
    const socket = new WebSocket(t.webSocketDebuggerUrl);
    pages.set(t.id, { url: t.url, socket });
    socket.onopen = () => socket.send(JSON.stringify({ id: 1, method: 'Debugger.enable' }));
    socket.onclose = () => pages.delete(t.id);
    socket.onmessage = (event) => {
      const m = JSON.parse(String(event.data));
      if (m.method !== 'Debugger.paused') return;
      out.push(`PAUSED ${t.id}`);
      for (const f of m.params.callFrames.slice(0, 60)) {
        out.push(`   ${f.functionName || '(anonymous)'} ${f.url.replace(/.*node_modules/, '').slice(-110)}:${f.location.lineNumber}`);
      }
      writeFileSync('/tmp/sentinel.out', `${out.join('\n')}\n`);
      socket.send(JSON.stringify({ id: 3, method: 'Debugger.resume' }));
    };
  }
}
process.on('SIGUSR2', () => {
  out.length = 0;
  out.push(`${pages.size} pages under the debugger`);
  writeFileSync('/tmp/sentinel.out', `${out.join('\n')}\n`);
  for (const p of pages.values()) p.socket.send(JSON.stringify({ id: 2, method: 'Debugger.pause' }));
});
setInterval(() => void look(), 150);
