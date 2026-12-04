// Homelab guides (#0760): logic for the Grafana health dashboard demo and the
// Claude helper demo. No DOM, no timers. Temperatures are degrees C inside and
// always shown through formatTemp, never as a typed literal.
import { formatTemp, type TempUnit } from '../temperature';

// ------------------------------------------------------- health dashboard

export type MachineId = 'pi' | 'minipc' | 'mac';

export interface Machine {
  id: MachineId;
  name: string;
  job: string;
  collector: string;
  online: boolean;
  diskPct: number;
  tempC: number | null;
  cpuPct: number;
  memPct: number;
  uptimeDays: number;
}

export const START_MACHINES: readonly Machine[] = [
  {
    id: 'pi',
    name: 'Raspberry Pi 4',
    job: 'Home Assistant',
    collector: 'Home Assistant System Monitor',
    online: true,
    diskPct: 41,
    tempC: 52,
    cpuPct: 12,
    memPct: 38,
    uptimeDays: 23,
  },
  { id: 'minipc', name: 'Mini PC', job: 'Media and photos', collector: 'node_exporter', online: true, diskPct: 62, tempC: 48, cpuPct: 20, memPct: 55, uptimeDays: 41 },
  { id: 'mac', name: 'Mac mini', job: 'Backups', collector: 'node_exporter', online: true, diskPct: 70, tempC: null, cpuPct: 8, memPct: 47, uptimeDays: 12 },
];

export const DISK_WARN = 80;
export const DISK_ALERT = 90;
export const TEMP_WARN_C = 70;
export const TEMP_ALERT_C = 80;

export type PanelStatus = 'ok' | 'warn' | 'alert' | 'down';

export function panelStatus(m: Machine): PanelStatus {
  if (!m.online) return 'down';
  const t = m.tempC ?? -Infinity;
  if (m.diskPct >= DISK_ALERT || t >= TEMP_ALERT_C) return 'alert';
  if (m.diskPct >= DISK_WARN || t >= TEMP_WARN_C) return 'warn';
  return 'ok';
}

export interface Alert {
  machine: MachineId;
  kind: 'down' | 'disk' | 'temp';
}

/** Warnings colour a panel but send nothing: alert only on what bites. */
export function alerts(ms: readonly Machine[]): Alert[] {
  const out: Alert[] = [];
  for (const m of ms) {
    if (!m.online) {
      out.push({ machine: m.id, kind: 'down' });
      continue;
    }
    if (m.diskPct >= DISK_ALERT) out.push({ machine: m.id, kind: 'disk' });
    if (m.tempC !== null && m.tempC >= TEMP_ALERT_C) out.push({ machine: m.id, kind: 'temp' });
  }
  return out;
}

export function alertText(a: Alert, ms: readonly Machine[], unit: TempUnit): string {
  const m = ms.find((x) => x.id === a.machine)!;
  if (a.kind === 'down') return `${m.name} has gone quiet: no data for 5 minutes.`;
  if (a.kind === 'disk') return `${m.name}: disk ${m.diskPct}% full.`;
  return `${m.name} is running hot: ${formatTemp(m.tempC ?? 0, unit)}.`;
}

export const QUERIES: { disk: string; down: string } = {
  disk: '100 * (1 - node_filesystem_avail_bytes{mountpoint="/"} / node_filesystem_size_bytes{mountpoint="/"})',
  down: 'up == 0',
};

// ----------------------------------------------------------- Claude helper

export type RequestId = 'disk' | 'reboot' | 'updates';

export const REQUESTS: readonly { id: RequestId; ask: string }[] = [
  { id: 'disk', ask: 'Which of my machines is lowest on disk space?' },
  { id: 'reboot', ask: 'Why did the Pi reboot last night?' },
  { id: 'updates', ask: 'Is everything up to date?' },
];

export interface ClaudeStep {
  kind: 'read' | 'change';
  via: 'SSH' | 'Home Assistant';
  text: string;
  command: string | null;
  done: string;
}

const read = (via: ClaudeStep['via'], text: string, command: string | null): ClaudeStep => ({ kind: 'read', via, text, command, done: '' });
const change = (via: ClaudeStep['via'], text: string, command: string | null, done = ''): ClaudeStep => ({
  kind: 'change',
  via,
  text,
  command,
  done,
});

/** Illustrative plans; the demo says so. */
export const PLANS: Record<RequestId, { steps: ClaudeStep[]; answer: string }> = {
  disk: {
    steps: [
      read('SSH', 'Check free space on the mini PC and the Mac mini', 'df -h /'),
      read('Home Assistant', 'Read the Pi’s disk sensor from System Monitor', null),
      read('SSH', 'See what is using the mini PC’s disk', 'docker system df'),
      change('SSH', 'Delete unused Docker images on the mini PC', 'docker image prune -a', 'Freed space on the mini PC: unused images are gone.'),
    ],
    answer: 'The mini PC is lowest, at 91%, and most of that is old Docker images.',
  },
  reboot: {
    steps: [
      read('SSH', 'List recent boots', 'journalctl --list-boots'),
      read('SSH', 'Read the end of the previous boot’s log', 'journalctl -b -1 -e'),
      read('SSH', 'Ask the firmware about power', 'vcgencmd get_throttled'),
    ],
    answer:
      'throttled=0x50005: the Pi is short of power and has been throttling. It needs a better power supply; there is nothing to change in software.',
  },
  updates: {
    steps: [
      read('SSH', 'List waiting updates on the mini PC', 'apt list --upgradable'),
      read('Home Assistant', 'Read Home Assistant’s update entities', null),
      read('SSH', 'List waiting updates on the Mac mini', 'softwareupdate --list'),
      change('SSH', 'Install the mini PC’s updates', 'sudo apt update && sudo apt upgrade'),
      change('Home Assistant', 'Install the Home Assistant update (after a backup)', null),
    ],
    answer: 'The mini PC has 14 package updates and Home Assistant has one update; the Mac mini is up to date.',
  },
};

export type Decision = 'waiting' | 'approved' | 'declined';

export function runRequest(
  id: RequestId,
  decisions: Record<number, Decision>,
): { rows: { step: ClaudeStep; status: 'ran' | 'waiting' | 'done' | 'skipped'; note: string }[]; waiting: number; summary: string } {
  const plan = PLANS[id];
  const rows = plan.steps.map((step, i) => {
    if (step.kind === 'read') return { step, status: 'ran' as const, note: 'Ran right away.' };
    const d = decisions[i] ?? 'waiting';
    if (d === 'approved') return { step, status: 'done' as const, note: step.done || 'Done.' };
    if (d === 'declined') return { step, status: 'skipped' as const, note: 'Skipped: nothing was changed.' };
    return { step, status: 'waiting' as const, note: 'Waits for your yes.' };
  });
  const waiting = rows.filter((r) => r.status === 'waiting').length;
  return { rows, waiting, summary: waiting > 0 ? `${waiting} change(s) waiting for your approval.` : plan.answer };
}
