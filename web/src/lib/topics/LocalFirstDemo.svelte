<script lang="ts">
  // Local first: mark each device cloud only or local, cut the internet, see what still works.
  // Fully static: nothing here moves or blinks. Logic in homelabAutomate.ts (#0762).
  import { DEFAULT_LINKS, DEVICES, OUTAGES, houseResult, type DeviceId, type LinkKind, type Outage } from './homelabAutomate';

  let links = $state<Record<DeviceId, LinkKind>>({ ...DEFAULT_LINKS });
  let outage = $state<Outage>('internet');

  const out = $derived(houseResult(links, outage));
  const Y: Record<DeviceId, number> = { light: 40, door: 80, thermostat: 120, plug: 160 };
  const svgLabel = $derived(
    `${DEVICES.map((d) => `${d.label}: ${links[d.id] === 'local' ? 'local' : 'cloud only'}, ${out.working.includes(d.id) ? 'working' : 'not working'}`).join('; ')}. ${out.title}.`,
  );
</script>

<div class="lf">
  {#each DEVICES as d (d.id)}
    <div class="device">
      <div class="group" role="radiogroup" aria-label={d.label}>
        <span class="name">{d.label}</span>
        {#each [['cloud', 'Cloud only'], ['local', 'Local']] as [k, label] (k)}
          <button type="button" role="radio" aria-checked={links[d.id] === k} class:on={links[d.id] === k} onclick={() => (links[d.id] = k as LinkKind)}
            >{label}</button
          >
        {/each}
      </div>
      <p class="muted">{links[d.id] === 'local' ? d.local : d.cloud}</p>
    </div>
  {/each}

  <div class="group" role="radiogroup" aria-label="What happens">
    {#each OUTAGES as o (o.id)}
      <button type="button" role="radio" aria-checked={outage === o.id} class:on={outage === o.id} onclick={() => (outage = o.id)}>{o.label}</button>
    {/each}
  </div>

  <figure>
    <svg viewBox="0 0 400 200" role="img" aria-label={svgLabel}>
      <polyline class="house" points="5,30 130,5 255,30 255,195 5,195 5,30" />
      <rect class="box" x="160" y="120" width="80" height="40" rx="4" />
      <text class="t strong" x="200" y="138" text-anchor="middle">homelab</text>
      <rect class="box" x="225" y="150" width="10" height="20" />
      <text class="t" x="200" y="182" text-anchor="middle">USB radio</text>
      <rect class="box" x="235" y="60" width="40" height="22" rx="3" />
      <text class="t strong" x="255" y="75" text-anchor="middle">router</text>
      <ellipse class="cloud" class:dim={outage === 'shutdown'} cx="350" cy="70" rx="44" ry="24" />
      <text class="t strong" x="350" y="68" text-anchor="middle">maker’s server</text>
      {#if outage === 'shutdown'}
        <text class="t bad" x="350" y="84" text-anchor="middle">✕ off</text>
      {/if}
      <line class="link" class:broken={outage === 'internet'} x1="275" y1="71" x2="306" y2="71" />
      {#if outage === 'internet'}<text class="t bad" x="290" y="64" text-anchor="middle">✕</text>{/if}
      {#each DEVICES as d (d.id)}
        {@const ok = out.working.includes(d.id)}
        <text class="t strong" x="15" y={Y[d.id] + 4}>{d.label}</text>
        {#if links[d.id] === 'local'}
          <line class="link" x1="110" y1={Y[d.id]} x2="160" y2="140" />
        {:else}
          <line class="link" class:broken={!ok} x1="110" y1={Y[d.id]} x2="235" y2="71" />
        {/if}
        <text class="t" class:good={ok} class:bad={!ok} x="100" y={Y[d.id] + 4}>{ok ? '✓' : '✕'}</text>
      {/each}
    </svg>
  </figure>

  <div class="status {out.tone}" aria-live="polite">
    <h3>{out.title}</h3>
    <p>{out.story}</p>
    <ul>
      {#each out.rules as r (r.id)}
        <li class:bad={!r.ok}>{r.label}: <strong>{r.ok ? 'works' : 'broken'}</strong></li>
      {/each}
    </ul>
  </div>

  <h4>What to look for on the box</h4>
  <ul class="look">
    <li><strong>Works with Home Assistant</strong>, which promises local control.</li>
    <li>The <strong>Matter</strong> logo. Matter over Wi-Fi works with your router; Matter over Thread also needs a Thread border router.</li>
    <li><strong>Zigbee</strong>, which needs a Zigbee USB radio (a coordinator) on your homelab.</li>
    <li>Wi-Fi devices that list a local API or can run <strong>ESPHome</strong>.</li>
    <li>A warning sign: an app account required before it does anything.</li>
  </ul>

  <p class="see-also">
    <a href="/guides/homelab-home-automation">Next: build your first automation</a>. See also:
    <a href="/guides/homelab-always-on-server">An always-on machine to plug the radio into</a>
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
    min-width: 9em;
    font-weight: 600;
  }
  .muted {
    margin: 0 0 var(--space-3);
    color: var(--text-faint);
    font-size: var(--fs-sm);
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
  .house {
    fill: none;
    stroke: var(--border-strong);
  }
  .box,
  .cloud {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
  }
  .cloud.dim {
    opacity: 0.4;
  }
  .t {
    font-size: 10px;
    fill: var(--text-faint);
  }
  .strong {
    fill: var(--text);
  }
  .t.good {
    fill: var(--accent);
  }
  .t.bad {
    fill: var(--danger);
  }
  .link {
    stroke: var(--accent);
    stroke-width: 1.5;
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
  .status.meh h3 {
    color: var(--warning);
  }
  .status.bad h3,
  li.bad strong {
    color: var(--danger);
  }
  h4 {
    margin: var(--space-3) 0 var(--space-1);
  }
  .see-also {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .see-also a {
    color: var(--accent);
  }
</style>
