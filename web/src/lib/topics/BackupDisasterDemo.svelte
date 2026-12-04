<script lang="ts">
  // Homelab backups guide (#0760): choose where your copies live, pick a
  // disaster, and see whether your files make it. Logic in homelabCare.ts.
  import { DISASTERS, PLACES, rule321, survive, type Disaster, type Place } from './homelabCare';

  let places = $state<Place[]>(['laptop']);
  let versions = $state(true);
  let disaster = $state<Disaster>('fire');

  const result = $derived(survive(disaster, places, versions));
  const all = $derived(DISASTERS.map((d) => ({ d, s: survive(d.id, places, versions) })));
  const r321 = $derived(rule321(places));
  const heading = $derived(result.outcome === 'safe' ? 'You keep your files' : result.outcome === 'risky' ? 'Maybe' : 'Files lost');
  const disasterLabel = $derived(DISASTERS.find((d) => d.id === disaster)!.label);

  // Which places the disaster itself destroys or reaches.
  function destroyed(p: Place): boolean {
    if (!places.includes(p)) return false;
    if (result.savedBy.includes(p)) return false;
    switch (disaster) {
      case 'dead-drive':
      case 'stolen':
        return p === 'laptop';
      case 'fire':
        return p === 'laptop' || p === 'homelab';
      default:
        return true;
    }
  }

  function toggle(p: Place, on: boolean) {
    places = on ? PLACES.map((x) => x.id).filter((x) => x === p || places.includes(x)) : places.filter((x) => x !== p);
  }

  const SHORT: Record<Place, string> = { laptop: 'Laptop', homelab: 'Homelab', offsite: 'Friend’s', cloud: 'Cloud' };
  const POS: Record<Place, { x: number; y: number }> = {
    laptop: { x: 40, y: 80 },
    homelab: { x: 150, y: 80 },
    offsite: { x: 330, y: 80 },
    cloud: { x: 450, y: 40 },
  };
  const svgLabel = $derived(`${disasterLabel}: ${heading.toLowerCase()}. ${result.why}`);
</script>

