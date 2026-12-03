import { describe, expect, it } from 'vitest';
import { listingClicksLine, listingLinkFailureMessage } from './outreachListings';
import type { OutreachListingLinkReport } from './types';

function report(failed: OutreachListingLinkReport['failed']): OutreachListingLinkReport {
  const link = { source: 'luma', label: 'Luma', short_url: failed ? null : 'https://go.example/u/k1' };
  return { created: !failed, link, failed, links: [link] };
}

describe('listingLinkFailureMessage', () => {
  it('is null when the link was made', () => {
    expect(listingLinkFailureMessage(report(null))).toBeNull();
  });
  it('names the label and the reason on failure', () => {
    const m = listingLinkFailureMessage(report({ kind: 'listing', label: 'Luma listing', reason: 'rate_limited' }));
    expect(m).toContain('Luma');
    expect(m).toContain('could not be made');
    expect(m).toMatch(/rate|limit|too many/i);
  });
  it('reads "failed" for an unknown reason', () => {
    const m = listingLinkFailureMessage(report({ kind: 'listing', label: 'Luma listing', reason: 'what' }));
    expect(m).toContain('(failed)');
  });
});

describe('listingClicksLine', () => {
  it('joins each site with its clicks', () => {
    expect(listingClicksLine([{ label: 'Luma', clicks: 3 }, { label: 'Meetup', clicks: 1 }])).toBe('Luma 3, Meetup 1');
  });
  it('skips a null count', () => {
    expect(listingClicksLine([{ label: 'Luma', clicks: null }, { label: 'Meetup', clicks: 1 }])).toBe('Meetup 1');
  });
  it('is empty for no rows', () => {
    expect(listingClicksLine([])).toBe('');
  });
});
