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
    const tempDemos = new Set<unknown>([IronTempDemo, SolderWireDemo, MosfetSwitchDemo, SwitchPickerDemo, PiHeatDemo, HealthDashboardDemo, HistoryPatternDemo]);
    for (const [slug, b] of Object.entries(TOPIC_BODIES)) {
      const prose = [b.tryIt, b.takeaway, ...b.ideas.flatMap((i) => [i.title, i.body])].some((x) => x.includes('{temp:'));
      expect(b.temps === true, slug).toBe(prose || tempDemos.has((await TOPIC_DEMOS[slug]()).default));
    }
    const importers = Object.entries(demoSources)
      .filter(([, src]) => src.includes('tempUnit.svelte'))
      .map(([k]) => k)
      .sort();
    expect(importers).toEqual(['./HealthDashboardDemo.svelte', './HistoryPatternDemo.svelte', './IronTempDemo.svelte', './MosfetSwitchDemo.svelte', './PiHeatDemo.svelte', './SolderWireDemo.svelte', './SwitchPickerDemo.svelte']);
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
});
