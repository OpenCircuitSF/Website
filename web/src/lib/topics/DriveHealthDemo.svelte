<script lang="ts">
  // Drive health: set a drive's SMART readings and see healthy, watch it or
  // replace now, what smartctl shows, and when Home Assistant warns your phone.
  // Fully static: nothing moves or blinks. Logic in homelabDrives.ts (#0769).
  import {
    CHECK_COMMANDS,
    DRIVE_KINDS,
    HA_AUTOMATION,
    PHONE_SHORT,
    PRESETS,
    SATA_NOTE,
    SCRUTINY_DOCKER,
    SCRUTINY_NOTIFY,
    START_NVME,
    START_SATA,
    TEST_COMMAND,
    VERDICT_WORD,
    assess,
    smartctlLines,
    type DriveKind,
    type NvmeReadings,
    type SataReadings,
  } from './homelabDrives';

  let kind = $state<DriveKind>('sata');
  let sata = $state<SataReadings>({ ...START_SATA });
  let nvme = $state<NvmeReadings>({ ...START_NVME });

  const a = $derived(assess(kind, sata, nvme));
  const lines = $derived(smartctlLines(kind, sata, nvme));
  const kindInfo = $derived(DRIVE_KINDS.find((k) => k.id === kind)!);
  const svgLabel = $derived(`${kindInfo.label}: ${a.title}. ${a.alert ? `Your phone gets: ${a.alert}` : 'No alert on your phone.'}`);

  function load(p: (typeof PRESETS)[number]) {
    if (kind === 'sata') sata = { ...p.sata };
    else if (kind === 'nvme') nvme = { ...p.nvme };
  }
</script>

