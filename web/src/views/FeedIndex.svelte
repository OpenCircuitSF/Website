<script lang="ts">
  // FeedIndex — /feed (#0747). Every sent post (event announcements, guides,
  // notes), newest first, grouped by Pacific day, read from
  // GET /api/public/v1/feed (#0745). Links are exactly the API's: direct,
  // never short links (#0743). All logic lives in ../lib/feedPage.ts.
  import { onMount, tick } from 'svelte';
  import TerminalPanel from '../lib/TerminalPanel.svelte';
  import Prompt from '../lib/Prompt.svelte';
  import Panel from '../lib/Panel.svelte';
  import TraceDivider from '../lib/TraceDivider.svelte';
  import Button from '../lib/Button.svelte';
  import ChannelIcons from '../lib/ChannelIcons.svelte';
  import { apiGet } from '../lib/api';
  import { currentRoute, navigate } from '../lib/router';
  import {
    FEED_FILTERS,
    anchorId,
    displayURL,
    feedPath,
    filterEmptyText,
    groupByPacificDay,
    isFeedUnavailable,
    mergePosts,
    pacificDayKey,
    pacificTimeLabel,
    type FeedFilter,
    type FeedPage,
    type FeedPost,
  } from '../lib/feedPage';
  import { FEED_VIEWS, cardHref, feedViewFromQuery, feedViewHref, isPlainClick, logText, type FeedView } from '../lib/feedLog';

  let filter = $state<FeedFilter>('all');
  let posts = $state<FeedPost[]>([]);
  let nextCursor = $state<string | null>(null);
  let status = $state<'loading' | 'loaded' | 'error'>('loading');
  let more = $state<'idle' | 'loading' | 'error'>('idle');
  let seq = 0;

  const days = $derived(groupByPacificDay(posts));
  const view = $derived(feedViewFromQuery($currentRoute.query));

  function chooseView(v: FeedView) {
    if (v === view) return;
    navigate(feedViewHref(v, location.search), { inPage: true });
  }

  // #0755: a log line opens its card in the posts already loaded (even ones
  // from Load more). navigate() drops the hash, so the fragment is applied
  // after, as a same-document replace: one history entry, :target set.
  function openCard(e: MouseEvent, id: string) {
    if (!isPlainClick(e)) return;
    e.preventDefault();
    navigate(feedViewHref('cards', location.search), { inPage: true });
    void tick().then(() => {
      location.replace(cardHref(id));
      document.getElementById(id)?.querySelector<HTMLElement>('a.item-time')?.focus({ preventScroll: true });
    });
  }

  async function load(reset: boolean): Promise<void> {
    const mine = ++seq;
    if (reset) {
      status = 'loading';
      posts = [];
      nextCursor = null;
    } else {
      more = 'loading';
    }
    let res: FeedPage;
    try {
      res = await apiGet<FeedPage>(feedPath(filter, reset ? null : nextCursor));
    } catch (err) {
      if (mine !== seq) return;
      if (isFeedUnavailable(err)) {
        posts = [];
        nextCursor = null;
        status = 'loaded';
        more = 'idle';
      } else if (reset) {
        status = 'error';
      } else {
        more = 'error';
      }
      return;
    }
    if (mine !== seq) return;
    posts = reset ? res.posts : mergePosts(posts, res.posts);
    nextCursor = res.next_cursor;
    status = 'loaded';
    more = 'idle';
  }

  function choose(f: FeedFilter) {
    if (f === filter) return;
    filter = f;
    void load(true);
  }

  onMount(() => {
    void load(true).then(async () => {
      const id = anchorId(location.hash);
      if (!id || !posts.some((p) => p.id === id)) return;
      await tick();
      document.getElementById(id)?.scrollIntoView();
    });
  });
</script>

