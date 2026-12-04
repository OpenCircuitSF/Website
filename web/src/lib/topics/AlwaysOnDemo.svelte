<script lang="ts">
  // Server settings checklist: switch one off, pick an event, see what breaks.
  // Fully static: nothing here moves or blinks. Logic in homelabBasics.ts (#0765).
  import {
    ALL_ON,
    HOME_ADDRESS,
    OS_CHOICES,
    SERVER_EVENTS,
    SERVER_SETTINGS,
    builtIn,
    eventOutcome,
    howTo,
    type OsId,
    type ServerEvent,
    type ServerSetting,
  } from './homelabBasics';

  let os = $state<OsId>('linux');
  let on = $state<Record<ServerSetting, boolean>>({ ...ALL_ON });
  let ev = $state<ServerEvent>('night');

  const out = $derived(eventOutcome(os, on, ev));
  const osLabel = $derived(OS_CHOICES.find((o) => o.id === os)?.label ?? '');
  const moved = $derived(out.address !== HOME_ADDRESS);
</script>

<div class="ao">
  <div class="group" role="radiogroup" aria-label="Operating system">
    {#each OS_CHOICES as o (o.id)}
      <button type="button" role="radio" aria-checked={os === o.id} class:on={os === o.id} onclick={() => (os = o.id)}>{o.label}</button>
    {/each}
  </div>

  <fieldset>
    <legend>Settings</legend>
    {#each SERVER_SETTINGS as s (s.id)}
      {#if builtIn(os, s.id)}
        <label class="check"><input type="checkbox" checked disabled /> {s.label} <span class="muted">built in</span></label>
      {:else}
        <label class="check"><input type="checkbox" bind:checked={on[s.id]} /> {s.label} <span class="muted">({s.detail})</span></label>
      {/if}
    {/each}
  </fieldset>

  <div class="group" role="radiogroup" aria-label="What happens">
    {#each SERVER_EVENTS as e (e.id)}
      <button type="button" role="radio" aria-checked={ev === e.id} class:on={ev === e.id} onclick={() => (ev = e.id)}>{e.label}</button>
    {/each}
  </div>

  <figure>
    <svg
      viewBox="0 0 380 150"
      role="img"
      aria-label="The server is {out.server} at {out.address}{out.pending > 0 ? `, ${out.pending} updates waiting` : ''}. {out.title}."
    >
      <polyline class="house" points="10,60 190,10 370,60 370,145 10,145 10,60" />
      <rect class="box" class:dim={out.server === 'off'} x="40" y="70" width="120" height="56" rx="4" />
      <text class="t strong" x="100" y="88" text-anchor="middle">server: {out.server}</text>
      {#if out.server === 'asleep'}<text class="t" x="150" y="80">z z</text>{/if}
      {#if moved}
        <text class="t struck" x="100" y="102" text-anchor="middle">{HOME_ADDRESS}</text>
        <text class="t bad" x="100" y="116" text-anchor="middle">now {out.address}</text>
      {:else}
        <text class="t" x="100" y="104" text-anchor="middle">{out.address}</text>
      {/if}
      {#if out.pending > 0}<text class="t bad" x="100" y="138" text-anchor="middle">{out.pending} updates waiting</text>{/if}
      <rect class="box" x="250" y="82" width="90" height="32" rx="4" />
      <text class="t strong" x="295" y="102" text-anchor="middle">router</text>
      <line class="link" class:broken={!out.ok} x1="160" y1="98" x2="250" y2="98" />
      {#if !out.ok}<text class="t bad" x="205" y="92" text-anchor="middle">✕</text>{/if}
    </svg>
  </figure>

  <div class="status {out.tone}" aria-live="polite">
    <h3>{out.title}</h3>
    <p>{out.story}</p>
  </div>

  <h4 class="howto">How to set it on {osLabel}</h4>
  {#each SERVER_SETTINGS as s (s.id)}
    <h4>{s.label}</h4>
    <pre><code>{howTo(os, s.id).join('\n')}</code></pre>
  {/each}

  <p class="see-also">
    See also: <a href="/guides/pi-run-on-boot">Start your own program at boot</a>
    {#if os === 'pi'}, <a href="/guides/pi-imager-setup">Set up a Pi with no screen</a>{/if}
    {#if ev === 'away'}, <a href="/guides/tailscale-homelab">Reach it while you’re away</a>{/if}
  </p>
</div>

<style>
  .group {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-bottom: var(--space-3);
  }
  .group button {
    font: inherit;
    font-size: var(--fs-base);
    padding: 4px 12px;
    border-radius: 999px;
    border: var(--border-w) solid var(--border-strong);
    background: var(--bg-panel);
    color: var(--text);
    cursor: pointer;
  }
  .group button.on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
  }
  fieldset {
    border: var(--border-w) solid var(--border);
    margin: 0 0 var(--space-3);
  }
  .check {
    display: block;
    font-size: var(--fs-base);
  }
  .muted {
    color: var(--text-faint);
    font-size: var(--fs-sm);
  }
  figure {
    margin: 0 0 var(--space-2);
  }
  svg {
    display: block;
    width: 100%;
    max-width: 560px;
    height: auto;
  }
  .house {
    fill: none;
    stroke: var(--border-strong);
  }
  .box {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
  }
  .box.dim {
    opacity: 0.5;
  }
  .t {
    font-size: 10px;
    fill: var(--text-faint);
  }
  .strong {
    fill: var(--text);
  }
  .struck {
    text-decoration: line-through;
  }
  .bad {
    fill: var(--danger);
  }
  .link {
    stroke: var(--accent);
    stroke-width: 2;
  }
  .link.broken {
    stroke: var(--danger);
    stroke-dasharray: 4 4;
  }
  .status h3 {
    margin: var(--space-3) 0 var(--space-1);
    font-size: var(--fs-lg);
  }
  .status p {
    margin: 0 0 var(--space-1);
    font-size: var(--fs-md);
  }
  .status.good h3 {
    color: var(--accent);
  }
  .status.bad h3 {
    color: var(--danger);
  }
  h4 {
    margin: var(--space-3) 0 var(--space-1);
  }
  pre {
    margin: var(--space-1) 0 var(--space-3);
    padding: var(--space-3);
    overflow-x: auto;
    background: var(--bg-panel);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
  }
  .see-also {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .see-also a {
    color: var(--accent);
  }
</style>
