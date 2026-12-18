<!--
  The new-post form for standalone social posts (#0738): posts not about an
  event or a guide. Tick one or more channels, write the text, and optionally
  give a link, tracked with a short link (the default) or left as written.
  Each ticked channel gets its own draft, and its own counter measured the
  way the server measures it (lib/guidePosts.ts). An optional image (#0780),
  with its alt text, goes on every draft; Discord posts go out without it.
  An optional time schedules every draft just made.
-->
<script lang="ts">
  import Button from '../../lib/Button.svelte';
  import { createStandalonePost, scheduleGuidePost } from '../../lib/api';
  import { adminSettingsHash } from '../../lib/adminRouter';
  import { fromLocalInputValue } from '../../lib/outreach';
  import {
    allCreated,
    campaignHint,
    createAcross,
    newPostGroup,
    createButtonLabel,
    defaultScheduleAt,
    defaultTickedChannels,
    isValidCampaign,
    notConnectedNote,
    outcomeSummary,
    standaloneCounterText,
    standaloneOverLimit,
  } from '../../lib/guidePosts';
  import type { GuidePostChannel } from '../../lib/types';
  import { imageFields, postImageProblem } from '../../lib/postImage';
  import PostImageFields from './PostImageFields.svelte';

  interface Props {
    channels: GuidePostChannel[];
    suggestedCampaign: string;
    postHour: number;
    onCreated: (message: string, done: boolean) => void;
    onCancel: () => void;
  }
  let { channels, suggestedCampaign, postHour, onCreated, onCancel }: Props = $props();

  // Seeded once from the props: the form owns its fields after that.
  // svelte-ignore state_referenced_locally
  let ticked = $state<string[]>(defaultTickedChannels(channels));
  // svelte-ignore state_referenced_locally
  let campaign = $state(suggestedCampaign);
  let body = $state('');
  let link = $state('');
  let track = $state(true);
  let imagePath = $state('');
  let imageAlt = $state('');
  // svelte-ignore state_referenced_locally
  let scheduleValue = $state(defaultScheduleAt(new Date(), postHour));
  let inFlight = $state(false);
  let group = '';
  let error = $state<string | null>(null);

  const hasLink = $derived(link.trim() !== '');
  const tracked = $derived(hasLink && track);
  const linkOk = $derived(!hasLink || /^https?:\/\/[^\s/]+\S*$/.test(link.trim()));
  const chosen = $derived(channels.filter((c) => c.configured && ticked.includes(c.name)));
  const overOn = $derived(chosen.filter((c) => standaloneOverLimit(c, body, link, tracked)));
  const scheduleAt = $derived(scheduleValue.trim() === '' ? null : fromLocalInputValue(scheduleValue));
  const scheduleOk = $derived(scheduleValue.trim() === '' || scheduleAt !== null);
  const campaignOk = $derived(isValidCampaign(campaign));
  const imageProblem = $derived(postImageProblem(imagePath, imageAlt));
  const canCreate = $derived(
    chosen.length > 0 && overOn.length === 0 && body.trim() !== '' && linkOk && campaignOk && scheduleOk && !inFlight &&
      imageProblem === null,
  );

  function toggle(name: string, on: boolean): void {
    ticked = on ? [...ticked.filter((n) => n !== name), name] : ticked.filter((n) => n !== name);
  }

  async function create(): Promise<void> {
    if (!canCreate) return;
    inFlight = true;
    error = null;
    const at = scheduleAt;
    const req = { body, link: link.trim(), track_link: tracked, campaign: campaign.trim(), ...imageFields(imagePath, imageAlt) };
    // One group per share; a retry of the failed channels joins it (#0744).
    if (group === '') group = newPostGroup();
    const outcomes = await createAcross(
      chosen,
      group,
      (channel, g) => createStandalonePost({ ...req, channel, post_group: g }),
      at === null ? null : (id) => scheduleGuidePost(id, at),
    );
    inFlight = false;
    const message = outcomeSummary(outcomes, at);
    if (outcomes.every((o) => o.post === null)) {
      error = message;
      return;
    }
    // Keep the form for the channels that failed, so Create retries only those.
    ticked = outcomes.filter((o) => o.post === null).map((o) => o.channel);
    if (allCreated(outcomes)) group = '';
    onCreated(message, allCreated(outcomes));
  }
</script>

<form class="composer" onsubmit={(e) => { e.preventDefault(); void create(); }}>
  <fieldset>
    <legend>Channels</legend>
    {#each channels as c (c.name)}
      <label class="check">
        <input
          type="checkbox"
          value={c.name}
          checked={c.configured && ticked.includes(c.name)}
          disabled={!c.configured}
          onchange={(e) => toggle(c.name, (e.currentTarget as HTMLInputElement).checked)}
        /> {c.label}
      </label>
      {#if notConnectedNote(c)}
        <p class="note">{c.label} is not connected. Connect it under
          <a href={adminSettingsHash('outreach')}>Settings → Outreach</a> to draft, schedule or post there.</p>
      {/if}
    {/each}
  </fieldset>

  <label>Text
    <textarea rows="6" bind:value={body} placeholder="Write {'{link}'} where the link goes."></textarea>
  </label>

  <label>Link (optional)
    <input type="url" bind:value={link} placeholder="https://…" aria-invalid={!linkOk} />
  </label>
  {#if !linkOk}
    <p class="note">The link must be a full http or https URL.</p>
  {/if}
  <label class="check">
    <input type="checkbox" bind:checked={track} disabled={!hasLink} /> Track clicks with a short link
  </label>

  <PostImageFields bind:path={imagePath} bind:alt={imageAlt} disabled={inFlight} idPrefix="standalone" />
  {#if imageProblem}
    <p class="note">{imageProblem}</p>
  {/if}

  {#each chosen as c (c.name)}
    {@const over = standaloneOverLimit(c, body, link, tracked)}
    <p class="counter" class:over data-testid={`standalone-post-counter-${c.name}`}>
      {c.label}: {standaloneCounterText(c, body, link, tracked)}{#if over}{' '}Too long for {c.label}.{/if}
    </p>
  {/each}

  <label>Campaign
    <input type="text" bind:value={campaign} aria-invalid={!campaignOk} />
  </label>
  {#if !campaignOk}
    <p class="note">{campaignHint}</p>
  {/if}

  <label>Schedule for (Pacific, optional)
    <input type="datetime-local" bind:value={scheduleValue} aria-invalid={!scheduleOk} />
  </label>
  <p class="note">
    {scheduleValue.trim() === '' ? 'Empty: drafts only. Schedule them later from their cards.' : 'Every draft made here is scheduled for this time.'}
  </p>

  {#if error}
    <p class="text-error" role="alert">{error}</p>
  {/if}

  <div class="row">
    <Button type="submit" variant="primary" disabled={!canCreate}>{inFlight ? 'Creating…' : createButtonLabel(chosen.length, scheduleValue)}</Button>
    {#if scheduleValue.trim() !== ''}
      <Button onclick={() => (scheduleValue = '')} disabled={inFlight}>Drafts only</Button>
    {/if}
    <Button onclick={onCancel} disabled={inFlight}>Cancel</Button>
  </div>
</form>

<style>
  .composer {
    display: grid;
    gap: var(--space-3);
    margin-bottom: var(--space-4);
  }
  label {
    display: grid;
    gap: var(--space-1);
  }
  .check {
    display: inline-flex;
    gap: var(--space-2);
    align-items: center;
  }
  fieldset {
    border: var(--border-w) solid var(--border);
    border-radius: var(--radius);
    padding: var(--space-3);
  }
  .note {
    color: var(--text-muted);
    margin: 0;
  }
  .counter {
    margin: 0;
    color: var(--text-muted);
  }
  .counter.over {
    color: var(--error, var(--text));
    font-weight: 600;
  }
  .row {
    display: flex;
    gap: var(--space-2);
  }
</style>