<main id="main-content" class="app-shell feed-shell">
  <TerminalPanel title="feed // open_circuit_sf">
    <Prompt text="tail feed.log" />
    <h1 class="headline" tabindex="-1">The Feed</h1>
    <p class="text-muted lede">What we've posted lately. The same posts go out on Bluesky and Mastodon; follow there, or read here.</p>
  </TerminalPanel>

  <div class="feed-controls">
    <div class="feed-views" role="group" aria-label="View">
      {#each FEED_VIEWS as v (v.value)}
        <button type="button" class="chip" aria-pressed={view === v.value} onclick={() => chooseView(v.value)}>{v.label}</button>
      {/each}
    </div>
    <div class="feed-filters" role="group" aria-label="Show">
      {#each FEED_FILTERS as f (f.value)}
        <button type="button" class="chip" aria-pressed={filter === f.value} onclick={() => choose(f.value)}>{f.label}</button>
      {/each}
    </div>
    <a class="feed-xml" href="/feed.xml" target="_blank" rel="noopener">feed.xml</a>
  </div>

  <TraceDivider />

  {#if status === 'loading'}
    <p class="text-muted">Loading posts…</p>
  {:else if status === 'error'}
    <p class="text-error">Couldn't load the feed right now. Try refreshing the page.</p>
  {:else if posts.length === 0}
    {#if filter === 'all'}
      <Panel>
        <p>Nothing posted yet. New event announcements, guides and notes will show up here.</p>
      </Panel>
    {:else}
      <p class="text-muted">{filterEmptyText(filter)}</p>
    {/if}
  {:else}
    {#if view === 'log'}
      <div class="feed-log">
        <p class="log-cmd"><span class="log-prompt" aria-hidden="true">&gt;</span> tail -f feed.log</p>
        <ul class="log-lines" aria-label="Posts">
          {#each posts as post (post.id)}
            <li class="ln">
              <time class="ln-date" datetime={post.posted_at}>{pacificDayKey(post.posted_at)}</time>
              <span class="ln-kind">{post.kind}</span>
              <a class="ln-text" href={cardHref(post.id)} title={post.text} onclick={(e) => openCard(e, post.id)}>{logText(post.text)}</a>
              <div class="ln-channels"><ChannelIcons channels={post.channels} /></div>
            </li>
          {/each}
        </ul>
        <span class="log-cursor" aria-hidden="true"></span>
      </div>
    {:else}
    {#each days as day (day.key)}
      <section class="feed-day">
        <h2 class="day-label">{day.label}</h2>
        {#each day.posts as post (post.id)}
          <article class="feed-item" id={post.id}>
            <p class="item-meta">
              <span class="kind">[{post.kind}]</span>
              <a class="item-time" href="#{post.id}"><time datetime={post.posted_at}>{pacificTimeLabel(post.posted_at)}</time></a>
            </p>
            <p class="item-text">{post.text}</p>
            {#if post.image}
              <img class="item-image" src={post.image.url} alt={post.image.alt} loading="lazy" decoding="async" />
            {/if}
            {#if post.link}
              <a class="link-card" href={post.link.url}>
                {#if post.link.image_url}
                  <img src={post.link.image_url} alt={post.link.image_alt ?? ''} width="160" height="84" loading="lazy" decoding="async" />
                {/if}
                <span class="link-body">
                  <span class="link-title">{post.link.title}</span>
                  <span class="link-url">{displayURL(post.link.url)}</span>
                </span>
              </a>
            {/if}
            <div class="item-channels"><span class="text-muted">also on</span><ChannelIcons channels={post.channels} /></div>
          </article>
        {/each}
      </section>
    {/each}
    {/if}
    {#if nextCursor !== null}
      {#if more === 'error'}
        <p class="text-error">Couldn't load more posts. Try again.</p>
      {/if}
      <div class="feed-more">
        <Button onclick={() => load(false)} disabled={more === 'loading'}>Load more</Button>
      </div>
    {/if}
  {/if}
</main>

<style>
  .feed-shell {
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
  }

  .headline {
    margin: var(--space-3) 0 0;
    font-family: var(--font);
    font-weight: 800;
    text-transform: uppercase;
    letter-spacing: 0.01em;
    font-size: clamp(24px, 6vw, 36px);
    color: var(--text);
  }

  .lede {
    margin: var(--space-2) 0 0;
  }

  .feed-controls,
  .feed-filters {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    align-items: center;
  }

  .chip {
    min-height: 44px;
    padding: 0 var(--space-3);
    border: var(--border-w) solid var(--border);
    background: transparent;
    color: var(--text);
    font: inherit;
    cursor: pointer;
  }
  .chip[aria-pressed='true'] {
    border-color: var(--accent);
    color: var(--accent);
  }

  .feed-xml {
    margin-left: auto;
    min-height: 44px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }

  .feed-day {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }

  .day-label {
    margin: 0;
    font-size: var(--fs-sm);
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: var(--text-muted);
  }

  .feed-item {
    border-bottom: var(--border-w) solid var(--border);
    padding-bottom: var(--space-4);
    scroll-margin-top: var(--space-6);
  }
  .feed-item:target {
    border-left: 2px solid var(--accent);
    padding-left: var(--space-3);
  }

  .item-meta {
    margin: 0;
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }

  .item-time {
    color: var(--text-muted);
  }

  .item-image {
    display: block;
    max-width: 100%;
    height: auto;
    border-radius: var(--radius);
    margin: var(--space-2) 0;
  }
  .item-text {
    margin: var(--space-2) 0;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }

  .link-card {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-3);
    border: var(--border-w) solid var(--border);
    padding: var(--space-3);
    color: var(--text);
    text-decoration: none;
    margin-bottom: var(--space-2);
  }
  .link-card img {
    width: 160px;
    height: 84px;
    object-fit: cover;
    flex: none;
  }

  .link-body {
    flex: 1 1 12rem;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }

  .link-title {
    font-weight: 700;
  }

  .link-url {
    color: var(--text-muted);
    font-size: var(--fs-sm);
    overflow-wrap: anywhere;
  }

  .item-channels {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex-wrap: wrap;
  }

  .feed-views {
    display: flex;
    gap: var(--space-2);
  }

  .feed-log {
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
    background: var(--bg-panel);
    border: var(--border-w) solid var(--border);
    border-radius: var(--radius);
    padding: var(--space-3) var(--space-4);
  }
  .log-cmd {
    margin: 0 0 var(--space-2);
    color: var(--text-muted);
  }
  .log-prompt {
    color: var(--accent);
    font-weight: 700;
  }
  .log-lines {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .ln {
    display: grid;
    grid-template-columns: 10ch 5ch minmax(0, 1fr) auto;
    grid-template-areas: 'date kind text icons';
    column-gap: var(--space-3);
    align-items: center;
    border-top: var(--border-w) dashed var(--border);
  }
  .ln-date {
    grid-area: date;
    color: var(--text-faint);
  }
  .ln-kind {
    grid-area: kind;
    color: var(--accent);
    font-weight: 700;
  }
  .ln-text {
    grid-area: text;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text);
    text-decoration: none;
  }
  .ln-text:hover {
    text-decoration: underline;
  }
  .ln-channels {
    grid-area: icons;
  }
  .log-cursor {
    display: block;
    width: 7px;
    height: 13px;
    margin-top: var(--space-2);
    background: var(--accent);
  }
  @media (max-width: 480px) {
    .ln {
      grid-template-columns: auto auto minmax(0, 1fr) auto;
      grid-template-areas: 'date kind . icons' 'text text text icons';
      padding: var(--space-1) 0;
    }
    .ln-text {
      white-space: normal;
      overflow-wrap: anywhere;
    }
  }
</style>