<div class="dh">
  <div class="group" role="radiogroup" aria-label="Drive type">
    {#each DRIVE_KINDS as k (k.id)}
      <button type="button" role="radio" aria-checked={kind === k.id} class:on={kind === k.id} onclick={() => (kind = k.id)}>{k.label}</button>
    {/each}
  </div>
  <p class="muted">{kindInfo.note}</p>

  {#if kind === 'sata'}
    <fieldset>
      <legend>SMART attributes (raw values)</legend>
      <label>5 Reallocated sectors: {sata.reallocated} <input type="range" min="0" max="200" step="1" bind:value={sata.reallocated} /></label>
      <label>197 Pending sectors: {sata.pending} <input type="range" min="0" max="20" step="1" bind:value={sata.pending} /></label>
      <label>198 Uncorrectable sectors: {sata.uncorrectable} <input type="range" min="0" max="20" step="1" bind:value={sata.uncorrectable} /></label>
      <label class="check"><input type="checkbox" bind:checked={sata.rising} /> The reallocated count went up since last week</label>
    </fieldset>
  {:else if kind === 'nvme'}
    <fieldset>
      <legend>NVMe health log</legend>
      <label>Percentage used: {nvme.percentUsed}% <input type="range" min="0" max="150" step="1" bind:value={nvme.percentUsed} /></label>
      <label>Available spare: {nvme.availableSpare}% <input type="range" min="0" max="100" step="1" bind:value={nvme.availableSpare} /></label>
      <label>Media and data integrity errors: {nvme.mediaErrors} <input type="range" min="0" max="20" step="1" bind:value={nvme.mediaErrors} /></label>
      <label class="check"><input type="checkbox" bind:checked={nvme.criticalWarning} /> Critical warning: reliability degraded</label>
    </fieldset>
  {/if}
  {#if kind === 'sata' || kind === 'nvme'}
    <div class="group" role="group" aria-label="Load an example">
      <span class="name">Examples:</span>
      {#each PRESETS as p (p.label)}
        <button type="button" onclick={() => load(p)}>{p.label}</button>
      {/each}
    </div>
  {/if}

  <figure>
    <svg viewBox="0 0 440 150" role="img" aria-label={svgLabel}>
      <rect class="node drive {a.verdict}" x="5" y="45" width="90" height="50" rx="5" />
      <text class="t strong" x="50" y="66">drive</text>
      <text class="t {a.verdict}" x="50" y="84">{VERDICT_WORD[a.verdict]}</text>
      <line class="link" class:off={a.verdict === 'unknown'} x1="95" y1="70" x2="135" y2="70" />
      {#if a.verdict === 'unknown'}<text class="t unknown" x="115" y="62">✕</text>{/if}
      <rect class="node" x="135" y="45" width="90" height="50" rx="5" />
      <text class="t strong" x="180" y="66">Scrutiny</text>
      <text class="t" x="180" y="84">reads it nightly</text>
      <line class="link" class:lit={a.alert !== null} x1="225" y1="70" x2="265" y2="70" />
      <rect class="node" x="265" y="45" width="90" height="50" rx="5" />
      <text class="t strong" x="310" y="66">Home</text>
      <text class="t strong" x="310" y="80">Assistant</text>
      <line class="link" class:lit={a.alert !== null} x1="355" y1="70" x2="375" y2="70" />
      <rect class="phone" class:lit={a.alert !== null} x="375" y="10" width="60" height="130" rx="10" />
      <foreignObject x="380" y="25" width="50" height="100">
        <p class="phone-text">{a.alert ? PHONE_SHORT : 'No alerts'}</p>
      </foreignObject>
    </svg>
  </figure>

  <div class="status {a.verdict}" aria-live="polite">
    <h3>{a.title}</h3>
    <ul>
      {#each a.reasons as r (r)}<li>{r}</li>{/each}
    </ul>
    <p>{a.next}</p>
    <p class="muted">{a.phone}</p>
  </div>

  <h4>What smartctl -a shows (shortened)</h4>
  <pre><code>{lines.join('\n')}</code></pre>
  {#if kind === 'sata'}<p class="muted">{SATA_NOTE}</p>{/if}

  <h4>Check a drive by hand</h4>
  <ul>
    {#each CHECK_COMMANDS as c (c.os)}
      <li><strong>{c.os}:</strong> <code>{c.install}</code>, then <code>{c.check}</code>{c.note}</li>
    {/each}
  </ul>
  <p class="muted">
    smartctl --scan lists your drives’ names. Built in: GNOME Disks on Linux, Disk Utility on a Mac, and Drive health under Settings, System,
    Storage on Windows, for NVMe SSDs only.
  </p>

  <h4>Send the warning to your phone</h4>
  <ol>
    <li>On the Linux homelab, start Scrutiny with the Docker command below, then open port 8080 in a browser to see your drives.</li>
    <li>
      In Home Assistant, add an automation with a <strong>Webhook</strong> trigger and a notify action for the Companion app on your iPhone or Android
      phone. Treat the webhook ID like a password.
    </li>
    <li>In Scrutiny’s settings file, add that address as a notification URL, with your Home Assistant’s IP address.</li>
    <li>Test it: <code>{TEST_COMMAND}</code> on the Scrutiny machine sends a test notification.</li>
  </ol>
  <pre><code>{SCRUTINY_DOCKER}</code></pre>
  <pre><code>{HA_AUTOMATION}</code></pre>
  <pre><code>{SCRUTINY_NOTIFY}</code></pre>

  <p class="muted">Readings are simulated. The healthy, watch and replace lines are this guide’s rule of thumb; Scrutiny draws its own from real failure data.</p>
  <p class="see-also">
    See also: <a href="/guides/homelab-backups">Back up every computer in the house</a> ·
    <a href="/guides/homelab-grafana-health">Watch disk space and temperature in Grafana</a> ·
    <a href="/guides/homelab-home-automation">Home Assistant and phone notifications</a>
  </p>
</div>

<style>
  .group {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    margin-bottom: var(--space-1);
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
  .name {
    font-weight: 600;
  }
  .muted {
    margin: 0 0 var(--space-2);
    color: var(--text-faint);
    font-size: var(--fs-sm);
  }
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
  label.check {
    display: block;
  }
  figure {
    margin: var(--space-3) 0 var(--space-2);
  }
  svg {
    display: block;
    width: 100%;
    max-width: 560px;
    height: auto;
  }
  .node {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
  }
  .node.drive.healthy {
    stroke: var(--accent);
    stroke-width: 2;
  }
  .node.drive.watch {
    stroke: var(--warning);
    stroke-width: 2;
  }
  .node.drive.replace {
    stroke: var(--danger);
    stroke-width: 3;
  }
  .node.drive.unknown {
    stroke: var(--text-faint);
    stroke-dasharray: 5 4;
  }
  .link {
    stroke: var(--border-strong);
    stroke-width: 1.5;
  }
  .link.lit {
    stroke: var(--danger);
    stroke-width: 2;
  }
  .link.off {
    stroke: var(--text-faint);
    stroke-dasharray: 4 4;
  }
  .phone {
    fill: var(--bg-panel);
    stroke: var(--text-muted);
    stroke-width: 2;
  }
  .phone.lit {
    stroke: var(--danger);
  }
  .phone-text {
    margin: 0;
    font-size: 9px;
    color: var(--text);
  }
  .t {
    font-size: 10px;
    fill: var(--text-faint);
    text-anchor: middle;
  }
  .t.strong {
    fill: var(--text);
  }
  .t.healthy {
    fill: var(--accent);
  }
  .t.watch {
    fill: var(--warning);
  }
  .t.replace {
    fill: var(--danger);
  }
  .status {
    padding: var(--space-4);
    border: 2px solid var(--accent);
    border-radius: 6px;
    background: var(--bg-panel);
  }
  .status.watch {
    border-color: var(--warning);
  }
  .status.replace {
    border-color: var(--danger);
  }
  .status.unknown {
    border-color: var(--text-faint);
    border-style: dashed;
  }
  .status h3 {
    margin: 0 0 var(--space-1);
  }
  .status ul,
  .status p {
    margin: 0 0 var(--space-1);
  }
  h4 {
    margin: var(--space-3) 0 var(--space-1);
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
  .see-also {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .see-also a {
    color: var(--accent);
  }
</style>
