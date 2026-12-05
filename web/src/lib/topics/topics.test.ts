import { describe, expect, it } from 'vitest';
import { TOPIC_GUIDE_SLUGS, parsePath } from '../router';
import { TOPICS, TOPIC_BODIES } from './topics';
import { TOPIC_GUIDES } from '../guides';
import { renderTemps } from '../temperature';
import { TOPIC_DEMOS } from './demoLoaders';
import IronTempDemo from './IronTempDemo.svelte';
import SolderWireDemo from './SolderWireDemo.svelte';
import MosfetSwitchDemo from './MosfetSwitchDemo.svelte';
import SwitchPickerDemo from './SwitchPickerDemo.svelte';
import PiHeatDemo from './PiHeatDemo.svelte';
import HealthDashboardDemo from './HealthDashboardDemo.svelte';
import HistoryPatternDemo from './HistoryPatternDemo.svelte';
import ClimateSensorDemo from './ClimateSensorDemo.svelte';

const demoSources = import.meta.glob('./*.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;

describe('topic guides', () => {
  it('router slugs match the topic list exactly', () => {
    expect([...TOPIC_GUIDE_SLUGS].sort()).toEqual(TOPICS.map((t) => t.slug).sort());
  });

  it('routes known topics and 404s unknown ones', () => {
    expect(parsePath('/guides').name).toBe('guides');
    expect(parsePath('/guides/baud-rate').name).toBe('topic-guide');
    expect(parsePath('/guides/nope').name).toBe('not-found');
  });

  it('every prose token renders', () => {
    for (const t of TOPICS)
      for (const u of ['F', 'C'] as const) {
        const texts = [t.tryIt, t.takeaway, ...t.ideas.flatMap((i) => [i.title, i.body])];
        for (const x of texts) expect(renderTemps(x, u), t.slug).not.toContain('{temp');
      }
  });

  it('temps flag matches content', async () => {
    const tempDemos = new Set<unknown>([IronTempDemo, SolderWireDemo, MosfetSwitchDemo, SwitchPickerDemo, PiHeatDemo, HealthDashboardDemo, HistoryPatternDemo, ClimateSensorDemo]);
    for (const [slug, b] of Object.entries(TOPIC_BODIES)) {
      const prose = [b.tryIt, b.takeaway, ...b.ideas.flatMap((i) => [i.title, i.body])].some((x) => x.includes('{temp:'));
      expect(b.temps === true, slug).toBe(prose || tempDemos.has((await TOPIC_DEMOS[slug]()).default));
    }
    const importers = Object.entries(demoSources)
      .filter(([, src]) => src.includes('tempUnit.svelte'))
      .map(([k]) => k)
      .sort();
    expect(importers).toEqual(['./ClimateSensorDemo.svelte', './HealthDashboardDemo.svelte', './HistoryPatternDemo.svelte', './IronTempDemo.svelte', './MosfetSwitchDemo.svelte', './PiHeatDemo.svelte', './SolderWireDemo.svelte', './SwitchPickerDemo.svelte']);
  });

  it('every topic has a post short enough for Bluesky with a link', () => {
    for (const t of TOPICS) expect(t.post.length + 1 + 60).toBeLessThanOrEqual(300);
  });

  it('every catalog topic has a body and every body a catalog entry', () => {
    expect(Object.keys(TOPIC_BODIES).sort()).toEqual(TOPIC_GUIDES.map((g) => g.slug).sort());
  });

  it('guides give the Windows, Linux and Android way, not just the Mac one', () => {
    const bodies = (slug: string) => TOPIC_BODIES[slug].ideas.map((i) => i.body).join(' ');
    expect(bodies('tailscale-homelab')).toContain('PowerShell');
    expect(bodies('homelab-always-on-server')).toContain('PowerShell on Windows');
    expect(bodies('homelab-backups')).toContain('Déjà Dup');
    expect(bodies('homelab-backups')).toContain('File History');
    expect(bodies('homelab-home-automation')).toContain('Companion app for iPhone and Android');
    expect(bodies('pi-backup-sd-card')).toContain('Win32 Disk Imager');
  });

  it('homelab-backups covers the drive rotation, a friend’s homelab and a cloud archive; immich only points at it (#0767)', () => {
    const b = TOPIC_BODIES['homelab-backups'];
    expect(b.ideas.map((i) => i.title)).toEqual([
      'Three copies, two kinds, one away',
      'Point every computer at it',
      'Back up the homelab too',
      'A daily, weekly and monthly rotation',
      'Back up to a friend’s homelab',
      'A cloud archive, the last resort',
    ]);
    const text = b.ideas.map((i) => i.body).join(' ');
    for (const s of [
      'Every night',
      'Once a week',
      'Once a month',
      'storage unit',
      'UL 125',
      'node sharing',
      'S3 Glacier Deep Archive',
      'up to 12 hours, or up to 48',
      'at least 180 days',
      'last resort',
      'DEEP_ARCHIVE',
      'Time Machine on a Mac takes turns between several drives',
      'File History',
      'Déjà Dup',
    ])
      expect(text, s).toContain(s);
    expect(text).not.toMatch(/SMART|smartctl/);
    expect(b.takeaway).toContain('last resort');
    const immich = TOPIC_BODIES['immich-photo-backup'];
    expect(immich.ideas).toHaveLength(3);
    expect(immich.ideas[2].body).toContain('The backups guide in this set covers a rotation of drives, a fireproof safe, a friend’s homelab and a cloud archive');
    expect(immich.ideas.map((i) => i.body).join(' ')).not.toMatch(/Glacier|UL 125|rclone/);
  });
  it('plex-and-jellyfin shows converting a .mkv for Mac, Windows and Linux (#0766)', () => {
    const body = TOPIC_BODIES['plex-and-jellyfin'].ideas.map((i) => i.body).join(' ');
    for (const s of ['MPEG-4 AVC', 'MPEG-H Part 2', 'remux', 'Fast 1080p30', 'PGS', 'brew install ffmpeg', 'winget install Gyan.FFmpeg', 'sudo apt install ffmpeg', 'Flathub'])
      expect(body).toContain(s);
    expect(body).toContain('tens of gigabytes');
    expect(body).toContain('a remux keeps that size');
    expect(TOPIC_BODIES['plex-and-jellyfin'].tryIt).toContain('convert it once');
  });
  it('syncthing names computers only, as Syncthing’s downloads page does (#0768)', () => {
    const b = TOPIC_BODIES['syncthing-file-sync'];
    const g = TOPICS.find((t) => t.slug === 'syncthing-file-sync')!;
    const text = [b.tryIt, b.takeaway, ...b.ideas.flatMap((i) => [i.title, i.body]), g.hook, g.post, demoSources['./SyncthingDemo.svelte']].join(' ');
    expect(text).not.toMatch(/phone|android|\bios\b|synctrain|möbius|basicsync|syncthing-fork/i);
    expect(text).toContain('macOS, Windows and Linux');
    expect(text).toContain('Raspberry Pi');
  });
  it('homelab-drive-health checks drives on Mac, Windows and Linux and warns iPhone and Android; backups points at it (#0769)', () => {
    const b = TOPIC_BODIES['homelab-drive-health'].ideas.map((i) => i.body).join(' ');
    for (const s of [
      'sudo apt install smartmontools',
      'brew install smartmontools',
      'winget install smartmontools.smartmontools',
      'GNOME Disks',
      'Disk Utility',
      'Drive health for NVMe SSDs only',
      'System Monitor shows disk space, not drive health',
      'Companion app for iPhone and Android',
      'Scrutiny',
    ])
      expect(b).toContain(s);
    const rotation = TOPIC_BODIES['homelab-backups'].ideas.find((i) => i.title === 'A daily, weekly and monthly rotation')!;
    expect(rotation.body.endsWith('Drives fail, and a separate guide in this set shows how to get a warning first.')).toBe(true);
    expect(demoSources['./BackupDisasterDemo.svelte']).toContain('href="/guides/homelab-drive-health"');
    expect(demoSources['./HealthDashboardDemo.svelte']).toContain('href="/guides/homelab-drive-health"');
  });
  it('the IR and ESPHome guides name the parts, pins and platforms, and point to the guides that own the rest (#0775)', () => {
    const body = (slug: string) => {
      const b = TOPIC_BODIES[slug];
      return [b.tryIt, b.takeaway, ...b.ideas.flatMap((i) => [i.title, i.body])].join(' ');
    };
    const ir = body('sensors-ir-receiver');
    for (const s of ['VS1838B', 'TSOP38238', '38 kHz', 'GPIO 4', 'arduino-irremote/IRremote@^4.7.1', 'UNKNOWN', 'Mac, Windows and Linux', 'Android', 'iPhone', 'Where did my Serial output go?'])
      expect(ir).toContain(s);
    const eh = body('sensors-esphome-home-assistant');
    for (const s of [
      'ESPHome Device Builder',
      'variant: esp32c3',
      'Chrome or Edge',
      'web.esphome.io',
      'Mac, Windows or Linux',
      'iPhone and Android',
      'Updating your ESP32 over WiFi',
      'Your homelab is the foundation for home automation',
      'Sensors are your automations’ eyes: what to measure at home',
    ])
      expect(eh).toContain(s);
    expect(eh).not.toMatch(/trigger|condition|app0/);
    expect(ir).not.toContain('rmtWrite');
    for (const slug of ['sensors-ir-receiver', 'sensors-esphome-home-assistant']) expect(TOPICS.find((t) => t.slug === slug)!.set).toBe('sensors');
  });
  it('sensors guides use INPUT_PULLUP, millis() subtraction and Wire.begin(5, 6), and point to the guides that own the rest (#0777)', () => {
    const body = (slug: string) => TOPIC_BODIES[slug].ideas.map((i) => i.body).join(' ');
    const pull = body('sensors-pull-up-resistors');
    for (const s of ['INPUT_PULLUP', 'about 45 kΩ', 'GPIO 2, 8 and 9', 'Mac, Windows and Linux']) expect(pull).toContain(s);
    const deb = body('sensors-debounce-button');
    expect(deb).toContain('millis() - lastChange >= DEBOUNCE_MS');
    expect(deb).toContain('Why delay() makes your project ignore you');
    expect(deb).not.toContain('49.7 days');
    const i2c = body('sensors-i2c-basics');
    for (const s of ['Wire.begin(5, 6)', 'GPIO 8 and 9', '0x76 or 0x77', 'Mac, Windows or Linux']) expect(i2c).toContain(s);
    const shift = body('sensors-level-shifting');
    for (const s of ['not 5 V tolerant', 'Reading analog voltages on the ESP32-C3', 'BSS138']) expect(shift).toContain(s);
    expect(shift).not.toContain('4095');
    expect(shift).not.toContain('analogReadMilliVolts');
    for (const slug of ['sensors-pull-up-resistors', 'sensors-debounce-button', 'sensors-i2c-basics', 'sensors-level-shifting'])
      expect(TOPICS.find((t) => t.slug === slug)?.set).toBe('sensors');
  });
  it('sensors guides name each other by catalog title instead of “the guide in this set” (#0778)', () => {
    const joined = (slug: string) => {
      const b = TOPIC_BODIES[slug];
      return [b.tryIt, b.takeaway, ...b.ideas.flatMap((i) => [i.title, i.body])].join(' ');
    };
    const title = (slug: string) => TOPICS.find((t) => t.slug === slug)!.title;
    const links: [string, string][] = [
      ['sensors-pull-up-resistors', 'sensors-reed-switch'],
      ['sensors-pull-up-resistors', 'sensors-i2c-basics'],
      ['sensors-debounce-button', 'sensors-pull-up-resistors'],
      ['sensors-i2c-basics', 'sensors-temperature-humidity'],
      ['sensors-i2c-basics', 'sensors-light-level'],
      ['sensors-level-shifting', 'sensors-pir-motion'],
      ['sensors-temperature-humidity', 'sensors-i2c-basics'],
      ['sensors-pir-motion', 'sensors-level-shifting'],
      ['sensors-reed-switch', 'sensors-pull-up-resistors'],
      ['sensors-reed-switch', 'sensors-debounce-button'],
      ['sensors-reed-switch', 'homelab-sensors-at-home'],
      ['sensors-light-level', 'esp32-c3-analog-input'],
      ['sensors-light-level', 'sensors-i2c-basics'],
      ['sensors-esphome-home-assistant', 'sensors-i2c-basics'],
      ['homelab-sensors-at-home', 'sensors-esphome-home-assistant'],
    ];
    for (const [from, to] of links) expect(joined(from), `${from} -> ${to}`).toContain(`“${title(to)}”`);
    for (const t of TOPICS.filter((x) => x.set === 'sensors')) expect(joined(t.slug), t.slug).not.toMatch(/guide in (this|the \S+) set|Homelab guide on/);
  });
  it('sensors guides point at the guides that own each topic and cover every computer (#0774)', () => {
    const joined = (slug: string) => {
      const b = TOPIC_BODIES[slug];
      return [b.tryIt, b.takeaway, ...b.ideas.flatMap((i) => [i.title, i.body])].join(' ');
    };
    expect(TOPIC_BODIES['sensors-temperature-humidity'].temps).toBe(true);
    for (const slug of ['sensors-pir-motion', 'sensors-reed-switch', 'sensors-light-level']) expect(TOPIC_BODIES[slug].temps, slug).toBeUndefined();
    const want: Record<string, string[]> = {
      'sensors-temperature-humidity': ['I²C in two wires: addresses, pull-ups and finding what’s connected', '0.9 degrees F', 'BMP280'],
      'sensors-pir-motion': ['5 V sensors on a 3.3 V board: when you need a level shifter', '5 seconds to about 5 minutes', 'about a minute'],
      'sensors-reed-switch': ['Why an unconnected pin reads random values: pull-up and pull-down resistors', 'INPUT_PULLUP', 'download mode', 'Sensors are your automations’ eyes: what to measure at home'],
      'sensors-light-level': ['Reading analog voltages on the ESP32-C3', '0x23', '54,600'],
    };
    for (const [slug, parts] of Object.entries(want)) {
      for (const s of parts) expect(joined(slug), slug).toContain(s);
      expect(joined(slug), slug).not.toContain('analogRead() gives a number from 0 to 4095');
    }
    for (const f of ['./ClimateSensorDemo.svelte', './PirRoomDemo.svelte', './ReedDoorDemo.svelte', './LightLevelDemo.svelte']) {
      expect(demoSources[f], f).toContain('Mac, Windows and Linux');
      expect(demoSources[f], f).toContain('href="/guides/esp32-c3-serial-output"');
      expect(demoSources[f], f).toContain('href="/guides/platformio-first-project"');
    }
  });
});
