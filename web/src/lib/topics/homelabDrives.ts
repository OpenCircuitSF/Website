// Homelab drive health guide (#0769): what a drive's SMART readings say, what
// smartctl prints, and when Home Assistant should warn your phone. Plain
// functions: no DOM, no timers, no Math.random. Every reading is simulated.
// The healthy / watch / replace lines are this guide's rule of thumb, not a
// standard; Scrutiny and each drive maker draw their own.

export type DriveKind = 'sata' | 'nvme' | 'usb' | 'sd';
export type Verdict = 'healthy' | 'watch' | 'replace' | 'unknown';

export interface SataReadings {
  reallocated: number; // attribute 5, raw value
  pending: number; // attribute 197, raw value
  uncorrectable: number; // attribute 198, raw value
  rising: boolean; // attribute 5 went up since last week
}

export interface NvmeReadings {
  percentUsed: number;
  availableSpare: number;
  mediaErrors: number;
  criticalWarning: boolean; // the reliability-degraded bit
}

export interface Assessment {
  verdict: Verdict;
  title: string;
  reasons: string[];
  next: string;
  alert: string | null;
  phone: string;
}

export const DRIVE_KINDS: readonly { id: DriveKind; label: string; note: string }[] = [
  { id: 'sata', label: 'Hard drive or SATA SSD', note: 'Keeps numbered SMART attributes. Three matter most: 5, 197 and 198.' },
  { id: 'nvme', label: 'NVMe SSD', note: 'Keeps an NVMe health log: wear, spare blocks, errors and a critical warning.' },
  { id: 'usb', label: 'Drive in a USB case', note: 'Many USB cases don’t pass SMART through, so the computer sees nothing.' },
  { id: 'sd', label: 'Raspberry Pi SD card', note: 'SD cards report almost nothing about their own health.' },
];

export const SPARE_THRESHOLD = 10;
export const SPARE_WATCH = 20;
export const WEAR_WATCH = 80;
export const REALLOCATED_REPLACE = 100;

export const START_SATA: SataReadings = { reallocated: 0, pending: 0, uncorrectable: 0, rising: false };
export const START_NVME: NvmeReadings = { percentUsed: 3, availableSpare: 100, mediaErrors: 0, criticalWarning: false };

export const PRESETS: readonly { label: string; verdict: Verdict; sata: SataReadings; nvme: NvmeReadings }[] = [
  { label: 'Healthy', verdict: 'healthy', sata: START_SATA, nvme: START_NVME },
  {
    label: 'Worth watching',
    verdict: 'watch',
    sata: { reallocated: 8, pending: 0, uncorrectable: 0, rising: false },
    nvme: { percentUsed: 85, availableSpare: 100, mediaErrors: 0, criticalWarning: false },
  },
  {
    label: 'Failing',
    verdict: 'replace',
    sata: { reallocated: 8, pending: 4, uncorrectable: 0, rising: true },
    nvme: { percentUsed: 40, availableSpare: 5, mediaErrors: 2, criticalWarning: false },
  },
];

export const VERDICT_WORD: Record<Verdict, string> = { healthy: 'healthy', watch: 'watch it', replace: 'replace', unknown: 'no data' };

const TITLES: Record<Verdict, string> = { healthy: 'Healthy', watch: 'Watch it', replace: 'Replace it now', unknown: 'Can’t tell' };

const NEXT: Record<Verdict, string> = {
  healthy: 'Nothing to do. Scrutiny reads it again tonight.',
  watch: 'Look again next week. A number that stays put is fine; one that climbs means replace it.',
  replace: 'Check that your latest backup finished and that a file restores from it, then replace the drive and restore onto the new one.',
  unknown: 'You will get no warning from this drive, so keep its backup fresh.',
};

export const ALERT = 'Drive health warning: the backup drive is failing. Check your latest backup, then replace the drive.';
export const PHONE_SHORT = 'Drive failing: check your backup';

