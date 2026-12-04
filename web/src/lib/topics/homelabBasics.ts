// Homelab: what it is, an always-on server, Tailscale (#0765). Logic for three
// guides: homelab-what-is-it (HomelabMachineDemo.svelte),
// homelab-always-on-server (AlwaysOnDemo.svelte) and tailscale-homelab
// (TailnetDemo.svelte). Plain functions, no DOM, no timers; the demos only draw
// what these return. The watts, costs and fits are illustrative; the facts
// follow the sources listed under #0765's Assumptions.

// ------------------------------------------------------------ machines and jobs

export type MachineId = 'pi' | 'minipc' | 'laptop' | 'macmini';
export interface Machine {
  id: MachineId;
  label: string;
  idleW: number;
  capacity: number;
  good: string;
  watch: string;
}

export const MACHINES: readonly Machine[] = [
  {
    id: 'pi',
    label: 'Raspberry Pi 4 or 5',
    idleW: 4,
    capacity: 4,
    good: 'Tiny, silent, cheap and sips power.',
    watch: 'SD cards wear out under constant writes; boot from a USB SSD for a server. No hardware video conversion on a Pi 5.',
  },
  {
    id: 'minipc',
    label: 'Used mini PC',
    idleW: 10,
    capacity: 8,
    good: 'An ex-office mini PC is cheap used, with an SSD, room for more RAM, and an Intel chip that converts video in hardware.',
    watch: 'Check the idle draw before you buy; older or bigger ones can idle at 20 W or more.',
  },
  {
    id: 'laptop',
    label: 'Old laptop',
    idleW: 12,
    capacity: 6,
    good: 'Free if it’s in a drawer, and its battery is a built-in backup power supply for short cuts.',
    watch: 'Set closing the lid to do nothing, and don’t leave an old swollen battery charging unattended.',
  },
  {
    id: 'macmini',
    label: 'Mac mini',
    idleW: 6,
    capacity: 10,
    good: 'Fast, quiet, and Apple-silicon models idle at only a few watts.',
    watch: 'Costs the most to buy; Home Assistant OS needs a virtual machine on a Mac.',
  },
];

export type JobId = 'files' | 'media' | 'transcode' | 'photos' | 'backups' | 'house' | 'health';
export interface Job {
  id: JobId;
  label: string;
  load: number;
  guide?: string;
}

export const JOBS: readonly Job[] = [
  { id: 'files', label: 'Sync files between devices', load: 1, guide: 'syncthing-file-sync' },
  { id: 'media', label: 'Stream films and shows at home', load: 1, guide: 'plex-and-jellyfin' },
  { id: 'transcode', label: 'Stream to old TVs and phones away from home (video conversion)', load: 2 },
  { id: 'photos', label: 'Back up the family’s phone photos', load: 2, guide: 'immich-photo-backup' },
  { id: 'backups', label: 'Back up the house’s computers', load: 1, guide: 'homelab-backups' },
  { id: 'house', label: 'Run Home Assistant', load: 1, guide: 'home-assistant-start' },
  { id: 'health', label: 'Watch every device’s health', load: 1, guide: 'homelab-grafana-health' },
];

export type Fit = 'good' | 'tight' | 'poor';

export function jobFit(m: MachineId, j: JobId): { fit: Fit; note?: string } {
  if (m === 'pi' && j === 'transcode')
    return { fit: 'poor', note: 'A Pi has no hardware video conversion worth relying on; pick files your players can play directly.' };
  if (m === 'pi' && j === 'photos') return { fit: 'tight', note: 'Immich runs on a Pi 5 with 8 GB, but face and search indexing is slow.' };
  if (m === 'macmini' && j === 'house')
    return { fit: 'tight', note: 'Home Assistant OS needs a virtual machine on a Mac; a Pi is the easy path.' };
  if (m === 'laptop' && j === 'transcode')
    return { fit: 'tight', note: 'Depends on the laptop’s age; newer Intel chips convert video in hardware.' };
  return { fit: 'good' };
}

export const DEFAULT_PRICE = 0.4;
export const HOURS_PER_MONTH = 720;

export function parsePrice(raw: string | number | null | undefined): number {
  // A bound number input hands over a number, or null when empty.
  const s = raw == null ? '' : String(raw).trim();
  const n = s === '' ? NaN : Number(s);
  return Number.isFinite(n) && n >= 0.01 && n <= 2 ? n : DEFAULT_PRICE;
}

export function monthlyKWh(watts: number): number {
  return (watts * HOURS_PER_MONTH) / 1000;
}

export function monthlyCost(watts: number, price: number): number {
  return monthlyKWh(watts) * price;
}

export function money(n: number): string {
  return `$${n.toFixed(2)}`;
}

