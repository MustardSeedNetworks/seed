import { execSync } from 'node:child_process';

// Asks Chrome's own debugger what each test page is doing during a stall.
interface Target {
  type: string;
  url: string;
  webSocketDebuggerUrl: string;
}
type Reply = Record<string, unknown>;

const inPage = `(async () => {
  const probe = (w) => Promise.race([
    Promise.all([
      new Promise((r) => w.setTimeout(() => r('timer'), 50)),
      Promise.race([new Promise((r) => w.requestAnimationFrame(() => r('raf'))), new Promise((r) => setTimeout(() => r('NO raf in 2s'), 2000))]),
    ]),
    new Promise((r) => setTimeout(() => r('NO timer in 3s'), 3000)),
  ]);
  const frames = [...document.querySelectorAll('iframe')];
  return JSON.stringify({
    visible: document.visibilityState, size: [innerWidth, innerHeight], top: await probe(window),
    frames: await Promise.all(frames.map(async (f) => {
      const w = f.contentWindow;
      const cur = w.__vitest_worker__?.current;
      return {
        src: f.src.slice(-160), size: [w.innerWidth, w.innerHeight], ready: w.document.readyState,
        test: cur && [cur.name, cur.result?.state, cur.result?.startTime && Date.now() - cur.result.startTime],
        alive: await probe(w), buttons: [...w.document.querySelectorAll('button')].slice(0, 6).map((b) => b.textContent.slice(0, 30) + (b.disabled ? ' (disabled)' : '')),
        text: w.document.body.innerText.slice(0, 500),
        animations: w.document.getAnimations().map((a) => a.playState + ' ' + (a.animationName ?? a.transitionProperty)).slice(0, 10),
      };
    })),
  });
})()`;

async function ask(target: Target): Promise<void> {
  const socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((done, failed) => {
    socket.onopen = done;
    socket.onerror = failed;
  });
  let id = 0;
  const waiting = new Map<number, (r: Reply) => void>();
  socket.onmessage = (event) => {
    const m = JSON.parse(String(event.data));
    if (m.id) waiting.get(m.id)?.(m);
  };
  const call = (method: string, params: Reply, ms: number): Promise<Reply> =>
    new Promise((done) => {
      id += 1;
      waiting.set(id, done);
      setTimeout(() => done({ TIMEOUT: `${method} after ${ms} ms` }), ms);
      socket.send(JSON.stringify({ id, method, params }));
    });
  console.log(`== ${target.type} ${target.url.slice(0, 160)}`);
  const quick = await call('Runtime.evaluate', { expression: '1+1' }, 3000);
  if (!quick.TIMEOUT) {
    console.log('main thread answers');
    console.log(JSON.stringify(await call('Runtime.evaluate', { expression: inPage, awaitPromise: true, returnByValue: true }, 9000)));
  } else {
    console.log('MAIN THREAD STUCK', JSON.stringify(quick));
    socket.send(JSON.stringify({ id: 9001, method: 'Runtime.terminateExecution' }));
    await new Promise((r) => setTimeout(r, 2000));
    const after = await call('Runtime.evaluate', { expression: '2+2' }, 3000);
    console.log(after.TIMEOUT ? 'still stuck after ending its script: not a script loop' : 'ANSWERS after ending its script: a script loop');
  }
  console.log('metrics', JSON.stringify(await call('Browser.getWindowForTarget', {}, 3000)));
  socket.close();
}

const sh = (c: string): string => {
  try {
    return execSync(c, { encoding: 'utf8', timeout: 45_000, maxBuffer: 1 << 26 });
  } catch (e) {
    return `FAILED ${String(e)}`;
  }
};
console.log(sh("ps -eo pid,stat,pcpu,time,args | grep chrome-headless | grep -vE 'grep' | sort -n | tail -14 | sed -E 's/--(no-sandbox|disable|enable|field|variations)[^ ]*//g' | cut -c1-230"));
const pids = sh("ps -eo pid,stat,args | grep -E '[c]hrome-headless-shell.*(type=renderer|type=gpu-process|remote-debugging-port)' | grep -v ' Z' | awk '{print $1}'").trim().split('\n');
for (const pid of pids) {
  const kind = sh(`tr '\\0' ' ' < /proc/${pid}/cmdline | grep -oE 'type=[a-z-]+' | head -1 || true`).trim() || 'browser';
  console.log(`---- ${pid} ${kind}`);
  console.log(sh(`for t in /proc/${pid}/task/*; do echo "$(basename $t) $(cat $t/comm) | $(cat $t/wchan 2>/dev/null) | $(cut -d' ' -f3,14,15 $t/stat 2>/dev/null)"; done`));
  console.log(sh(`gdb -p ${pid} -batch -ex 'set pagination off' -ex 'thread apply all bt 30' 2>/dev/null | grep -E '^(Thread|#)' | sed 's#^#  #' | cut -c1-170 | head -260`));
}
const targets: Target[] = await (await fetch('http://127.0.0.1:9333/json/list')).json();
console.log(`${targets.length} targets`);
await Promise.race([Promise.allSettled(targets.map(ask)), new Promise((r) => setTimeout(r, 40_000))]);
process.exit(0);
