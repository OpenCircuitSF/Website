<script lang="ts">
  // Homelab health guide (#0760): drag a machine's disk or temperature past
  // its threshold, or take it offline, and see its panel and the phone alert
  // change. Values are simulated. Logic in homelabWatch.ts.
  import { formatTemp } from '../temperature';
  import { tempUnit } from '../tempUnit.svelte';
  import { DISK_ALERT, DISK_WARN, QUERIES, START_MACHINES, alertText, alerts, panelStatus, type Machine } from './homelabWatch';

  let machines = $state<Machine[]>(START_MACHINES.map((m) => ({ ...m })));

  const ft = (c: number) => formatTemp(c, tempUnit.value);
  const statuses = $derived(machines.map(panelStatus));
  const sent = $derived(alerts(machines));
  const texts = $derived(sent.map((a) => alertText(a, machines, tempUnit.value)));
  const warnings = $derived(statuses.filter((s) => s === 'warn').length);
  const heading = $derived(
    sent.length > 0 ? `${sent.length} alert(s) sent to your phone` : warnings > 0 ? 'Keep an eye on it' : 'All OK',
  );
  const svgLabel = $derived(`${heading}. ${texts.join(' ')}`.trim());
  const barX = 150;
  const barW = 180;
</script>

<div class="hd">
  {#each machines as m (m.id)}
    <fieldset>
      <legend>{m.name}</legend>
      <label
        >Disk used (%): {m.diskPct}%
        <input type="range" min="0" max="100" step="1" bind:value={m.diskPct} />
      </label>
      {#if m.tempC !== null}
        <label
          >Temperature: {ft(m.tempC)}
          <input type="range" min="30" max="90" step="1" bind:value={m.tempC} />
        </label>
      {/if}
      <label><input type="checkbox" bind:checked={m.online} /> Online</label>
    </fieldset>
  {/each}

  <svg viewBox="0 0 560 220" role="img" aria-label={svgLabel}>
    {#each machines as m, i (m.id)}
      {@const y = 10 + i * 68}
      {@const st = statuses[i]}
      <rect x="5" y={y} width="410" height="60" rx="5" class="row {st}" />
      <text x="15" y={y + 22} class="txt left">{m.name}</text>
      <text x="15" y={y + 42} class="txt left faint">{m.job}</text>
      {#if st === 'down'}
        <text x={barX + barW / 2} y={y + 35} class="txt faint">No data</text>
      {:else}
        <rect x={barX} y={y + 14} width={barW} height="12" class="bar" />
        <rect x={barX} y={y + 14} width={(barW * m.diskPct) / 100} height="12" class="fill {st}" />
        <line x1={barX + (barW * DISK_WARN) / 100} y1={y + 10} x2={barX + (barW * DISK_WARN) / 100} y2={y + 30} class="tick" />
        <line x1={barX + (barW * DISK_ALERT) / 100} y1={y + 10} x2={barX + (barW * DISK_ALERT) / 100} y2={y + 30} class="tick" />
        <text x={barX} y={y + 44} class="txt left small">disk {m.diskPct}% · cpu {m.cpuPct}% · mem {m.memPct}%</text>
        <text x="405" y={y + 24} class="txt right">{m.tempC === null ? 'n/a' : ft(m.tempC)}</text>
        <text x="405" y={y + 44} class="txt right small faint">up {m.uptimeDays} d</text>
      {/if}
    {/each}
    <rect x="450" y="20" width="90" height="180" rx="12" class="phone" />
    <foreignObject x="458" y="40" width="74" height="140">
      <p class="phone-text">{texts[0] ?? 'No alerts'}</p>
    </foreignObject>
  </svg>

  <div class="result" class:warn={sent.length === 0 && warnings > 0} class:alert={sent.length > 0} aria-live="polite">
    <h3>{heading}</h3>
    {#each texts as t (t)}<p>{t}</p>{/each}
  </div>

  <p class="group">The queries behind the alerts</p>
  <pre class="code"><code>{QUERIES.disk}</code></pre>
  <pre class="code"><code>{QUERIES.down}</code></pre>

  <p class="note">Values are simulated. Thresholds are examples; pick your own.</p>
  <p class="see-also">
    See also: <a href="/guides/pi4-heat-throttling">Why a Pi slows down when it’s hot</a> ·
    <a href="/guides/homelab-home-automation">Your homelab is the foundation for home automation</a> ·
    <a href="/guides/homelab-with-claude">Let Claude help you run your homelab</a> ·
    <a href="/guides/homelab-drive-health">Get a warning before a drive fails</a>
  </p>
</div>

<style>
  fieldset {
    margin: 0 0 var(--space-2);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    display: grid;
    gap: var(--space-1);
  }
  label {
    display: grid;
    gap: 2px;
    font-size: var(--fs-sm);
  }
  label:has(input[type='checkbox']) {
    display: block;
  }
  svg {
    display: block;
    width: 100%;
    max-width: 560px;
    margin: var(--space-3) auto;
  }
  .row {
    fill: var(--bg-panel);
    stroke: var(--accent);
    stroke-width: 2;
  }
  .row.warn {
    stroke: var(--warning);
  }
  .row.alert {
    stroke: var(--danger);
    stroke-width: 3;
  }
  .row.down {
    stroke: var(--text-faint);
    stroke-dasharray: 5 4;
  }
  .bar {
    fill: var(--bg);
    stroke: var(--border-strong);
  }
  .fill {
    fill: var(--accent);
  }
  .fill.warn {
    fill: var(--warning);
  }
  .fill.alert {
    fill: var(--danger);
  }
  .tick {
    stroke: var(--text-muted);
  }
  .phone {
    fill: var(--bg-panel);
    stroke: var(--text-muted);
    stroke-width: 2;
  }
  .phone-text {
    margin: 0;
    font-size: 10px;
    color: var(--text);
  }
  .txt {
    fill: var(--text);
    font: 12px var(--font-mono);
    text-anchor: middle;
  }
  .txt.left {
    text-anchor: start;
  }
  .txt.right {
    text-anchor: end;
  }
  .txt.small {
    font-size: 10px;
  }
  .txt.faint {
    fill: var(--text-faint);
  }
  .result {
    padding: var(--space-4);
    border: 2px solid var(--accent);
    border-radius: 6px;
    background: var(--bg-panel);
  }
  .result.warn {
    border-color: var(--warning);
  }
  .result.alert {
    border-color: var(--danger);
  }
  h3 {
    margin: 0 0 var(--space-1);
  }
  .result p {
    margin: 0 0 var(--space-1);
  }
  .group {
    margin: var(--space-3) 0 var(--space-1);
    font-weight: 600;
  }
  pre {
    margin: 0 0 var(--space-2);
    padding: var(--space-3);
    overflow-x: auto;
    background: var(--bg-panel);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
  }
  .note,
  .see-also {
    margin: var(--space-2) 0 0;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
</style>
