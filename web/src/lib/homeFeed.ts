// homeFeed — the "Latest from the feed" strip on the home page (#0748):
// which posts to show, given the events already in "Next up". Plain
// TypeScript so it is testable without a DOM. The page's own logic is
// feedPage.ts (#0747); this reuses its types and query path.
import { feedPath, type FeedPost } from './feedPage';

/** Items shown. Mirrored by internal/seo/fallback.go's homeFeedShow. */
export const HOME_FEED_SHOW = 3;
/** Items fetched: up to 3 Next up events × 3 outreach waves can be skipped,
 * plus the 3 shown. Mirrored by homeFeedFetch. */
export const HOME_FEED_FETCH = 12;

/** The one request the strip makes: the newest HOME_FEED_FETCH posts. */
export function homeFeedPath(): string {
  return feedPath('all', null, HOME_FEED_FETCH);
}

/** The event an event post is about: the slug in its link's /events/{slug}
 * path, or null. The host is ignored, so localhost and production compare
 * the same way. Only `event` posts match; a note linking an event is kept. */
export function feedEventSlug(post: FeedPost): string | null {
  if (post.kind !== 'event' || !post.link) return null;
  let path: string;
  try {
    path = new URL(post.link.url, 'https://invalid.example').pathname;
  } catch {
    return null;
  }
  const m = /^\/events\/([^/]+)\/?$/.exec(path);
  if (!m) return null;
  try {
    return decodeURIComponent(m[1]);
  } catch {
    return null;
  }
}

/** The strip's posts: input order (newest first), skipping posts about
 * events already shown in Next up, at most `limit`. */
export function homeStripPosts(
  posts: FeedPost[],
  shownSlugs: readonly string[],
  limit = HOME_FEED_SHOW,
): FeedPost[] {
  const skip = new Set(shownSlugs);
  return posts
    .filter((p) => {
      const s = feedEventSlug(p);
      return s === null || !skip.has(s);
    })
    .slice(0, limit);
}

// Not en-GB: newer ICU spells September "Sept" there.
const shortDay = new Intl.DateTimeFormat('en-US', {
  timeZone: 'America/Los_Angeles',
  day: 'numeric',
  month: 'short',
});

/** "20 Nov": the post's Pacific day, short. */
export function shortDayLabel(iso: string): string {
  const parts = shortDay.formatToParts(new Date(iso));
  const day = parts.find((p) => p.type === 'day')?.value ?? '';
  const month = parts.find((p) => p.type === 'month')?.value ?? '';
  return `${day} ${month}`;
}