export const SATA_NOTE =
  'The overall result still says PASSED here. Makers set that line so high that it often trips only once the drive has failed, so watch the numbers, or let Scrutiny watch them.';

type Finding = [Verdict, string];

export function sataFindings(r: SataReadings): Finding[] {
  const f: Finding[] = [];
  if (r.pending > 0) f.push(['replace', `197 Current_Pending_Sector is ${r.pending}: sectors the drive could not read and is waiting to remap.`]);
  if (r.uncorrectable > 0) f.push(['replace', `198 Offline_Uncorrectable is ${r.uncorrectable}: sectors it could not recover at all.`]);
  if (r.reallocated >= REALLOCATED_REPLACE)
    f.push(['replace', `5 Reallocated_Sector_Ct is ${r.reallocated}: it has already swapped in a lot of spare sectors.`]);
  else if (r.reallocated > 0 && r.rising)
    f.push(['replace', `5 Reallocated_Sector_Ct went up since last week, to ${r.reallocated}: the surface is getting worse.`]);
  else if (r.reallocated > 0)
    f.push(['watch', `5 Reallocated_Sector_Ct is ${r.reallocated}: a few bad sectors were swapped for spares. Fine if it stays put.`]);
  if (f.length === 0) f.push(['healthy', '5, 197 and 198 are all 0: no bad sectors so far.']);
  return f;
}

export function nvmeFindings(r: NvmeReadings): Finding[] {
  const f: Finding[] = [];
  if (r.criticalWarning) f.push(['replace', 'Critical Warning is set: the drive itself says its reliability is degraded.']);
  if (r.availableSpare < SPARE_THRESHOLD)
    f.push(['replace', `Available Spare is ${r.availableSpare}%, below its ${SPARE_THRESHOLD}% threshold: it is running out of blocks to swap in.`]);
  else if (r.availableSpare < SPARE_WATCH)
    f.push(['watch', `Available Spare is ${r.availableSpare}%: getting low, but above its ${SPARE_THRESHOLD}% threshold.`]);
  if (r.mediaErrors > 0) f.push(['replace', `Media and Data Integrity Errors is ${r.mediaErrors}: data it could not recover.`]);
  if (r.percentUsed >= 100) f.push(['watch', `Percentage Used is ${r.percentUsed}%: past its rated wear. Not failed, but plan a replacement.`]);
  else if (r.percentUsed >= WEAR_WATCH) f.push(['watch', `Percentage Used is ${r.percentUsed}%: most of its rated wear is used.`]);
  if (f.length === 0) f.push(['healthy', `No warning and no errors, ${r.availableSpare}% spare and ${r.percentUsed}% worn.`]);
  return f;
}

const UNKNOWN: Record<'usb' | 'sd', string[]> = {
  usb: [
    'This USB case doesn’t pass SMART through. Try smartctl -d sat, or connect the drive inside a computer to read it.',
    'Until then it can fail without warning.',
  ],
  sd: [
    'An SD card reports almost nothing about its health, and often fails without warning.',
    'Keep a backup image of the card, or boot the Pi from an SSD that can report.',
  ],
};

function worst(f: Finding[]): Verdict {
  if (f.some(([v]) => v === 'replace')) return 'replace';
  if (f.some(([v]) => v === 'watch')) return 'watch';
  return 'healthy';
}

function build(verdict: Verdict, reasons: string[]): Assessment {
  const alert = verdict === 'replace' ? ALERT : null;
  const phone = alert
    ? `Your phone: ${alert}`
    : verdict === 'unknown'
      ? 'No notification: with nothing to read, nothing can warn you.'
      : 'No notification. The drive shows on Scrutiny’s dashboard.';
  return { verdict, title: TITLES[verdict], reasons, next: NEXT[verdict], alert, phone };
}

export function assess(kind: DriveKind, sata: SataReadings, nvme: NvmeReadings): Assessment {
  if (kind === 'usb' || kind === 'sd') return build('unknown', UNKNOWN[kind]);
  const f = kind === 'sata' ? sataFindings(sata) : nvmeFindings(nvme);
  return build(worst(f), f.map(([, s]) => s));
}

