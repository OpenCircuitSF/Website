// @vitest-environment jsdom
//
// #0750: the one Feed line per outreach section, mounted under jsdom with
// '../../lib/api' mocked the way OutreachAnnouncement.behavior.test.ts does.
// jsdom is not a browser (AGENTS.md section 1): layout is not proved here.
import { render, cleanup, waitFor, screen, fireEvent } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { OutreachChannel, OutreachPost, WorkshopOutreach } from '../../lib/types';

const setOutreachPostFeedHidden = vi.fn();
vi.mock('../../lib/api', () => ({
  setOutreachPostFeedHidden: (id: number, hidden: boolean) => setOutreachPostFeedHidden(id, hidden),
  updateOutreachPost: vi.fn(),
  sendOutreachPost: vi.fn(),
  draftAllOutreach: vi.fn(),
  scheduleOutreachSection: vi.fn(),
  unscheduleOutreachSection: vi.fn(),
  takedownOutreachPost: vi.fn(),
  prepareOutreachPost: vi.fn(),
  deleteOutreachPost: vi.fn(),
  ApiError: class ApiError extends Error {},
}));

const { default: OutreachAnnouncement } = await import('./OutreachAnnouncement.svelte');

afterEach(() => {
  cleanup();
  setOutreachPostFeedHidden.mockReset();
});

const ch = (name: string, limit: number, account: string) => ({
  name, label: name === 'bluesky' ? 'Bluesky' : 'Mastodon', utm_source: name, utm_medium: 'social', char_limit: limit, automatic: true, configured: true, account,
});
const channels = [ch('bluesky', 300, '@club.test'), ch('mastodon', 500, 'social.test')];
const waves = [
  { name: 'announce', label: 'Announce', suggested_at: null },
  { name: 'reminder', label: 'Reminder', suggested_at: '2099-11-28T18:00:00Z' },
];
const MURL = 'https://go.example/m';
const bsky = 'Join us for Soldering 101.\n\nLearn to solder.\n\n#soldering #sf';
const mast = `Join us for Soldering 101.\n\nLearn to solder.\n\nSpots are limited, so you can sign up here: ${MURL}\n\n#soldering #sf`;

function post(over: Partial<OutreachPost>): OutreachPost {
  return {
    id: 1, outreach_id: 9, channel: 'bluesky', wave: 'announce', body: bsky, status: 'draft', prepared: true, stale: false, customized: false, held: false,
    short_link_key: 'k', short_url: 'https://go.example/b', destination_url: 'https://x/w', utm: { source: 'bluesky', medium: 'social', campaign: 'c', content: 'announce' },
    scheduled_at: null, posted_at: null, remote_url: null, last_error: null, created_at: '', updated_at: null, ...over,
  };
}
const bPost = () => post({});
const mPost = () => post({ id: 2, channel: 'mastodon', body: mast, short_url: MURL });

function mountView(
  posts: OutreachPost[],
  wave = 'announce',
  onUnsavedChange?: (unsaved: boolean) => void,
  opts: { channels?: OutreachChannel[]; props?: Record<string, unknown> } = {},
) {
  let current: WorkshopOutreach = {
    available: true, unavailable_reason: '',
    workshop: { id: 5, slug: 's', title: 'Soldering 101', status: 'published', starts_at: '2026-12-05T18:00:00Z' },
    outreach: { id: 9, workshop_id: 9, campaign_slug: 's', created_at: '' },
    channels: opts.channels ?? channels, waves, posts,
  };
  const reload = vi.fn();
  const r = render(OutreachAnnouncement, {
    view: current, results: null, wave, workshopId: 5, reload, onUnsavedChange, ...opts.props,
    onChange: (p: OutreachPost) => {
      current = { ...current, posts: current.posts.map((x) => (x.id === p.id ? p : x)) };
      void r.rerender({ view: current });
    },
  });
  return { reload, rerender: (posts2: OutreachPost[]) => r.rerender({ view: { ...current, posts: posts2 } }), current: () => current };
}

const FEED = 'https://site.test/feed#s-announce';
const sent = (p: OutreachPost): OutreachPost => ({ ...p, status: 'posted', posted_at: '2026-11-20T10:00:00Z', remote_url: 'https://social.test/p', on_feed: true, feed_url: FEED });

describe('OutreachAnnouncement Feed line', () => {
  it('renders one toggle for the section and hides the posted post\'s wave', async () => {
    setOutreachPostFeedHidden.mockResolvedValue(sent(bPost()));
    const { reload } = mountView([sent(bPost()), sent(mPost())]);
    const buttons = screen.getAllByRole('button', { name: 'Hide from Feed' });
    expect(buttons).toHaveLength(1);
    expect(screen.getByRole('link', { name: 'View on the Feed' }).getAttribute('href')).toBe(FEED);
    await fireEvent.click(buttons[0]);
    await waitFor(() => expect(reload).toHaveBeenCalled());
    expect(setOutreachPostFeedHidden).toHaveBeenCalledWith(1, true);
  });
});
