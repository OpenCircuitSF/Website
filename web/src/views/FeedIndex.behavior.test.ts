// @vitest-environment jsdom
//
// #0747: the /feed page, mounted with the API mocked. jsdom is not a browser
// (AGENTS.md §1): this proves DOM content, not layout.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { ApiError } from '../lib/api';
import type { FeedPage, FeedPost } from '../lib/feedPage';
import { currentRoute, parsePath } from '../lib/router';
import { get } from 'svelte/store';
import { tick } from 'svelte';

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
    window.history.replaceState(null, '', '/feed');
    currentRoute.set(parsePath('/feed', ''));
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

  it('shows a note image with its alt text', async () => {
    const withImage: FeedPost = { ...notePost, image: { url: 'https://example.test/media/n.png', alt: 'A breadboard' } };
    apiGet.mockResolvedValue(page([withImage]));
    const { container } = render(FeedIndex);
    await screen.findByText('A note');
    const img = container.querySelector('#nt-2 img.item-image');
    expect(img?.getAttribute('src')).toBe('https://example.test/media/n.png');
    expect(img?.getAttribute('alt')).toBe('A breadboard');
    expect(img?.getAttribute('loading')).toBe('lazy');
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

// #0755: the Log view. jsdom, not a browser: layout and the fragment scroll
// are not proved here.
describe('FeedIndex log view (#0755)', () => {
  beforeEach(() => {
    apiGet.mockReset();
    window.scrollTo = vi.fn() as unknown as typeof window.scrollTo;
    window.history.replaceState(null, '', '/feed');
    currentRoute.set(parsePath('/feed', ''));
  });
  afterEach(cleanup);

  const startOnLog = () => {
    window.history.replaceState(null, '', '/feed?view=log');
    currentRoute.set(parsePath('/feed', '?view=log'));
  };

  it('shows Cards by default with the toggle state exposed', async () => {
    apiGet.mockResolvedValue(page([eventPost]));
    const { container } = render(FeedIndex);
    await screen.findByText('Solder night Friday');
    expect(screen.getByRole('button', { name: 'Cards' }).getAttribute('aria-pressed')).toBe('true');
    expect(screen.getByRole('button', { name: 'Log' }).getAttribute('aria-pressed')).toBe('false');
    expect(container.querySelector('.feed-log')).toBeNull();
  });

  it('renders the log at ?view=log: header, one list item per post, newest first', async () => {
    startOnLog();
    apiGet.mockResolvedValue(page([eventPost, notePost]));
    const { container } = render(FeedIndex);
    await screen.findByText('Solder night Friday');
    expect(screen.getByText('tail -f feed.log', { exact: false })).toBeTruthy();
    const lines = container.querySelectorAll('ul.log-lines > li');
    expect(lines).toHaveLength(2);
    expect(Array.from(lines).map((li) => li.querySelector('a.ln-text')?.getAttribute('href'))).toEqual(['/feed#ev-1', '/feed#nt-2']);
    expect(lines[0].querySelector('.ln-date')?.textContent).toBe('2026-11-21');
    expect(lines[0].querySelector('.ln-kind')?.textContent).toBe('event');
    expect(container.querySelector('article')).toBeNull();
    expect(screen.getByRole('link', { name: 'This post on Bluesky' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Log' }).getAttribute('aria-pressed')).toBe('true');
  });

  it('truncates long text and keeps the full text in title', async () => {
    startOnLog();
    const long = 'word '.repeat(60).trim();
    apiGet.mockResolvedValue(page([{ ...eventPost, text: long }]));
    const { container } = render(FeedIndex);
    await waitFor(() => expect(container.querySelector('a.ln-text')).not.toBeNull());
    const a = container.querySelector('a.ln-text')!;
    expect(a.textContent!.endsWith('\u2026')).toBe(true);
    expect(a.textContent!.length).toBeLessThan(long.length);
    expect(a.getAttribute('title')).toBe(long);
  });

  it('toggles to Log and back, updating the URL', async () => {
    apiGet.mockResolvedValue(page([eventPost]));
    const { container } = render(FeedIndex);
    await screen.findByText('Solder night Friday');
    await fireEvent.click(screen.getByRole('button', { name: 'Log' }));
    expect(location.search).toBe('?view=log');
    expect(get(currentRoute).inPage).toBe(true);
    expect(container.querySelector('.feed-log')).not.toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
    expect(location.search).toBe('');
    expect(container.querySelectorAll('article')).toHaveLength(1);
  });

  it('follows back/forward via the route', async () => {
    startOnLog();
    apiGet.mockResolvedValue(page([eventPost]));
    const { container } = render(FeedIndex);
    await waitFor(() => expect(container.querySelector('.feed-log')).not.toBeNull());
    currentRoute.set(parsePath('/feed', ''));
    await tick();
    expect(container.querySelector('.feed-log')).toBeNull();
    expect(container.querySelectorAll('article')).toHaveLength(1);
  });

  it('keeps the filter and loaded posts across the toggle', async () => {
    apiGet
      .mockResolvedValueOnce(page([eventPost], 'c1'))
      .mockResolvedValueOnce(page([notePost], 'c2'))
      .mockResolvedValueOnce(page([eventPost, { ...eventPost, id: 'ev-3', posted_at: '2026-11-18T20:00:00Z' }], 'c3'))
      .mockResolvedValueOnce(page([], null));
    const { container } = render(FeedIndex);
    await fireEvent.click(await screen.findByRole('button', { name: 'Load more' }));
    await screen.findByText('A note');
    await fireEvent.click(screen.getByRole('button', { name: 'Events' }));
    await waitFor(() => expect(container.querySelectorAll('article')).toHaveLength(2));
    const calls = apiGet.mock.calls.length;
    await fireEvent.click(screen.getByRole('button', { name: 'Log' }));
    expect(apiGet.mock.calls.length).toBe(calls);
    expect(screen.getByRole('button', { name: 'Events' }).getAttribute('aria-pressed')).toBe('true');
    expect(Array.from(container.querySelectorAll('a.ln-text')).map((a) => a.getAttribute('href'))).toEqual(['/feed#ev-1', '/feed#ev-3']);
    await fireEvent.click(screen.getByRole('button', { name: 'Load more' }));
    await waitFor(() => expect(apiGet).toHaveBeenLastCalledWith(expect.stringContaining('before=c3')));
  });

  it("opens a line's card on a plain click", async () => {
    startOnLog();
    apiGet.mockResolvedValue(page([eventPost, notePost]));
    const { container } = render(FeedIndex);
    await waitFor(() => expect(container.querySelector('a.ln-text')).not.toBeNull());
    await fireEvent.click(container.querySelector('a.ln-text')!);
    await tick();
    await tick();
    expect(location.search).toBe('');
    expect(location.hash).toBe('#ev-1');
    expect(container.querySelector('article#ev-1')).not.toBeNull();
    expect(document.activeElement).toBe(container.querySelector('#ev-1 a.item-time'));
  });

  it('leaves a modified click to the browser', async () => {
    startOnLog();
    apiGet.mockResolvedValue(page([eventPost]));
    const { container } = render(FeedIndex);
    await waitFor(() => expect(container.querySelector('a.ln-text')).not.toBeNull());
    const link = container.querySelector('a.ln-text')!;
    // true: not defaultPrevented, so the browser opens /feed#ev-1 itself.
    expect(await fireEvent.click(link, { metaKey: true })).toBe(true);
    expect(location.search).toBe('?view=log');
    expect(container.querySelector('.feed-log')).not.toBeNull();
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
