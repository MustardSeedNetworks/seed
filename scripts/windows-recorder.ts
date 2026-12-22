// Saves evidence from a Windows CI job while it runs, by uploading it as an
// artifact every few seconds (seed#4327, stem#2525).
//
// The hang takes the whole machine out of reach: the job's log is lost, step
// limits do not fire and `if: failure()` steps never run, so what is not off
// the machine before the hang is gone. After a normal finish the job writes
// `keep` or `drop` to the stop file; `drop` deletes the records, so records
// that remain belong to a failed or hung job.
import { DefaultArtifactClient } from '@actions/artifact';
import { execFile } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { promisify } from 'node:util';

const [root, productLogs] = process.argv.slice(2);
const temp = process.env.RUNNER_TEMP;
const attempt = process.env.GITHUB_RUN_ATTEMPT;
if (!root || !productLogs || !temp || !attempt) {
  throw new Error('usage: windows-recorder.ts <dir> <product log dir>, inside a workflow job');
}

const stopFile = path.join(root, 'stop');
const snapshot = path.join(root, 'snapshot');
const client = new DefaultArtifactClient();
const exec = promisify(execFile);
const uploaded: string[] = [];

const commands: Record<string, [string, string[]]> = {
  'processes.txt': ['tasklist.exe', ['/svc']],
  'services.txt': ['sc.exe', ['queryex', 'type=', 'service', 'state=', 'all']],
  'events-system.txt': ['wevtutil.exe', ['qe', 'System', '/c:80', '/rd:true', '/f:text']],
  'events-application.txt': ['wevtutil.exe', ['qe', 'Application', '/c:80', '/rd:true', '/f:text']],
};

async function runInto(file: string, [command, args]: [string, string[]]): Promise<void> {
  const text = await exec(command, args, { timeout: 10_000, maxBuffer: 16 * 1024 * 1024 }).then(
    (r) => r.stdout,
    (e: unknown) => `FAILED ${String(e)}\n`,
  );
  fs.writeFileSync(path.join(snapshot, file), text);
}

function copyLogs(from: string): void {
  if (!fs.existsSync(from)) return;
  for (const file of fs.readdirSync(from)) {
    try {
      // Not copyFileSync: CopyFile keeps writers out while it runs, which made
      // msiexec fail to open its own log. A plain read shares the file.
      fs.writeFileSync(path.join(snapshot, file), fs.readFileSync(path.join(from, file)));
    } catch (e) {
      console.log(`${file} not read this time: ${String(e)}`);
    }
  }
}

async function record(): Promise<void> {
  fs.rmSync(snapshot, { recursive: true, force: true });
  fs.mkdirSync(snapshot, { recursive: true });
  fs.writeFileSync(path.join(snapshot, 'time.txt'), new Date().toISOString());
  copyLogs(path.join(temp as string, 'msi-logs'));
  copyLogs(productLogs);
  await Promise.all(Object.entries(commands).map(([file, command]) => runInto(file, command)));
  const name = `windows-installer-record-${attempt}-${String(uploaded.length).padStart(3, '0')}`;
  const files = fs.readdirSync(snapshot).map((f) => path.join(snapshot, f));
  uploaded.push(name);
  await client.uploadArtifact(name, files, snapshot, { retentionDays: 14 });
}

while (!fs.existsSync(stopFile)) {
  const started = Date.now();
  await record().catch((e: unknown) => console.log(`record failed: ${String(e)}`));
  // GitHub takes 500 artifacts per job; 3 s apart stays under it for 25 min.
  await sleep(Math.max(0, 3000 - (Date.now() - started)));
}
if (fs.readFileSync(stopFile, 'utf8').trim() === 'drop') {
  for (const name of uploaded) {
    await client.deleteArtifact(name).catch((e: unknown) => console.log(`${name} not deleted: ${String(e)}`));
  }
}
fs.writeFileSync(path.join(root, 'stopped'), '');
