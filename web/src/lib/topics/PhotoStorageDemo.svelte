<script lang="ts">
  // Immich guide (#0759): set the household's photos and videos per month and
  // the disk, and see how many years until it fills. Logic in
  // homelabMediaSync.ts.
  import { DISKS_TB, storageEstimate, yearsLabel } from './homelabMediaSync';

  let photos = $state(600);
  let videos = $state(20);
  let start = $state(100);
  let disk = $state<number>(1);

  const e = $derived(storageEstimate({ photosPerMonth: photos, videosPerMonth: videos, startGb: start, diskTb: disk }));
  const label = $derived(yearsLabel(e.years, e.full));
  const diskName = (tb: number) => (tb < 1 ? `${tb * 1000} GB` : `${tb} TB`);
  const top = $derived(Math.max(e.usableGb, e.byYear[10]));
  const H = 150;
  const y0 = 170;
  const h = (gb: number) => (gb / top) * H;
  const fullY = $derived(y0 - h(e.usableGb));
  const svgLabel = $derived(
    `Used space over ten years on a ${diskName(disk)} disk: ${label} until the disk is full, ${e.gbPerYear.toFixed(1)} GB a year.`,
  );
</script>

<!-- #0761: illustration slot -->
<div class="ps">
  <div class="sliders">
    <label>Photos per month: <strong>{photos}</strong>
      <input type="range" min="0" max="3000" step="50" bind:value={photos} aria-valuetext={`${photos} photos a month`} />
    </label>
    <label>Videos per month: <strong>{videos}</strong>
      <input type="range" min="0" max="200" step="5" bind:value={videos} aria-valuetext={`${videos} videos a month`} />
    </label>
    <label>Photos and videos you already have (GB): <strong>{start}</strong>
      <input type="range" min="0" max="2000" step="50" bind:value={start} aria-valuetext={`${start} GB`} />
    </label>
  </div>
  <p class="group">Disk</p>
  <div class="opts" role="radiogroup" aria-label="Disk">
    {#each DISKS_TB as tb (tb)}
      <button type="button" role="radio" aria-checked={disk === tb} class:on={disk === tb} onclick={() => (disk = tb)}>{diskName(tb)}</button>
    {/each}
  </div>

  <svg viewBox="0 0 400 200" role="img" aria-label={svgLabel}>
    {#each e.byYear as gb, n (n)}
      <rect class="bar" class:over={gb > e.usableGb} x={30 + n * 33} y={y0 - h(gb)} width="24" height={h(gb)} />
      {#if n % 2 === 0}<text x={42 + n * 33} y="186" class="txt faint">{n}</text>{/if}
    {/each}
    <line x1="24" y1={fullY} x2="390" y2={fullY} class="full" />
    <text x="388" y={fullY - 5} class="txt bad end">disk full</text>
    <text x="210" y="199" class="txt faint">years from now</text>
  </svg>

  <div class="result {e.tone}" aria-live="polite">
    <h3>{e.title}</h3>
    <p class="big"><strong>{label}</strong> until the disk is full</p>
    <p>{e.gbPerYear.toFixed(1)} GB a year</p>
    <p class="note">Sizes are typical: a phone photo about 4 MB, a short video about 100 MB, plus about 15% for Immich’s thumbnails.</p>
  </div>

  <p>Immich is one copy, not a backup. Back up its library too: <a href="/guides/homelab-backups">Back up every computer in the house</a></p>
  <p class="caption">Install, from Immich’s docs</p>
  <pre><code>mkdir immich-app && cd immich-app
wget -O docker-compose.yml https://github.com/immich-app/immich/releases/latest/download/docker-compose.yml
wget -O .env https://github.com/immich-app/immich/releases/latest/download/example.env</code></pre>
  <p class="note">Edit .env: UPLOAD_LOCATION (where photos go), DB_PASSWORD, and TZ. Then start it:</p>
  <pre><code>docker compose up -d</code></pre>
  <p class="note">A simplified model that keeps 10% of the disk free.</p>
</div>

<style>
  .sliders {
    display: grid;
    gap: var(--space-2);
    margin-bottom: var(--space-3);
  }
  .sliders input {
    display: block;
    width: 100%;
  }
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
  svg {
    display: block;
    width: 100%;
    max-width: 480px;
    margin: 0 auto var(--space-3);
  }
  .bar {
    fill: var(--accent);
  }
  .bar.over {
    fill: var(--danger);
  }
  .full {
    stroke: var(--danger);
    stroke-width: 1.5;
    stroke-dasharray: 6 4;
  }
  .txt {
    fill: var(--text);
    font: 10px var(--font-mono);
    text-anchor: middle;
  }
  .txt.end {
    text-anchor: end;
  }
  .txt.faint {
    fill: var(--text-faint);
  }
  .txt.bad {
    fill: var(--danger);
  }
  .result {
    padding: var(--space-4);
    margin-bottom: var(--space-3);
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
  }
  .big {
    font-size: var(--fs-lg);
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
  .note {
    margin: var(--space-2) 0 0;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
</style>
