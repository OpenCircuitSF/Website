<script lang="ts">
  // Plex and Jellyfin guide (#0759): pick a situation and the server box, and
  // see how each server handles it and whether it is free. Logic in
  // homelabMediaSync.ts.
  import { BOXES, SITUATIONS, directPlay, mediaVerdict, type BoxId, type Outcome, type SituationId } from './homelabMediaSync';

  let situation = $state<SituationId>('tvHome');
  let box = $state<BoxId>('miniPc');
  let plexPass = $state(false);

  const v = $derived(mediaVerdict(situation, plexPass, box));
  const direct = $derived(directPlay(situation));
  const boxLabel = $derived(BOXES.find((b) => b.id === box)!.label);
  const sitLabel = $derived(SITUATIONS.find((s) => s.id === situation)!.label);
  const word = (x: Outcome) => (x.tone === 'good' ? 'works' : x.tone === 'meh' ? 'works with a catch' : 'does not work well');
  const money = (x: Outcome) => (x.free ? 'Free' : 'Paid');
  const svgLabel = $derived(
    `${boxLabel} with one Movies and Shows folder read by Plex and Jellyfin. ${sitLabel}: Plex ${word(v.plex)}, ${money(v.plex).toLowerCase()}; Jellyfin ${word(v.jellyfin)}, ${money(v.jellyfin).toLowerCase()}. ${direct ? 'Direct play' : 'Converting'}.`,
  );
</script>

