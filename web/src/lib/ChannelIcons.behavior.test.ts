// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, render, screen } from '@testing-library/svelte';
import ChannelIcons from './ChannelIcons.svelte';
import { DISCORD_JOIN_LABEL } from './channelIcons';

describe('ChannelIcons (#0746)', () => {
  afterEach(cleanup);

  it('renders a linked icon as a link with an aria-hidden svg', () => {
    render(ChannelIcons, { channels: [{ name: 'bluesky', label: 'Bluesky', url: 'https://bsky.app/p/1' }] });
    const a = screen.getByRole('link', { name: 'This post on Bluesky' });
    expect(a.getAttribute('href')).toBe('https://bsky.app/p/1');
    expect(a.getAttribute('title')).toBe('This post on Bluesky');
    expect(a.querySelector('svg')?.getAttribute('aria-hidden')).toBe('true');
  });

  it('renders an unlinked icon as role=img with its label', () => {
    render(ChannelIcons, { channels: [{ name: 'mastodon', label: 'Mastodon', url: null }] });
    const img = screen.getByRole('img', { name: 'Posted on Mastodon' });
    expect(img.getAttribute('title')).toBe('Posted on Mastodon');
    expect(screen.queryByRole('link')).toBeNull();
  });

  it('links Discord to the invite', () => {
    render(ChannelIcons, {
      channels: [{ name: 'discord', label: 'Discord', url: 'https://discord.com/channels/1/2/3' }],
      invite: 'https://discord.gg/x',
    });
    expect(screen.getByRole('link', { name: DISCORD_JOIN_LABEL }).getAttribute('href')).toBe('https://discord.gg/x');
  });

  it('dims Discord with no invite', () => {
    render(ChannelIcons, {
      channels: [{ name: 'discord', label: 'Discord', url: 'https://discord.com/channels/1/2/3' }],
      invite: '',
    });
    expect(screen.getByRole('img', { name: 'Posted in our Discord' }).classList.contains('dimmed')).toBe(true);
    expect(screen.queryByRole('link')).toBeNull();
  });

  it('renders an unknown channel as a text chip', () => {
    render(ChannelIcons, { channels: [{ name: 'threads', label: 'Threads', url: 'https://example.test/p' }] });
    const a = screen.getByRole('link', { name: 'This post on Threads' });
    expect(a.textContent?.trim()).toBe('Threads');
    expect(a.querySelector('svg')).toBeNull();
  });

  it('keeps the order it is given', () => {
    render(ChannelIcons, {
      channels: [
        { name: 'mastodon', label: 'Mastodon', url: 'https://m/1' },
        { name: 'bluesky', label: 'Bluesky', url: 'https://b/1' },
      ],
    });
    expect(screen.getAllByRole('link').map((a) => a.getAttribute('aria-label'))).toEqual([
      'This post on Mastodon',
      'This post on Bluesky',
    ]);
  });
});
