import { describe, expect, it } from 'vitest';
import { feedStatus } from './postFeed';

describe('feedStatus', () => {
  it('returns null for no rows', () => {
    expect(feedStatus([])).toBeNull();
  });
  it('shows hidden first, with a show toggle', () => {
    expect(feedStatus([{ status: 'posted', on_feed: true, feed_url: 'u' }, { status: 'posted', feed_hidden: true }])).toEqual({
      text: 'Hidden from the Feed',
      href: null,
      toggle: 'show',
    });
  });
  it('shows On the Feed with the feed link', () => {
    expect(feedStatus([{ status: 'posted', on_feed: true, feed_url: 'https://x.test/feed#a' }])).toEqual({
      text: 'On the Feed',
      href: 'https://x.test/feed#a',
      toggle: 'hide',
    });
  });
  it('shows Not on the Feed for a posted row off the feed', () => {
    expect(feedStatus([{ status: 'posted', on_feed: false, feed_url: null }])).toEqual({ text: 'Not on the Feed', href: null, toggle: 'hide' });
  });
  it('returns null for an unsent row that is not hidden', () => {
    expect(feedStatus([{ status: 'draft', on_feed: false, feed_hidden: false }])).toBeNull();
  });
  it('treats missing optional fields as false', () => {
    expect(feedStatus([{ status: 'scheduled' }])).toBeNull();
    expect(feedStatus([{ status: 'posted' }])?.text).toBe('Not on the Feed');
  });
});