export interface MachinePlan {
  tone: 'good' | 'meh' | 'bad';
  title: string;
  load: number;
  capacity: number;
  notes: string[];
  idleW: number;
  kWhMonth: number;
  costMonth: number;
  costYear: number;
}

export const OVERLOAD_NOTE = 'That’s a lot for one small machine. Split the jobs across two, or pick a bigger one.';

export function machineById(m: MachineId): Machine {
  return MACHINES.find((x) => x.id === m) ?? MACHINES[0];
}

export function machinePlan(m: MachineId, jobs: JobId[], price: number): MachinePlan {
  const mc = machineById(m);
  const picked = JOBS.filter((j) => jobs.includes(j.id));
  const load = picked.reduce((s, j) => s + j.load, 0);
  const fits = picked.map((j) => jobFit(m, j.id));
  const notes = fits.filter((f) => f.fit !== 'good' && f.note).map((f) => f.note as string);
  const over = load > mc.capacity;
  if (over) notes.push(OVERLOAD_NOTE);
  let tone: MachinePlan['tone'];
  let title: string;
  if (fits.some((f) => f.fit === 'poor')) {
    tone = 'bad';
    title = 'Not a good match for this job';
  } else if (fits.some((f) => f.fit === 'tight') || over) {
    tone = 'meh';
    title = 'Doable, but tight';
  } else if (picked.length === 0) {
    tone = 'good';
    title = 'Pick a job or two';
  } else {
    tone = 'good';
    title = 'A comfortable fit';
  }
  const costMonth = monthlyCost(mc.idleW, price);
  return {
    tone,
    title,
    load,
    capacity: mc.capacity,
    notes,
    idleW: mc.idleW,
    kWhMonth: monthlyKWh(mc.idleW),
    costMonth,
    costYear: costMonth * 12,
  };
}

// ------------------------------------------------------------ always-on settings

export type OsId = 'linux' | 'mac' | 'pi';
export const OS_CHOICES: readonly { id: OsId; label: string }[] = [
  { id: 'linux', label: 'Linux on a PC or laptop' },
  { id: 'mac', label: 'macOS on a Mac' },
  { id: 'pi', label: 'Raspberry Pi OS Lite' },
];

export type ServerSetting = 'ssh' | 'nosleep' | 'autostart' | 'reservation' | 'updates';
export interface SettingInfo {
  id: ServerSetting;
  label: string;
  detail: string;
}
export const SERVER_SETTINGS: readonly SettingInfo[] = [
  { id: 'ssh', label: 'Log in over SSH', detail: 'so you never need a screen and keyboard on it' },
  { id: 'nosleep', label: 'Never sleep', detail: 'stays awake with nobody at it' },
  { id: 'autostart', label: 'Start after a power cut', detail: 'turns itself back on when the power returns' },
  { id: 'reservation', label: 'A fixed address', detail: 'a DHCP reservation on the router' },
  { id: 'updates', label: 'Automatic security updates', detail: 'stays patched while you forget about it' },
];

export function builtIn(os: OsId, s: ServerSetting): boolean {
  return os === 'pi' && (s === 'nosleep' || s === 'autostart');
}

const ROUTER_RESERVE = 'Then on the router’s admin page, reserve that address for this machine (DHCP reservation, address reservation or static lease).';
const APT_UPDATES = ['sudo apt install unattended-upgrades', 'sudo dpkg-reconfigure -plow unattended-upgrades'];

