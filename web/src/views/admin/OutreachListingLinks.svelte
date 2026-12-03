<!--
  #0758: the event's listing links, one per listing site (Luma, Meetup,
  Eventbrite). A made link shows with a Copy button; the others have a Make
  link button. Nothing is made on page load. Wording is lib/outreachListings.ts.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { ensureOutreachListingLink, ApiError } from '../../lib/api';
  import { writeClipboard } from '../../lib/outreachHandCopy';
  import { listingLinkFailureMessage } from '../../lib/outreachListings';
  import type { WorkshopOutreach } from '../../lib/types';
  import Button from '../../lib/Button.svelte';

  let { view, onChange }: { view: WorkshopOutreach; onChange: () => void } = $props();

  let busy = $state<string | null>(null);
  let message = $state('');
  let copied = $state<string | null>(null);
  let manualCopy = $state<string | null>(null);
  let manualEl = $state<HTMLInputElement | null>(null);
  let copiedTimer: ReturnType<typeof setTimeout> | undefined;

  const rows = $derived(view.listing_links ?? []);
  const canMake = $derived(view.available && view.outreach !== null);

  async function make(source: string): Promise<void> {
    busy = source;
    message = '';
    try {
      const r = await ensureOutreachListingLink(view.workshop.id, source);
      message = listingLinkFailureMessage(r) ?? '';
      if (r.created || r.link.short_url) onChange();
    } catch (err) {
      message = err instanceof ApiError ? err.message : 'The link could not be made. Try again in a moment.';
    } finally {
      busy = null;
    }
  }

  async function copy(source: string, url: string): Promise<void> {
    message = '';
    if (!(await writeClipboard(url))) {
      manualCopy = url;
      message = 'Your browser did not allow copying. The link is selected below: press Command-C or Ctrl-C.';
      await tick();
      manualEl?.focus();
      manualEl?.select();
      return;
    }
    manualCopy = null;
    copied = source;
    clearTimeout(copiedTimer);
    copiedTimer = setTimeout(() => (copied = null), 2000);
  }
</script>

<div class="row-details">
  <p><strong>Event listings</strong> <span class="text-muted">· a link to paste into the event's page on Luma, Meetup or Eventbrite</span></p>
  {#each rows as row (row.source)}
    <p class="row listing-row">
      <span class="label">{row.label}</span>
      {#if row.short_url}
        <span class="mono url">{row.short_url}</span>
        <Button onclick={() => void copy(row.source, row.short_url ?? '')}>Copy</Button>
      {:else}
        <Button disabled={busy !== null || !canMake} onclick={() => void make(row.source)}>Make link</Button>
      {/if}
    </p>
  {/each}
  <p role="status" class="text-muted">{copied ? 'Link copied.' : ''}</p>
  {#if manualCopy}
    <input readonly value={manualCopy} bind:this={manualEl} aria-label="Link to copy" onfocus={(e) => e.currentTarget.select()} />
  {/if}
  <p role="status" class="text-warn">{message}</p>
</div>

<style>
  .row-details {
    border-top: var(--border-w) solid var(--border);
    padding: var(--space-2) 0;
  }
  .listing-row {
    gap: var(--space-2);
    align-items: center;
    flex-wrap: wrap;
  }
  .label {
    min-width: 6rem;
  }
  .url {
    overflow-wrap: anywhere;
  }
</style>
