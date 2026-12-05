// #0771: the entry chunk's only view of the guide catalog. It holds the guide
// slugs only, generated from web/src/content/guides/guides.json at build time
// by web/vite.config.ts's guideSlugs plugin. Everything else in the catalog
// stays in lib/guides.ts, which only lazy chunks may import: a static import
// from the entry puts the whole catalog on every page
// (entryGuideCatalog.guard.test.ts).
import { TOPIC_SLUGS, WORKSHOP_SLUGS } from 'virtual:guide-slugs';

export const TOPIC_GUIDE_SLUGS: ReadonlySet<string> = new Set(TOPIC_SLUGS);
export const WORKSHOP_GUIDE_SLUGS: ReadonlySet<string> = new Set(WORKSHOP_SLUGS);

/**
 * The workshop guide slug an event links to as its "Student guide" (#0656):
 * the event's slug is the guide's slug, or the guide's slug plus a numbered
 * repeat suffix (`programming-leds-2`).
 */
export function workshopGuideSlugForEventSlug(eventSlug: string): string | undefined {
  return WORKSHOP_SLUGS.find((slug) => {
    if (eventSlug === slug) return true;
    if (!eventSlug.startsWith(slug + '-')) return false;
    return /^\d+$/.test(eventSlug.slice(slug.length + 1));
  });
}
