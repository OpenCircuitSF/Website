// @vitest-environment jsdom
//
// #0750: the Feed line on a guide post card, mounted under jsdom. jsdom is
// not a browser (AGENTS.md section 1): layout is not proved here.
import { render, cleanup, screen, fireEvent } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { GuidePostRow } from '../../lib/types';

const { default: GuidePostCard } = await import('./GuidePostCard.svelte');

afterEach(() => cleanup());

const channel = { name: 'bluesky', label: 'Bluesky', char_limit: 300, configured: true };
const FEED = 'https://site.test/feed#baud-rate-2026-11-22';

function row(over: Partial<GuidePostRow>): GuidePostRow {
  return {
    id: 7, kind: 'guide', guide_slug: 'baud-rate', channel: 'bluesky', body: 'Hello', link_url: null, tracked: true,
    destination_url: null, campaign_slug: 'guides', short_link_key: 'k', short_url: 'https://go.test/u/k', status: 'posted',
    scheduled_at: null, posted_at: '2026-11-22T10:00:00-08:00', remote_id: 'r', remote_url: 'https://bsky.app/p', last_error: null,
    attempt_generation: 0, created_at: '', updated_at: null, clicks: null, signups: null, engagement: null, ...over,
  };
}

function mount(post: GuidePostRow) {
  const onFeedToggle = vi.fn(async () => {});
  render(GuidePostCard, { post, channel, topicTitle: 'Baud rate', onAction: vi.fn(), onSave: vi.fn(async () => {}), onFeedToggle });
  return onFeedToggle;
}

describe('GuidePostCard Feed line', () => {
  it('shows a posted post on the Feed with a link and Hide from Feed', async () => {
    const p = row({ on_feed: true, feed_url: FEED });
    const toggle = mount(p);
    expect(screen.getByText(/On the Feed/)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'View on the Feed' }).getAttribute('href')).toBe(FEED);
    await fireEvent.click(screen.getByRole('button', { name: 'Hide from Feed' }));
    expect(toggle).toHaveBeenCalledWith(p, true);
  });

  it('offers Show on Feed for a hidden post', async () => {
    const p = row({ feed_hidden: true, on_feed: false, feed_url: null });
    const toggle = mount(p);
    expect(screen.getByText('Hidden from the Feed')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Show on Feed' }));
    expect(toggle).toHaveBeenCalledWith(p, false);
  });

  it('shows nothing for a draft', () => {
    mount(row({ status: 'draft', posted_at: null, remote_id: null, remote_url: null }));
    expect(screen.queryByText(/the Feed/)).toBeNull();
    expect(screen.queryByRole('button', { name: /Feed/ })).toBeNull();
  });
});