<div class="bk">
  <fieldset>
    <legend>Where your copies live</legend>
    {#each PLACES as p (p.id)}
      <label
        ><input
          type="checkbox"
          checked={places.includes(p.id)}
          disabled={p.id === 'laptop'}
          onchange={(e) => toggle(p.id, e.currentTarget.checked)}
        />
        {p.label}</label
      >
    {/each}
    <label class="ver"><input type="checkbox" bind:checked={versions} /> Backups keep older versions</label>
  </fieldset>

  <p class="group">Disaster</p>
  <div class="opts" role="radiogroup" aria-label="Disaster">
    {#each DISASTERS as d (d.id)}
      <button type="button" role="radio" aria-checked={disaster === d.id} class:on={disaster === d.id} onclick={() => (disaster = d.id)}
        >{d.label}</button
      >
    {/each}
  </div>

  <svg viewBox="0 0 560 160" role="img" aria-label={svgLabel}>
    <path d="M10 70 L140 15 L270 70 V150 H10 Z" class="house" />
    <text x="140" y="60" class="txt faint">home</text>
    {#each PLACES as p (p.id)}
      {@const pos = POS[p.id]}
      {@const on = places.includes(p.id)}
      {@const dead = destroyed(p.id)}
      {@const saved = result.savedBy.includes(p.id)}
      <rect
        x={pos.x}
        y={pos.y}
        width="90"
        height="44"
        rx="5"
        class="box"
        class:off={!on}
        class:dead
        class:saved
      />
      <text x={pos.x + 45} y={pos.y + 26} class="txt" class:muted={!on}>{SHORT[p.id]}</text>
      {#if dead}
        <path d="M{pos.x + 25} {pos.y + 6} l40 32 M{pos.x + 65} {pos.y + 6} l-40 32" class="cross" />
      {/if}
    {/each}
  </svg>

  <div class="result {result.outcome}" aria-live="polite">
    <h3>{heading}</h3>
    <p>{result.why}</p>
    <p>
      {r321.copies} copies, {r321.kinds} kinds of storage, {r321.away} away from home: {r321.met ? '3-2-1 met' : '3-2-1 not met yet'}
    </p>
  </div>

  <table>
    <caption>Every disaster</caption>
    <tbody>
      {#each all as row (row.d.id)}
        <tr><th scope="row">{row.d.label}</th><td class={row.s.outcome}>{row.s.outcome === 'safe' ? 'safe' : row.s.outcome === 'risky' ? 'maybe' : 'lost'}</td></tr>
      {/each}
    </tbody>
  </table>

  <details>
    <summary>How to point each computer at the homelab</summary>
    <p>A Samba share a Mac can use for Time Machine (in /etc/samba/smb.conf on the Linux box):</p>
    <pre class="code"><code
        >{`[global]
   vfs objects = catia fruit streams_xattr
   fruit:metadata = stream
[timemachine]
   path = /srv/timemachine
   valid users = you
   read only = no
   fruit:time machine = yes
   fruit:time machine max size = 1T`}</code
      ></pre>
    <p>A Linux box backing up with restic over SSH (keep the password safe: lose it and the backup is gone):</p>
    <pre class="code"><code
        >{`restic -r sftp:you@homelab.local:/srv/restic init
restic -r sftp:you@homelab.local:/srv/restic backup ~/Documents`}</code
      ></pre>
  </details>

  <p class="see-also">
    See also: <a href="/guides/pi-backup-sd-card">Back up a Pi’s SD card</a> ·
    <a href="/guides/immich-photo-backup">Your own photo backup</a> ·
    <a href="/guides/syncthing-file-sync">Syncthing file sync</a>
  </p>
</div>

<style>
  fieldset {
    margin: 0 0 var(--space-3);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    display: grid;
    gap: var(--space-1);
  }
  .ver {
    margin-top: var(--space-2);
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
    max-width: 560px;
    margin: 0 auto var(--space-3);
  }
  .house {
    fill: none;
    stroke: var(--border-strong);
    stroke-width: 1.5;
  }
  .box {
    fill: var(--bg-panel);
    stroke: var(--text-muted);
    stroke-width: 1.5;
  }
  .box.off {
    stroke: var(--text-faint);
    stroke-dasharray: 5 4;
  }
  .box.saved {
    stroke: var(--accent);
    stroke-width: 3;
  }
  .box.dead {
    stroke: var(--danger);
    stroke-width: 2.5;
  }
  .cross {
    stroke: var(--danger);
    stroke-width: 3;
  }
  .txt {
    fill: var(--text);
    font: 12px var(--font-mono);
    text-anchor: middle;
  }
  .txt.muted,
  .txt.faint {
    fill: var(--text-faint);
  }
  .result {
    padding: var(--space-4);
    border: 2px solid var(--accent);
    border-radius: 6px;
    background: var(--bg-panel);
    margin-bottom: var(--space-3);
  }
  .result.risky {
    border-color: var(--warning);
  }
  .result.lost {
    border-color: var(--danger);
  }
  h3 {
    margin: 0 0 var(--space-1);
  }
  .result p {
    margin: 0 0 var(--space-2);
  }
  table {
    border-collapse: collapse;
    margin-bottom: var(--space-3);
    font-size: var(--fs-sm);
  }
  caption {
    text-align: left;
    font-weight: 600;
  }
  th,
  td {
    text-align: left;
    padding: 2px var(--space-2) 2px 0;
    font-weight: normal;
  }
  td.safe {
    color: var(--accent);
  }
  td.risky {
    color: var(--warning);
  }
  td.lost {
    color: var(--danger);
  }
  pre {
    padding: var(--space-3);
    overflow-x: auto;
    background: var(--bg-panel);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
  }
  .see-also {
    margin: var(--space-2) 0 0;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
</style>
