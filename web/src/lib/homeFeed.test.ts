import { describe, expect, it } from 'vitest';
import type { FeedKind, FeedPost } from './feedPage';
import {
  HOME_FEED_SHOW,
  feedEventSlug,
  homeFeedPath,
  homeStripPosts,
  shortDayLabel,
} from './homeFeed';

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
const ev = (id: string, slug: string) => post(id, 'event', `https://www.opencircuitsf.com/events/${slug}`);

describe('homeFeed (#0748)', () => {
  it('asks for twelve posts in one request', () => {
    expect(homeFeedPath()).toBe('/api/public/v1/feed?limit=12');
    expect(HOME_FEED_SHOW).toBe(3);
  });

  it("reads the event slug from an event post's link", () => {
    expect(feedEventSlug(ev('a', 'hack-night-dec'))).toBe('hack-night-dec');
    expect(feedEventSlug(post('a', 'event', 'https://www.opencircuitsf.com/events/hack-night-dec/'))).toBe('hack-night-dec');
    expect(feedEventSlug(post('a', 'event', 'http://localhost:8080/events/a%20b'))).toBe('a b');
    expect(feedEventSlug(post('a', 'event', 'https://www.opencircuitsf.com/events/x/y'))).toBeNull();
    expect(feedEventSlug(post('a', 'event'))).toBeNull();
    expect(feedEventSlug(post('a', 'guide', 'https://www.opencircuitsf.com/guides/x'))).toBeNull();
    expect(feedEventSlug(post('a', 'note', 'https://www.opencircuitsf.com/events/x'))).toBeNull();
  });

  it('skips posts about events already in Next up', () => {
    const w3 = ev('w3', 'friday');
    const w2 = ev('w2', 'friday');
    const g = post('g', 'guide', 'https://www.opencircuitsf.com/guides/x');
    const other = ev('o', 'other');
    const n = post('n', 'note');
    expect(homeStripPosts([w3, w2, g, other, n], ['friday'])).toEqual([g, other, n]);
  });

  it('keeps three, newest first', () => {
    const ps = ['a', 'b', 'c', 'd', 'e'].map((id) => post(id, 'note'));
    expect(homeStripPosts(ps, [])).toEqual(ps.slice(0, 3));
  });

  it('returns fewer than three when that is all there is', () => {
    const n = post('n', 'note');
    expect(homeStripPosts([ev('a', 'x'), n, ev('b', 'y')], ['x', 'y'])).toEqual([n]);
    expect(homeStripPosts([], [])).toEqual([]);
  });

  it('labels a day short, in Pacific time', () => {
    expect(shortDayLabel('2026-11-21T07:30:00Z')).toBe('20 Nov');
    expect(shortDayLabel('2026-09-05T19:00:00Z')).toBe('5 Sep');
  });
});