// NVMe Critical Warning bits: 0x01 spare below threshold, 0x04 reliability degraded.
export function nvmeWarningBits(r: NvmeReadings): number {
  return (r.availableSpare < SPARE_THRESHOLD ? 0x01 : 0) | (r.criticalWarning ? 0x04 : 0);
}

// The lines of `smartctl -a` that matter, with smartctl's own labels.
export function smartctlLines(kind: DriveKind, sata: SataReadings, nvme: NvmeReadings): string[] {
  if (kind === 'usb') return ['No SMART data: the USB case doesn’t pass it through.'];
  if (kind === 'sd') return ['No SMART data: SD cards don’t report it.'];
  if (kind === 'sata')
    return [
      'SMART overall-health self-assessment test result: PASSED',
      `ID# ${'ATTRIBUTE_NAME'.padEnd(24)}RAW_VALUE`,
      `  5 ${'Reallocated_Sector_Ct'.padEnd(24)}${sata.reallocated}`,
      `197 ${'Current_Pending_Sector'.padEnd(24)}${sata.pending}`,
      `198 ${'Offline_Uncorrectable'.padEnd(24)}${sata.uncorrectable}`,
    ];
  const w = nvmeWarningBits(nvme);
  return [
    `SMART overall-health self-assessment test result: ${w ? 'FAILED!' : 'PASSED'}`,
    `Critical Warning:                   0x${w.toString(16).padStart(2, '0')}`,
    `Available Spare:                    ${nvme.availableSpare}%`,
    `Available Spare Threshold:          ${SPARE_THRESHOLD}%`,
    `Percentage Used:                    ${nvme.percentUsed}%`,
    `Media and Data Integrity Errors:    ${nvme.mediaErrors}`,
  ];
}

export const CHECK_COMMANDS: readonly { os: string; install: string; check: string; note: string }[] = [
  { os: 'Linux', install: 'sudo apt install smartmontools', check: 'sudo smartctl -a /dev/sda', note: ' (an NVMe SSD is /dev/nvme0)' },
  { os: 'Mac', install: 'brew install smartmontools', check: 'sudo smartctl -a disk0', note: '' },
  { os: 'Windows', install: 'winget install smartmontools.smartmontools', check: 'smartctl -a /dev/sda', note: ' in PowerShell run as administrator' },
];

export const WEBHOOK_ID = 'drive-health-change-me';

export const HA_AUTOMATION = `alias: Drive health warning
triggers:
  - trigger: webhook
    webhook_id: ${WEBHOOK_ID}
    allowed_methods:
      - POST
    local_only: true
actions:
  - action: notify.mobile_app_your_phone
    data:
      title: Drive health warning
      message: "{{ trigger.json.message }}"`;

// Scrutiny's README omnibus command, with $(pwd) for its backticks.
export const SCRUTINY_DOCKER = `# On the Linux homelab: one --device line per drive,
# and add --cap-add SYS_ADMIN if any drive is NVMe
docker run -d -p 8080:8080 -p 8086:8086 --restart unless-stopped \\
  -v $(pwd)/scrutiny:/opt/scrutiny/config \\
  -v $(pwd)/influxdb2:/opt/scrutiny/influxdb \\
  -v /run/udev:/run/udev:ro \\
  --cap-add SYS_RAWIO \\
  --device=/dev/sda \\
  --name scrutiny \\
  ghcr.io/analogj/scrutiny:latest-omnibus`;

export const SCRUTINY_NOTIFY = `# scrutiny/scrutiny.yaml, in the folder docker run mounts as Scrutiny's config
notify:
  urls:
    - generic://192.168.1.20:8123/api/webhook/${WEBHOOK_ID}?template=json&disabletls=yes`;

export const TEST_COMMAND = 'curl -X POST http://localhost:8080/api/health/notify';
