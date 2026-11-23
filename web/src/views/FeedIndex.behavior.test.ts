// @vitest-environment jsdom
//
// #0747: the /feed page, mounted with the API mocked. jsdom is not a browser
// (AGENTS.md §1): this proves DOM content, not layout.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { ApiError } from '../lib/api';
import type { FeedPage, FeedPost } from '../lib/feedPage';

const apiGet = vi.fn();
vi.mock('../lib/api', async (original) => ({
  ...(await original<typeof import('../lib/api')>()),
  apiGet: (path: string) => apiGet(path),
}));

const { default: FeedIndex } = await import('./FeedIndex.svelte');

const eventPost: FeedPost = {
  id: 'ev-1',
  kind: 'event',
  posted_at: '2026-11-21T20:00:00Z',
  text: 'Solder night Friday',
  hashtags: [],
  url: 'https://example.test/feed#ev-1',
  link: { url: 'https://example.test/events/solder', title: 'Solder night', image_url: 'https://example.test/og.png', image_alt: 'A board' },
  channels: [
    { name: 'bluesky', label: 'Bluesky', url: 'https://bsky.app/profile/example.test/post/x' },
    { name: 'mastodon', label: 'Mastodon', url: 'https://mastodon.example.test/@x/1' },
  ],
};
const notePost: FeedPost = {
  id: 'nt-2',
  kind: 'note',
  posted_at: '2026-11-19T20:00:00Z',
  text: 'A note',
  hashtags: [],
  url: 'https://example.test/feed#nt-2',
  link: { url: 'https://example.test/guides/x', title: 'Guide', image_url: null, image_alt: null },
  channels: [],
};
const page = (posts: FeedPost[], next_cursor: string | null = null): FeedPage => ({ posts, next_cursor });

describe('FeedIndex (#0747)', () => {
  beforeEach(() => {
    apiGet.mockReset();
  });
  afterEach(cleanup);

  it('renders posts grouped by Pacific day with anchors', async () => {
    apiGet.mockResolvedValue(page([eventPost, notePost]));
    const { container } = render(FeedIndex);
    await screen.findByText('Solder night Friday');
    expect(container.querySelectorAll('h2.day-label')).toHaveLength(2);
    const articles = Array.from(container.querySelectorAll('article'));
    expect(articles.map((a) => a.id)).toEqual(['ev-1', 'nt-2']);
    expect(articles[0].querySelector('a.item-time')?.getAttribute('href')).toBe('#ev-1');
  });

  it('links straight to the page and to each channel', async () => {
    apiGet.mockResolvedValue(page([eventPost]));
    const { container } = render(FeedIndex);
    await screen.findByText('Solder night Friday');
    expect(container.querySelector('a.link-card')?.getAttribute('href')).toBe(eventPost.link!.url);
    for (const a of Array.from(container.querySelectorAll('a[href]'))) {
      const href = a.getAttribute('href')!;
      expect(href).not.toContain('go.opencircuitsf.com');
      expect(href).not.toContain('utm_');
    }
    expect(screen.getByRole('link', { name: 'This post on Bluesky' })).toBeTruthy();
  });

  it('lazy-loads the link image at a fixed size', async () => {
    apiGet.mockResolvedValue(page([eventPost, notePost]));
    const { container } = render(FeedIndex);
    await screen.findByText('A note');
    const imgs = container.querySelectorAll('article img');
    expect(imgs).toHaveLength(1);
    expect(imgs[0].getAttribute('loading')).toBe('lazy');
    expect(imgs[0].getAttribute('width')).toBe('160');
    expect(imgs[0].getAttribute('height')).toBe('84');
    expect(container.querySelector('#nt-2 img')).toBeNull();
  });

  it('filters by kind', async () => {
    apiGet.mockResolvedValue(page([eventPost]));
    render(FeedIndex);
    await screen.findByText('Solder night Friday');
    const events = screen.getByRole('button', { name: 'Events' });
    await fireEvent.click(events);
    await waitFor(() => expect(apiGet).toHaveBeenLastCalledWith(expect.stringContaining('kind=event')));
    expect(events.getAttribute('aria-pressed')).toBe('true');
  });

  it('loads more with next_cursor and hides the button at the end', async () => {
    apiGet.mockResolvedValueOnce(page([eventPost], 'c1')).mockResolvedValueOnce(page([notePost], null));
    render(FeedIndex);
    await fireEvent.click(await screen.findByRole('button', { name: 'Load more' }));
    await screen.findByText('A note');
    expect(apiGet).toHaveBeenLastCalledWith(expect.stringContaining('before=c1'));
    expect(screen.getByText('Solder night Friday')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull();
  });

  it('shows the empty state when there are no posts', async () => {
    apiGet.mockResolvedValue(page([]));
    render(FeedIndex);
    await screen.findByText('Nothing posted yet. New event announcements, guides and notes will show up here.');
  });

  it('shows the empty state when the feed API is not there', async () => {
    apiGet.mockImplementation(() => Promise.reject(new ApiError(404, 'not found', null)));
    render(FeedIndex);
    await screen.findByText('Nothing posted yet. New event announcements, guides and notes will show up here.');
  });

  it('shows an error when the feed fails to load', async () => {
    apiGet.mockImplementation(() => Promise.reject(new ApiError(500, 'boom', null)));
    render(FeedIndex);
    await screen.findByText("Couldn't load the feed right now. Try refreshing the page.");
  });
});

// #0747 bounce (#0535): link focus comes from app.css's global rule. A
// component :focus-visible rule here would paint a green outline on links.
import feedIndexSource from './FeedIndex.svelte?raw';

describe('FeedIndex focus styling', () => {
  it('declares no :focus-visible rule of its own (#0535)', () => {
    expect(feedIndexSource).not.toContain(':focus-visible');
  });
});