const HOW_TO: Record<OsId, Record<ServerSetting, string[]>> = {
  linux: {
    ssh: [
      'sudo apt install openssh-server',
      'ssh you@homelab.local',
      '# The .local name needs avahi-daemon: see A fixed address below',
      '# Ubuntu Server’s and Debian’s installers also offer an SSH server checkbox',
    ],
    nosleep: [
      'sudo systemctl mask sleep.target suspend.target hibernate.target hybrid-sleep.target',
      '# Laptop lid: in /etc/systemd/logind.conf set',
      'HandleLidSwitch=ignore',
      'HandleLidSwitchExternalPower=ignore',
      'HandleLidSwitchDocked=ignore',
      'sudo systemctl restart systemd-logind',
    ],
    autostart: [
      'In the BIOS/UEFI setup (a key such as F1, F2 or Del at power-on),',
      'find Restore on AC Power Loss or After Power Loss and set it to Power On.',
      'The name varies by maker. A laptop’s battery rides out short cuts.',
    ],
    reservation: [
      '# Find its address',
      'hostname -I',
      ROUTER_RESERVE,
      '# For the .local name',
      'sudo apt install avahi-daemon',
    ],
    updates: [...APT_UPDATES, '# Ubuntu Server has it on already'],
  },
  mac: {
    ssh: ['System Settings > General > Sharing > Remote Login', 'ssh you@mac-mini.local'],
    nosleep: [
      'System Settings > Energy > turn on',
      'Prevent automatic sleeping when the display is off',
      '(on a MacBook: Battery > Options > Prevent automatic sleeping on power adapter',
      'when the display is off; leave the lid open, as a closed MacBook sleeps',
      'unless an external display is connected)',
    ],
    autostart: [
      'System Settings > Energy > Start up automatically after a power failure',
      'On a 2024 or later Mac mini with macOS 26.5 or later:',
      'Start up when power is connected > After power failure (or Always)',
    ],
    reservation: [
      '# Find its address (Wi-Fi may be en1 on some Macs)',
      'ipconfig getifaddr en0',
      ROUTER_RESERVE,
      '# macOS already answers to its .local name',
    ],
    updates: [
      'System Settings > General > Software Update > Automatic updates:',
      'turn on Install Security Responses and system files',
    ],
  },
  pi: {
    ssh: ['Turn on SSH in Raspberry Pi Imager before flashing', 'ssh you@mypi.local'],
    nosleep: ['Built in: Raspberry Pi OS Lite never sleeps'],
    autostart: ['Built in: a Pi starts whenever power arrives'],
    reservation: ['# Find its address', 'hostname -I', ROUTER_RESERVE, '# Raspberry Pi OS already answers to .local'],
    updates: [...APT_UPDATES],
  },
};

export function howTo(os: OsId, s: ServerSetting): string[] {
  return HOW_TO[os][s];
}

export type ServerEvent = 'fix' | 'night' | 'power' | 'router' | 'away';
export const SERVER_EVENTS: readonly { id: ServerEvent; label: string; needs: ServerSetting }[] = [
  { id: 'fix', label: 'Something needs fixing', needs: 'ssh' },
  { id: 'night', label: 'Nobody uses it overnight', needs: 'nosleep' },
  { id: 'power', label: 'A power cut', needs: 'autostart' },
  { id: 'router', label: 'The router restarts', needs: 'reservation' },
  { id: 'away', label: 'A month away', needs: 'updates' },
];

export interface EventOutcome {
  ok: boolean;
  tone: 'good' | 'bad';
  title: string;
  story: string;
  server: 'awake' | 'asleep' | 'off';
  address: string;
  pending: number;
}

export const HOME_ADDRESS = '192.168.1.50';
export const MOVED_ADDRESS = '192.168.1.73';

export const ALL_ON: Record<ServerSetting, boolean> = {
  ssh: true,
  nosleep: true,
  autostart: true,
  reservation: true,
  updates: true,
};

export function settingOn(os: OsId, on: Record<ServerSetting, boolean>, s: ServerSetting): boolean {
  return on[s] || builtIn(os, s);
}

export function eventOutcome(os: OsId, on: Record<ServerSetting, boolean>, ev: ServerEvent): EventOutcome {
  const needs = SERVER_EVENTS.find((e) => e.id === ev)?.needs ?? 'ssh';
  const ok = settingOn(os, on, needs);
  const base = { ok, tone: ok ? ('good' as const) : ('bad' as const), server: 'awake' as const, address: HOME_ADDRESS, pending: 0 };
  if (ok) {
    switch (ev) {
      case 'fix':
        return { ...base, title: 'Fixed from the sofa', story: 'You ssh in from your laptop and fix it without getting up.' };
      case 'night':
        return { ...base, title: 'Still awake at 3 a.m.', story: 'Nobody touched it all night, and it still answers: the backups ran and the films are ready.' };
      case 'power': {
        const pi = os === 'pi' ? ' A Pi needs nobody to press a button; it starts whenever power arrives.' : '';
        return { ...base, title: 'Back on by itself', story: `When the power came back, it started up again with nobody there.${pi}` };
      }
      case 'router':
        return { ...base, title: 'Same address as before', story: `The router handed it ${HOME_ADDRESS} again, so every bookmark and app still finds it.` };
      case 'away':
        return { ...base, title: 'Patched while you were gone', story: 'Security fixes installed themselves while you were away.' };
    }
  }
  switch (ev) {
    case 'fix':
      return { ...base, title: 'Carry a screen and keyboard to it', story: 'With no SSH you can’t log in from another computer, so you have to plug a screen and keyboard into it.' };
    case 'night':
      return {
        ...base,
        server: 'asleep',
        title: 'Asleep, so nothing answers',
        story: 'With nobody at it, it went to sleep: the films, photos and backups stop until someone presses a key.',
      };
    case 'power':
      return { ...base, server: 'off', title: 'Still off when the power came back', story: 'It waits for someone to press its button.' };
    case 'router':
      return {
        ...base,
        address: MOVED_ADDRESS,
        title: 'It moved to a new address',
        story: `The router handed it ${MOVED_ADDRESS}, so bookmarks and apps pointing at .50 break. Its .local name still works on the home network.`,
      };
    case 'away':
      return { ...base, pending: 23, title: 'Weeks of security fixes waiting', story: 'It kept running, unpatched, with 23 security updates waiting.' };
  }
}

