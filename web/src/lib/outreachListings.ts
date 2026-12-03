// #0758: listing links, one per event per listing site (Luma, Meetup,
// Eventbrite). Pure helpers for OutreachListingLinks.svelte and the results
// views.
import type { OutreachListingLinkReport } from './types';
import { linkFailureReasonLabel } from './outreachLinks';

/** The warning after making a listing link, or null when it worked. */
export function listingLinkFailureMessage(r: OutreachListingLinkReport): string | null {
  if (!r.failed) return null;
  return `The ${r.link.label} link could not be made (${linkFailureReasonLabel(r.failed.reason)}). Try again in a moment.`;
}

/** "Luma 3, Meetup 1" for a results row; '' when there is nothing to show. */
export function listingClicksLine(rows: { label: string; clicks: number | null }[]): string {
  return rows
    .filter((r) => r.clicks !== null && r.clicks !== undefined)
    .map((r) => `${r.label} ${r.clicks}`)
    .join(', ');
}
