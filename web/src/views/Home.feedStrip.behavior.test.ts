// @vitest-environment jsdom
// #0748: the home page's "Latest from the feed" strip.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { ApiError } from '../lib/api';
import type { FeedKind, FeedPost } from '../lib/feedPage';

const listPublicWorkshops = vi.fn();
const apiGet = vi.fn();
vi.mock('../lib/api', async (original) => ({
  ...(await original<typeof import('../lib/api')>()),
  listPublicWorkshops: () => listPublicWorkshops(),
  apiGet: (path: string) => apiGet(path),
}));

const { default: Home } = await import('./Home.svelte');

function post(id: string, kind: FeedKind, url: string | null = null): FeedPost {
  return {
    id,
    kind,
    posted_at: '2026-11-21T07:30:00Z',
    text: `text ${id}`,
    hashtags: [],
    url: `https://www.opencircuitsf.com/feed#${id}`,
    link: url === null ? null : { url, title: id },
    channels: [{ name: 'bluesky', label: 'Bluesky', url: `https://bsky.app/profile/example.test/post/${id}` }],
  };
}
const notes = (n: number) => Array.from({ length: n }, (_, i) => post(`n${i}`, 'note'));
const page = (posts: FeedPost[]) => ({ posts, next_cursor: null });

async function settle() {
  await screen.findByRole('link', { name: 'Friday build' });
  await tick();
  await tick();
}

const heading = () => screen.queryByRole('heading', { name: 'Latest from the feed' });

describe('Home feed strip (#0748)', () => {
  beforeEach(() => {
    listPublicWorkshops.mockResolvedValue({
      upcoming: [
        {
          slug: 'friday',
          title: 'Friday build',
          status: 'published',
          interests: [],
          event_type: { slug: 'hack-night', name: 'Hack Night', sort_order: 20 },
        },
      ],
      past: [],
    });
    apiGet.mockReset();
  });
  afterEach(cleanup);

  it('shows the three newest posts under "Latest from the feed"', async () => {
    apiGet.mockResolvedValue(page(notes(5)));
    const { container } = render(Home);
    await screen.findByRole('heading', { level: 2, name: 'Latest from the feed' });
    const items = container.querySelectorAll('.strip-item');
    expect(items.length).toBe(3);
    expect(apiGet).toHaveBeenCalledTimes(1);
    expect(apiGet).toHaveBeenCalledWith('/api/public/v1/feed?limit=12');
    expect(items[0].textContent).toContain('[note]');
    expect(items[0].textContent).toContain('20 Nov');
    expect(screen.queryByText('text n3')).toBeNull();
  });

  it('skips posts about an event already in Next up', async () => {
    apiGet.mockResolvedValue(
      page([
        post('f3', 'event', 'https://www.opencircuitsf.com/events/friday'),
        post('f2', 'event', 'https://www.opencircuitsf.com/events/friday'),
        post('g', 'guide', 'https://www.opencircuitsf.com/guides/x'),
        post('n', 'note'),
      ]),
    );
    render(Home);
    await screen.findByText('text g');
    expect(screen.getByText('text n')).toBeTruthy();
    expect(screen.queryByText('text f3')).toBeNull();
    expect(screen.queryByText('text f2')).toBeNull();
  });

  it('links all posts to /feed', async () => {
    apiGet.mockResolvedValue(page(notes(2)));
    render(Home);
    const a = await screen.findByRole('link', { name: /all posts/ });
    expect(a.getAttribute('href')).toBe('/feed');
  });

  it('links only directly', async () => {
    apiGet.mockResolvedValue(page(notes(3)));
    const { container } = render(Home);
    await screen.findByRole('heading', { name: 'Latest from the feed' });
    const section = container.querySelector('.feed-strip')!;
    for (const a of section.querySelectorAll('a')) {
      const href = a.getAttribute('href') ?? '';
      expect(href).not.toContain('go.opencircuitsf.com');
      expect(href).not.toContain('utm_');
    }
    const bsky = screen.getAllByRole('link', { name: 'This post on Bluesky' })[0];
    expect(bsky.getAttribute('href')).toBe('https://bsky.app/profile/example.test/post/n0');
  });

  it('leaves the section out when there are no posts', async () => {
    apiGet.mockResolvedValue(page([]));
    render(Home);
    await settle();
    expect(heading()).toBeNull();
    expect(screen.queryByRole('link', { name: /all posts/ })).toBeNull();
  });

  it('leaves the section out when every post is about a Next up event', async () => {
    apiGet.mockResolvedValue(page([post('f', 'event', 'https://www.opencircuitsf.com/events/friday')]));
    render(Home);
    await settle();
    expect(heading()).toBeNull();
  });

  it('leaves the section out when the feed fails', async () => {
    for (const err of [new ApiError(404, 'not found', null), new ApiError(500, 'boom', null)]) {
      apiGet.mockRejectedValue(err);
      render(Home);
      await settle();
      expect(heading()).toBeNull();
      expect(screen.queryByText(/boom|not found/)).toBeNull();
      expect(screen.getByRole('heading', { name: 'Next up' })).toBeTruthy();
      cleanup();
    }
  });

  it('waits for Next up before showing the strip', async () => {
    listPublicWorkshops.mockReturnValue(new Promise(() => {}));
    apiGet.mockResolvedValue(page(notes(3)));
    render(Home);
    await tick();
    await tick();
    expect(heading()).toBeNull();
  });
});

// #0748 review (#0535): link focus comes from app.css's global rule. A
// component :focus-visible rule here would paint a green outline on a link.
import homeSource from './Home.svelte?raw';

describe('Home focus styling', () => {
  it('declares no :focus-visible rule of its own (#0535)', () => {
    expect(homeSource).not.toContain(':focus-visible');
  });
});
