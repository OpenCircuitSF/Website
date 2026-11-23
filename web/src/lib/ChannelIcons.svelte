<script lang="ts">
  // One icon per channel a feed item went out on (#0746). The view logic is
  // in channelIcons.ts; this component only renders it.
  import { channelIconView, type FeedChannel } from './channelIcons';
  import { DISCORD_URL } from './links';

  let { channels, invite = DISCORD_URL }: { channels: FeedChannel[]; invite?: string } = $props();
</script>

<ul class="channel-icons">
  {#each channels as ch (ch.name)}
    {@const v = channelIconView(ch, invite)}
    <li>
      {#if v.href}
        <a
          class="channel-icon"
          class:chip={!v.icon}
          href={v.href}
          aria-label={v.label}
          title={v.label}
          target="_blank"
          rel="noopener noreferrer"
        >
          {#if v.icon}<svg viewBox={v.icon.viewBox} aria-hidden="true" focusable="false"
              ><path d={v.icon.path} fill="currentColor" /></svg
            >{:else}<span class="chip-text">{v.chipText}</span>{/if}
        </a>
      {:else}
        <span
          class="channel-icon"
          class:chip={!v.icon}
          class:dimmed={v.dimmed}
          role="img"
          aria-label={v.label}
          title={v.label}
        >
          {#if v.icon}<svg viewBox={v.icon.viewBox} aria-hidden="true" focusable="false"
              ><path d={v.icon.path} fill="currentColor" /></svg
            >{:else}<span class="chip-text">{v.chipText}</span>{/if}
        </span>
      {/if}
    </li>
  {/each}
</ul>

<style>
  .channel-icons {
    display: flex;
    flex-wrap: wrap;
    gap: 0;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .channel-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 44px;
    min-height: 44px;
    color: var(--text);
    text-decoration: none;
  }
  .channel-icon svg {
    width: 18px;
    height: 18px;
  }
  .dimmed {
    color: var(--text-muted);
  }
  .chip-text {
    font-family: var(--font-mono);
    font-size: 0.75rem;
    border: 1px solid var(--border);
    padding: 2px 6px;
  }
  a.channel-icon:focus-visible {
    outline: none;
    box-shadow: inset 0 -2px 0 var(--accent);
  }
</style>
