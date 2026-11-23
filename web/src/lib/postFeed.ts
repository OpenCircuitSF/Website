// The Feed line on an admin post card (#0750): whether a sent post shows on
// the website's posts feed, a link to it there, and which toggle to offer.
// Plain TypeScript so it is testable without a DOM.

export interface FeedFields {
  status: string;
  on_feed?: boolean;
  feed_hidden?: boolean;
  feed_url?: string | null;
}

export interface FeedStatus {
  text: string;
  href: string | null;
  toggle: 'hide' | 'show' | null;
}

export const FEED_TOGGLE_LABELS = { hide: 'Hide from Feed', show: 'Show on Feed' } as const;

/** The Feed line for one post's rows (a guide card passes [post]; an outreach section passes its automatic posts). */
export function feedStatus(rows: FeedFields[]): FeedStatus | null {
  if (rows.length === 0) return null;
  if (rows.some((r) => r.feed_hidden)) return { text: 'Hidden from the Feed', href: null, toggle: 'show' };
  const on = rows.find((r) => r.on_feed);
  if (on) return { text: 'On the Feed', href: on.feed_url ?? null, toggle: 'hide' };
  if (rows.some((r) => r.status === 'posted')) return { text: 'Not on the Feed', href: null, toggle: 'hide' };
  return null;
}
