<!--
  One guide or standalone (#0738) post (#0660): its text, status, link, counts and the actions its
  status allows (lib/guidePosts.ts postActions). Edit swaps the text for a
  textarea in place; every other action is handed to the shell. A sent post
  also gets a Feed line (#0750, lib/postFeed.ts): whether it shows on the
  website's Feed, a link there, and a Hide/Show toggle. A standalone post
  shows its image (#0780), and Edit can change or remove it.
-->
<script lang="ts">
  import Button from '../../lib/Button.svelte';
  import { adminSettingsHash } from '../../lib/adminRouter';
  import {
    ACTION_LABELS,
    asSentence,
    counterText,
    formatClicks,
    formatSignups,
    notConnectedNote,
    overLimit,
    postActions,
    statusLine,
    type PostAction,
  } from '../../lib/guidePosts';
  import { FEED_TOGGLE_LABELS, feedStatus } from '../../lib/postFeed';
  import type { GuidePostChannel, GuidePostRow } from '../../lib/types';
  import type { PostImageChange } from '../../lib/api';
  import { imageChange, postImageProblem } from '../../lib/postImage';
  import PostImageFields from './PostImageFields.svelte';

  interface Props {
    post: GuidePostRow;
    channel: GuidePostChannel;
    topicTitle: string;
    onAction: (action: PostAction, post: GuidePostRow) => void;
    onSave: (post: GuidePostRow, body: string, image?: PostImageChange) => Promise<void>;
    /** #0750: hide the post from the website's Feed (true) or show it again. */
    onFeedToggle?: (post: GuidePostRow, hidden: boolean) => Promise<void>;
  }
  let { post, channel, topicTitle, onAction, onSave, onFeedToggle }: Props = $props();

  let editing = $state(false);
  let draft = $state('');
  let draftImagePath = $state('');
  let draftImageAlt = $state('');
  let saving = $state(false);
  let saveError = $state<string | null>(null);

  const actions = $derived(postActions(post, channel.configured));
  const feed = $derived(feedStatus([post]));
  let feedBusy = $state(false);
  let feedError = $state<string | null>(null);

  async function toggleFeed(hidden: boolean): Promise<void> {
    if (!onFeedToggle || feedBusy) return;
    feedBusy = true;
    feedError = null;
    try {
      await onFeedToggle(post, hidden);
    } catch (e) {
      feedError = asSentence(e instanceof Error ? e.message : String(e));
    } finally {
      feedBusy = false;
    }
  }
  const anyDisabled = $derived(actions.some((a) => !a.enabled));
  const draftOver = $derived(overLimit(channel, draft, post.short_url));
  const isStandalone = $derived(post.kind === 'standalone');
  const imageProblem = $derived(isStandalone ? postImageProblem(draftImagePath, draftImageAlt) : null);

  function startEdit(): void {
    draft = post.body;
    draftImagePath = post.image_path ?? '';
    draftImageAlt = post.image_alt ?? '';
    saveError = null;
    editing = true;
  }

  async function save(): Promise<void> {
    if (draftOver || saving || imageProblem !== null) return;
    saving = true;
    saveError = null;
    try {
      await onSave(post, draft, isStandalone ? imageChange(post, draftImagePath, draftImageAlt) : undefined);
      editing = false;
    } catch (e) {
      saveError = asSentence(e instanceof Error ? e.message : String(e));
    } finally {
      saving = false;
    }
  }

  function act(action: PostAction): void {
    if (action === 'edit') startEdit();
    else onAction(action, post);
  }
</script>

<article class="card" data-post-id={post.id}>
  <header class="head">
    <strong>{topicTitle}</strong>
    <span>{channel.label}</span>
    <span class="chip">{post.campaign_slug}</span>
    <span class="status-words">{statusLine(post)}</span>
  </header>
  {#if post.last_error && (post.status === 'failed' || post.status === 'draft')}
    <p class="last-error">{post.last_error}</p>
  {/if}

  {#if editing}
    <label>Text
      <textarea rows="6" bind:value={draft}></textarea>
    </label>
    <p class="counter" class:over={draftOver}>
      {counterText(channel, draft, post.short_url)}{#if draftOver}{' '}Too long for {channel.label}.{/if}
    </p>
    {#if isStandalone}
      <PostImageFields bind:path={draftImagePath} bind:alt={draftImageAlt} disabled={saving} idPrefix={`post-${post.id}`} />
      {#if imageProblem}
        <p class="note">{imageProblem}</p>
      {/if}
    {/if}
    {#if saveError}
      <p class="text-error" role="alert">{saveError}</p>
    {/if}
    <div class="row">
      <Button variant="primary" onclick={() => void save()} disabled={draftOver || saving || imageProblem !== null}>{saving ? 'Saving…' : 'Save'}</Button>
      <Button onclick={() => (editing = false)} disabled={saving}>Cancel</Button>
    </div>
  {:else}
    <pre class="post-body">{post.body}</pre>
    {#if isStandalone && post.image_path}
      <img class="post-image" src={post.image_path} alt={post.image_alt ?? ''} width="120" loading="lazy" />
    {/if}
  {/if}

  {#if post.tracked === false}
    <p class="link">{post.link_url ?? 'No link'}</p>
  {:else}
    <p class="link">{post.short_url ?? 'No short link yet'}</p>
  {/if}
  {#if post.short_url}
    <p class="counts">{formatClicks(post.clicks)} · {formatSignups(post.signups)}</p>
  {/if}
  {#if feed && !editing}
    <div class="row">
      <p class="counts feed">{feed.text}{#if feed.href}{' · '}<a href={feed.href} target="_blank" rel="noopener">View on the Feed</a>{/if}</p>
      {#if feed.toggle && onFeedToggle}
        {@const hide = feed.toggle === 'hide'}
        <Button disabled={feedBusy} onclick={() => void toggleFeed(hide)}>{FEED_TOGGLE_LABELS[feed.toggle]}</Button>
      {/if}
    </div>
    {#if feedError}
      <p class="text-error" role="alert">{feedError}</p>
    {/if}
  {/if}

  {#if !editing && actions.length > 0}
    <div class="row">
      {#each actions as a (a.action)}
        {#if a.action === 'open'}
          <a href={post.remote_url ?? undefined} target="_blank" rel="noopener">{ACTION_LABELS.open}</a>
        {:else}
          <Button variant={a.action === 'delete' ? 'danger' : 'default'} disabled={!a.enabled} onclick={() => act(a.action)}>
            {ACTION_LABELS[a.action]}
          </Button>
        {/if}
      {/each}
    </div>
    {#if anyDisabled && notConnectedNote(channel)}
      <p class="note">{channel.label} is not connected. You can write drafts; connect it under
        <a href={adminSettingsHash('outreach')}>Settings → Outreach</a> to schedule or post.</p>
    {/if}
  {/if}
</article>

<style>
  .card {
    border: var(--border-w) solid var(--border);
    border-radius: var(--radius);
    padding: var(--space-3);
    margin-bottom: var(--space-3);
    display: grid;
    gap: var(--space-2);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    align-items: baseline;
  }
  .chip {
    border: var(--border-w) solid var(--border);
    border-radius: var(--radius);
    padding: 0 var(--space-2);
    color: var(--text-muted);
  }
  .post-body {
    white-space: pre-wrap;
    word-break: break-word;
    margin: 0;
    font-family: var(--font);
  }
  .link,
  .counts,
  .note,
  .last-error,
  .counter {
    margin: 0;
    color: var(--text-muted);
    word-break: break-all;
  }
  .counter.over {
    font-weight: 600;
    color: var(--text);
  }
  label {
    display: grid;
    gap: var(--space-1);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    align-items: center;
  }
</style>
