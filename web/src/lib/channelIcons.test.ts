import { describe, expect, it } from 'vitest';
import { CHANNEL_ICONS, DISCORD_JOIN_LABEL, channelIconView } from './channelIcons';

describe('channelIcons (#0746)', () => {
  it('has an icon for bluesky, mastodon and discord', () => {
    expect(Object.keys(CHANNEL_ICONS)).toEqual(['bluesky', 'mastodon', 'discord']);
  });

  it('every path is plain SVG path data', () => {
    for (const icon of Object.values(CHANNEL_ICONS)) {
      expect(icon.path).toMatch(/^[MmLlHhVvCcSsQqTtAaZz0-9.,\-\s]+$/);
      expect(icon.viewBox).toMatch(/^-?[\d.]+ -?[\d.]+ [\d.]+ [\d.]+$/);
    }
  });

  it('links a public permalink as "This post on <label>"', () => {
    const v = channelIconView({ name: 'bluesky', label: 'x', url: 'https://bsky.app/p/1' }, '');
    expect(v).toMatchObject({ href: 'https://bsky.app/p/1', label: 'This post on Bluesky', dimmed: false });
    expect(v.icon).toBe(CHANNEL_ICONS.bluesky);
  });

  it('links Discord to the invite with the join label', () => {
    const v = channelIconView({ name: 'discord', label: 'Discord', url: 'https://discord.com/channels/1/2/3' }, 'https://discord.gg/x');
    expect(v).toMatchObject({ href: 'https://discord.gg/x', label: DISCORD_JOIN_LABEL, dimmed: false });
  });

  it('leaves Discord unlinked and dimmed with no invite', () => {
    const v = channelIconView({ name: 'discord', label: 'Discord', url: 'https://discord.com/channels/1/2/3' }, '');
    expect(v).toMatchObject({ href: null, label: 'Posted in our Discord', dimmed: true });
  });

  it('leaves a channel with no url unlinked', () => {
    const v = channelIconView({ name: 'mastodon', label: 'Mastodon', url: null }, 'https://discord.gg/x');
    expect(v).toMatchObject({ href: null, label: 'Posted on Mastodon', dimmed: false });
  });

  it('falls back to a text chip for a channel with no icon', () => {
    const v = channelIconView({ name: 'threads', label: 'Threads', url: 'https://example.test/p' }, '');
    expect(v).toMatchObject({ icon: null, chipText: 'Threads', href: 'https://example.test/p', label: 'This post on Threads' });
  });
});
