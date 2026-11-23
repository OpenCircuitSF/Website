import { describe, expect, it } from 'vitest';
import { ApiError } from './api';
import {
  FEED_FILTERS,
  anchorId,
  displayURL,
  feedPath,
  groupByPacificDay,
  isFeedUnavailable,
  mergePosts,
  pacificDayKey,
  pacificDayLabel,
  pacificTimeLabel,
  type FeedPost,
} from './feedPage';

const post = (id: string, posted_at: string): FeedPost => ({
  id,
  kind: 'note',
  posted_at,
  text: 'hello ' + id,
  hashtags: [],
  url: 'https://example.test/feed#' + id,
  link: null,
  channels: [],
});

describe('feedPage (#0747)', () => {
  it('builds the feed path with limit, kind and an encoded cursor', () => {
    expect(feedPath('all', null)).toBe('/api/public/v1/feed?limit=20');
    expect(feedPath('guide', 'a+b/c=')).toBe('/api/public/v1/feed?limit=20&kind=guide&before=a%2Bb%2Fc%3D');
  });

  it('keys and labels days in Pacific time', () => {
    const iso = '2026-11-21T07:30:00Z';
    expect(pacificDayKey(iso)).toBe('2026-11-20');
    expect(pacificDayLabel(iso)).toBe('Fri, Nov 20, 2026');
    expect(pacificTimeLabel(iso)).toMatch(/^11:30\sPM$/);
  });

  it('groups consecutive posts by Pacific day', () => {
    const days = groupByPacificDay([
      post('a', '2026-11-21T20:00:00Z'),
      post('b', '2026-11-21T18:00:00Z'),
      post('c', '2026-11-21T07:30:00Z'),
    ]);
    expect(days.map((d) => d.key)).toEqual(['2026-11-21', '2026-11-20']);
    expect(days[0].posts.map((p) => p.id)).toEqual(['a', 'b']);
    expect(days[1].posts.map((p) => p.id)).toEqual(['c']);
  });

  it('merges a later page into the same day without duplicates', () => {
    const page1 = [post('a', '2026-11-21T20:00:00Z'), post('b', '2026-11-21T18:00:00Z')];
    const page2 = [post('b', '2026-11-21T18:00:00Z'), post('c', '2026-11-21T17:00:00Z'), post('d', '2026-11-19T17:00:00Z')];
    const days = groupByPacificDay(mergePosts(page1, page2));
    expect(days.map((d) => d.posts.map((p) => p.id))).toEqual([['a', 'b', 'c'], ['d']]);
  });

  it('shortens a link for display', () => {
    expect(displayURL('https://www.opencircuitsf.com/events/x')).toBe('opencircuitsf.com/events/x');
    expect(displayURL('http://example.test/')).toBe('example.test');
    expect(displayURL('not a url')).toBe('not a url');
  });

  it('reads an anchor from the hash', () => {
    expect(anchorId('')).toBeNull();
    expect(anchorId('#')).toBeNull();
    expect(anchorId('#a-b')).toBe('a-b');
    expect(anchorId('#%E0%A4%A')).toBeNull();
  });

  it('treats a 404 as no feed', () => {
    expect(isFeedUnavailable(new ApiError(404, 'not found', null))).toBe(true);
    expect(isFeedUnavailable(new ApiError(500, 'boom', null))).toBe(false);
    expect(isFeedUnavailable(new Error('x'))).toBe(false);
  });

  it('labels the filters All, Events, Guides, Notes', () => {
    expect(FEED_FILTERS.map((f) => f.label)).toEqual(['All', 'Events', 'Guides', 'Notes']);
  });
});