// ------------------------------------------------------------ tailnet

export type ReachMode = 'none' | 'forward' | 'tailscale';
export const REACH_MODES: readonly { id: ReachMode; label: string }[] = [
  { id: 'none', label: 'Nothing set up' },
  { id: 'forward', label: 'Port forwarding' },
  { id: 'tailscale', label: 'Tailscale' },
];

export type LinkId = 'phone-media' | 'phone-house' | 'laptop-ssh' | 'stranger-media' | 'stranger-ssh';
export interface NetLink {
  id: LinkId;
  from: 'phone' | 'laptop' | 'stranger';
  to: 'server' | 'pi';
  label: string;
  service: string;
  port: number;
  yours: boolean;
}

export const NET_LINKS: readonly NetLink[] = [
  { id: 'phone-media', from: 'phone', to: 'server', label: 'Phone on cellular → films on the home server', service: 'Jellyfin', port: 8096, yours: true },
  { id: 'phone-house', from: 'phone', to: 'pi', label: 'Phone on cellular → Home Assistant on the Pi', service: 'Home Assistant', port: 8123, yours: true },
  { id: 'laptop-ssh', from: 'laptop', to: 'pi', label: 'Laptop in a café → SSH to the Pi', service: 'SSH', port: 22, yours: true },
  { id: 'stranger-media', from: 'stranger', to: 'server', label: 'A stranger on the internet → the home server', service: 'Jellyfin', port: 8096, yours: false },
  { id: 'stranger-ssh', from: 'stranger', to: 'pi', label: 'A stranger on the internet → the Pi’s SSH', service: 'SSH', port: 22, yours: false },
];

export const FORWARDED_PORTS: readonly number[] = [8096, 22];
export const HOME_PUBLIC_IP = '203.0.113.7';

export interface LinkResult {
  works: boolean;
  exposed: boolean;
  address: string;
  note: string;
}

function linkById(id: LinkId): NetLink {
  return NET_LINKS.find((l) => l.id === id) ?? NET_LINKS[0];
}

function addressFor(host: string, l: NetLink): string {
  return l.port === 22 ? `ssh you@${host}` : `http://${host}:${l.port}`;
}

export function linkResult(mode: ReachMode, id: LinkId): LinkResult {
  const l = linkById(id);
  if (mode === 'none') {
    return { works: false, exposed: false, address: '—', note: 'Nothing on the router is open and nothing else is set up, so nothing from outside gets in.' };
  }
  if (mode === 'forward') {
    const open = FORWARDED_PORTS.includes(l.port);
    const address = addressFor(HOME_PUBLIC_IP, l);
    if (!open) return { works: false, exposed: false, address: '—', note: 'Every service needs its own hole in the router; this one has none.' };
    if (!l.yours)
      return {
        works: true,
        exposed: true,
        address,
        note:
          l.port === 22
            ? 'Anyone can reach the SSH login, and bots try passwords on it all day.'
            : 'Anyone can reach the login page, and bots try passwords on it all day.',
      };
    return { works: true, exposed: false, address, note: `It works, through port ${l.port} opened on the router to the whole internet.` };
  }
  if (!l.yours) return { works: false, exposed: false, address: '—', note: 'Not on your tailnet, and the router has nothing open to find.' };
  return { works: true, exposed: false, address: addressFor(l.to, l), note: `Reached over your tailnet by its MagicDNS name, ${l.to}.` };
}

export interface ModeSummary {
  tone: 'good' | 'meh' | 'bad';
  title: string;
  body: string;
  openPorts: number[];
}

export function modeSummary(mode: ReachMode): ModeSummary {
  if (mode === 'none')
    return { tone: 'meh', title: 'Safe, but nothing reaches home from outside', body: 'Your services work at home only. Away from home, your phone and laptop can’t reach them.', openPorts: [] };
  if (mode === 'forward')
    return {
      tone: 'bad',
      title: 'It works, but the whole internet can knock',
      body: 'The router forwards films (8096) and SSH (22) to the internet. Your devices get in, and so can anyone who finds the address.',
      openPorts: [...FORWARDED_PORTS],
    };
  return {
    tone: 'good',
    title: 'Your devices connect; the internet sees nothing open',
    body: 'Every device on your tailnet reaches home by name, and the router keeps every port closed.',
    openPorts: [],
  };
}