<!-- #0761: illustration slot -->
<div class="ms">
  <p class="group">Situation</p>
  <div class="opts" role="radiogroup" aria-label="Situation">
    {#each SITUATIONS as s (s.id)}
      <button type="button" role="radio" aria-checked={situation === s.id} class:on={situation === s.id} onclick={() => (situation = s.id)}>{s.label}</button>
    {/each}
  </div>
  <p class="group">Server</p>
  <div class="opts" role="radiogroup" aria-label="Server">
    {#each BOXES as b (b.id)}
      <button type="button" role="radio" aria-checked={box === b.id} class:on={box === b.id} onclick={() => (box = b.id)}>{b.label}</button>
    {/each}
  </div>
  <label class="check"><input type="checkbox" bind:checked={plexPass} /> Plex Pass on the server</label>

  <svg viewBox="0 0 420 220" role="img" aria-label={svgLabel}>
    <rect x="10" y="20" width="230" height="180" rx="6" class="box" />
    <text x="125" y="40" class="txt">{boxLabel}</text>
    <path d="M30 95 h30 l8 8 h50 v40 h-88 z" class="folder" />
    <text x="74" y="160" class="txt faint">Movies and Shows</text>
    <line x1="118" y1="110" x2="160" y2="75" class="link" />
    <line x1="118" y1="130" x2="160" y2="155" class="link" />
    <rect x="160" y="58" width="70" height="34" rx="4" class="app" />
    <text x="195" y="79" class="txt">Plex</text>
    <rect x="160" y="138" width="70" height="34" rx="4" class="app" />
    <text x="195" y="159" class="txt">Jellyfin</text>

    <line x1="230" y1="75" x2="350" y2="110" class="stream {v.plex.tone}" />
    <line x1="230" y1="155" x2="350" y2="120" class="stream {v.jellyfin.tone}" />
    <text x="285" y="78" class="txt small {v.plex.tone}">{money(v.plex)}</text>
    <text x="285" y="164" class="txt small {v.jellyfin.tone}">{money(v.jellyfin)}</text>
    <text x="300" y="118" class="txt small faint">{direct ? 'direct play' : 'converting'}</text>

    <g class="viewer">
      {#if situation === 'tvHome'}
        <rect x="355" y="95" width="55" height="35" rx="3" /><line x1="372" y1="138" x2="393" y2="138" />
        <text x="382" y="155" class="txt small">TV</text>
      {:else if situation === 'phoneAway'}
        <rect x="370" y="88" width="24" height="44" rx="4" />
        <text x="382" y="150" class="txt small">away from home</text>
      {:else if situation === 'family'}
        <path d="M355 110 l27 -22 l27 22 v28 h-54 z" />
        <text x="382" y="155" class="txt small">another city</text>
      {:else if situation === 'noAccount'}
        <circle cx="382" cy="96" r="9" /><path d="M364 135 q18 -32 36 0 z" />
        <text x="382" y="155" class="txt small">no account</text>
      {:else if situation === 'oldTv'}
        <rect x="355" y="92" width="55" height="42" rx="8" /><line x1="370" y1="134" x2="362" y2="144" /><line x1="395" y1="134" x2="403" y2="144" />
        <text x="382" y="160" class="txt small">old TV</text>
      {:else}
        <path d="M368 88 h20 l10 10 v36 h-30 z" />
        <text x="383" y="119" class="txt">?</text>
        <text x="382" y="152" class="txt small">can’t play</text>
      {/if}
    </g>
  </svg>

  <div class="result {v.plex.tone === 'good' || v.jellyfin.tone === 'good' ? 'good' : v.plex.tone === 'bad' && v.jellyfin.tone === 'bad' ? 'bad' : 'meh'}" aria-live="polite">
    <h3>{v.title}</h3>
    <p>{v.body}</p>
    <p class="row"><strong>Plex:</strong> {v.plex.text} <span class="tag {v.plex.free ? 'free' : 'paid'}">{v.plex.free ? 'Free' : 'Needs a payment'}</span></p>
    <p class="row"><strong>Jellyfin:</strong> {v.jellyfin.text} <span class="tag {v.jellyfin.free ? 'free' : 'paid'}">{v.jellyfin.free ? 'Free' : 'Needs a payment'}</span></p>
    {#if situation === 'phoneAway' || situation === 'family'}
      <p>Reach Jellyfin from anywhere with Tailscale: <a href="/guides/tailscale-homelab">Tailscale: reach your homelab from anywhere</a></p>
    {/if}
  </div>

  <p class="caption">A folder layout both servers understand</p>
  <pre><code>Movies/Arrival (2016)/Arrival (2016).mkv
Shows/Severance (2022)/Season 01/Severance (2022) S01E01.mkv</code></pre>
  <p class="caption">Install Jellyfin on Debian or Ubuntu</p>
  <pre><code>curl https://repo.jellyfin.org/install-debuntu.sh | sudo bash</code></pre>
  <p class="note">Plex Media Server installs from the download page on plex.tv. Plex answers on port 32400 and Jellyfin on port 8096.</p>
  <p class="note">A simplified model: real results depend on your apps, files and network.</p>
</div>

<style>
  .group {
    margin: 0 0 var(--space-1);
    font-weight: 600;
  }
  .opts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-bottom: var(--space-3);
  }
  button[role='radio'] {
    font: inherit;
    font-size: var(--fs-sm);
    text-align: left;
    padding: 6px 12px;
    border-radius: 6px;
    border: var(--border-w) solid var(--border-strong);
    background: var(--bg-panel);
    color: var(--text);
    cursor: pointer;
  }
  button[role='radio'].on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
  }
  .check {
    display: block;
    margin-bottom: var(--space-3);
  }
  .caption {
    margin: var(--space-3) 0 0;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  pre {
    margin: var(--space-1) 0 var(--space-2);
    padding: var(--space-3);
    overflow-x: auto;
    background: var(--bg-panel);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
  }
  svg {
    display: block;
    width: 100%;
    max-width: 520px;
    margin: 0 auto var(--space-3);
  }
  .box,
  .app {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
    stroke-width: 1.5;
  }
  .folder {
    fill: none;
    stroke: var(--accent);
    stroke-width: 2;
  }
  .link {
    stroke: var(--text-muted);
    stroke-width: 1.5;
  }
  .stream {
    stroke-width: 2.5;
  }
  .stream.good {
    stroke: var(--accent);
  }
  .stream.meh {
    stroke: var(--warning);
    stroke-dasharray: 6 4;
  }
  .stream.bad {
    stroke: var(--danger);
    stroke-dasharray: 6 4;
  }
  .viewer {
    fill: none;
    stroke: var(--text);
    stroke-width: 1.5;
  }
  .viewer .txt {
    stroke: none;
  }
  .txt {
    fill: var(--text);
    font: 11px var(--font-mono);
    text-anchor: middle;
  }
  .txt.small {
    font-size: 10px;
  }
  .txt.faint {
    fill: var(--text-faint);
  }
  .txt.meh {
    fill: var(--warning);
  }
  .txt.bad {
    fill: var(--danger);
  }
  .result {
    padding: var(--space-4);
    border: 2px solid var(--accent);
    border-radius: 6px;
    background: var(--bg-panel);
  }
  .result.meh {
    border-color: var(--warning);
  }
  .result.bad {
    border-color: var(--danger);
  }
  h3 {
    margin: 0 0 var(--space-1);
  }
  .result p {
    margin: 0 0 var(--space-2);
    font-size: var(--fs-md);
  }
  .tag {
    font-size: var(--fs-sm);
    font-weight: 600;
  }
  .tag.paid {
    color: var(--danger);
  }
  .note {
    margin: var(--space-2) 0 0;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
</style>
