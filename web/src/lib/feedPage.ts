// feedPage — the view logic behind web/src/views/FeedIndex.svelte (#0747):
// the public feed's JSON shape (GET /api/public/v1/feed, #0745), the query
// path, Pacific-day grouping and labels, page merging and anchors. Plain
// TypeScript so it is testable without a DOM. Not to be confused with
// postFeed.ts, the admin control (#0750).
import { ApiError } from './api';
import type { FeedChannel } from './channelIcons';

export const FEED_PAGE_SIZE = 20;
export type FeedKind = 'event' | 'guide' | 'note';
export type FeedFilter = 'all' | FeedKind;
export interface FeedLink {
  url: string;
  title: string;
  image_url?: string | null;
  image_alt?: string | null;
}
export interface FeedPost {
  id: string;
  kind: FeedKind;
  posted_at: string;
  text: string;
  hashtags: string[];
  url: string;
  link: FeedLink | null;
  /** #0780: a picture posted with a note. */
  image?: FeedImage | null;
  channels: FeedChannel[];
}
/** #0780: a note's own picture and its alt text. */
export interface FeedImage {
  url: string;
  alt: string;
}
export interface FeedPage {
  posts: FeedPost[];
  next_cursor: string | null;
}
export interface FeedDay {
  key: string;
  label: string;
  posts: FeedPost[];
}

export const FEED_FILTERS: readonly { value: FeedFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'event', label: 'Events' },
  { value: 'guide', label: 'Guides' },
  { value: 'note', label: 'Notes' },
];

export function feedPath(filter: FeedFilter, before: string | null, limit = FEED_PAGE_SIZE): string {
  const q = new URLSearchParams();
  q.set('limit', String(limit));
  if (filter !== 'all') q.set('kind', filter);
  if (before !== null) q.set('before', before);
  return `/api/public/v1/feed?${q.toString()}`;
}

// Fixed en-US and fixed Pacific on purpose: the posts are a San Francisco
// group's, and the server fallback says the same.
const TZ = 'America/Los_Angeles';
const dayKeyFmt = new Intl.DateTimeFormat('en-CA', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit' });
const dayLabelFmt = new Intl.DateTimeFormat('en-US', {
  timeZone: TZ,
  weekday: 'short',
  month: 'short',
  day: 'numeric',
  year: 'numeric',
});
const timeFmt = new Intl.DateTimeFormat('en-US', { timeZone: TZ, hour: 'numeric', minute: '2-digit' });

export function pacificDayKey(iso: string): string {
  return dayKeyFmt.format(new Date(iso));
}

export function pacificDayLabel(iso: string): string {
  return dayLabelFmt.format(new Date(iso));
}

export function pacificTimeLabel(iso: string): string {
  return timeFmt.format(new Date(iso));
}

/** Groups newest-first posts into consecutive Pacific days, in input order. */
export function groupByPacificDay(posts: FeedPost[]): FeedDay[] {
  const days: FeedDay[] = [];
  for (const p of posts) {
    const key = pacificDayKey(p.posted_at);
    const last = days[days.length - 1];
    if (last && last.key === key) {
      last.posts.push(p);
    } else {
      days.push({ key, label: pacificDayLabel(p.posted_at), posts: [p] });
    }
  }
  return days;
}

/** existing, then incoming posts not already present (the API cache can overlap a page). */
export function mergePosts(existing: FeedPost[], incoming: FeedPost[]): FeedPost[] {
  const seen = new Set(existing.map((p) => p.id));
  return [...existing, ...incoming.filter((p) => !seen.has(p.id))];
}

export function displayURL(url: string): string {
  try {
    new URL(url);
  } catch {
    return url;
  }
  return url.replace(/^https?:\/\//, '').replace(/^www\./, '').replace(/\/$/, '');
}

export function filterEmptyText(filter: FeedKind): string {
  switch (filter) {
    case 'event':
      return 'No event posts yet.';
    case 'guide':
      return 'No guide posts yet.';
    case 'note':
      return 'No notes yet.';
  }
}

export function anchorId(hash: string): string | null {
  if (hash === '' || hash === '#') return null;
  try {
    return decodeURIComponent(hash.slice(1));
  } catch {
    return null;
  }
}

/** Under STORAGE=json the public API is not mounted, so the route 404s: no feed, not an error. */
export function isFeedUnavailable(err: unknown): boolean {
  return err instanceof ApiError && err.status === 404;
}
