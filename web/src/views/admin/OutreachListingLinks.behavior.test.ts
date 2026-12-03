// @vitest-environment jsdom
//
// #0758: mounts OutreachListingLinks.svelte under jsdom with '../../lib/api'
// mocked. jsdom is not a browser (AGENTS.md §1): this proves which buttons
// show and what a press calls, not how the row looks.
import { render, cleanup, fireEvent, waitFor, screen } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { OutreachListingLinkReport, WorkshopOutreach } from '../../lib/types';

const ensureOutreachListingLink = vi.fn<(id: number, source: string) => Promise<OutreachListingLinkReport>>();
vi.mock('../../lib/api', () => ({
  ensureOutreachListingLink: (id: number, source: string) => ensureOutreachListingLink(id, source),
  ApiError: class ApiError extends Error {
    status: number;
    constructor(status: number, message: string) {
      super(message);
      this.status = status;
    }
  },
}));

const { default: OutreachListingLinks } = await import('./OutreachListingLinks.svelte');

afterEach(() => {
  cleanup();
  ensureOutreachListingLink.mockReset();
});

function view(over: Partial<WorkshopOutreach> = {}): WorkshopOutreach {
  return {
    available: true,
    unavailable_reason: '',
    workshop: { id: 7, slug: 's', title: 'S', status: 'published', starts_at: null },
    outreach: { id: 3, workshop_id: 7, campaign_slug: 's', created_at: '2026-11-01T00:00:00Z' },
    listing_links: [
      { source: 'luma', label: 'Luma', short_url: null },
      { source: 'meetup', label: 'Meetup', short_url: 'https://go.example/u/k2' },
      { source: 'eventbrite', label: 'Eventbrite', short_url: null },
    ],
    ...over,
  } as WorkshopOutreach;
}

describe('OutreachListingLinks (#0758)', () => {
  it('shows a Copy button for a made link and Make link for the others', () => {
    render(OutreachListingLinks, { view: view(), onChange: () => {} });
    expect(screen.getByText('https://go.example/u/k2')).toBeTruthy();
    expect(screen.getAllByRole('button', { name: 'Copy' })).toHaveLength(1);
    expect(screen.getAllByRole('button', { name: 'Make link' })).toHaveLength(2);
  });

  it('makes the Luma link with one press and calls onChange', async () => {
    const link = { source: 'luma', label: 'Luma', short_url: 'https://go.example/u/k1' };
    ensureOutreachListingLink.mockResolvedValue({ created: true, link, failed: null, links: [link] });
    const onChange = vi.fn();
    render(OutreachListingLinks, { view: view(), onChange });
    await fireEvent.click(screen.getAllByRole('button', { name: 'Make link' })[0]);
    await waitFor(() => expect(onChange).toHaveBeenCalled());
    expect(ensureOutreachListingLink).toHaveBeenCalledWith(7, 'luma');
  });

  it('shows the failure message when ShortLinks fails', async () => {
    const link = { source: 'luma', label: 'Luma', short_url: null };
    ensureOutreachListingLink.mockResolvedValue({
      created: false,
      link,
      failed: { kind: 'listing', label: 'Luma listing', reason: 'rate_limited' },
      links: [link],
    });
    const onChange = vi.fn();
    render(OutreachListingLinks, { view: view(), onChange });
    await fireEvent.click(screen.getAllByRole('button', { name: 'Make link' })[0]);
    await waitFor(() => expect(screen.getByText(/The Luma link could not be made/)).toBeTruthy());
    expect(onChange).not.toHaveBeenCalled();
  });

  it('disables Make link when outreach is unavailable', () => {
    render(OutreachListingLinks, { view: view({ available: false }), onChange: () => {} });
    for (const b of screen.getAllByRole('button', { name: 'Make link' })) {
      expect((b as HTMLButtonElement).disabled).toBe(true);
    }
  });
});
