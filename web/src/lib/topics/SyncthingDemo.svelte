<script lang="ts">
  // Syncthing guide (#0759, #0768): a Mac, a Windows PC and a Raspberry Pi share notes.txt. Take one offline,
  // edit on two, bring them back and watch what syncs and when a conflict file
  // appears. Logic in homelabMediaSync.ts.
  import { DEVICES, editOn, initialSync, setOnline, summarize, type DeviceId } from './homelabMediaSync';

  let s = $state(initialSync());
  const sum = $derived(summarize(s));
  const conflicts = $derived(s.devices.laptop.conflicts.length || s.devices.pc.conflicts.length || s.devices.box.conflicts.length
    ? [...new Set(DEVICES.flatMap((d) => s.devices[d.id].conflicts))].sort()
    : []);

  const POS: Record<DeviceId, { x: number; y: number }> = {
    laptop: { x: 70, y: 50 },
    pc: { x: 330, y: 50 },
    box: { x: 200, y: 170 },
  };
  const PAIRS: [DeviceId, DeviceId][] = [
    ['laptop', 'pc'],
    ['laptop', 'box'],
    ['pc', 'box'],
  ];
  const labelOf = (d: DeviceId) => DEVICES.find((x) => x.id === d)!.label;
  const versionText = (d: DeviceId) => {
    const f = s.devices[d].file;
    return f.id === 0 ? 'original' : `edit ${f.id} by ${labelOf(f.by)}`;
  };
  const svgLabel = $derived(
    DEVICES.map((d) => `${d.label} ${s.devices[d.id].online ? 'online' : 'offline'}, ${versionText(d.id)}`).join('; ') +
      `. ${sum.title}.`,
  );
</script>

<!-- #0761: illustration slot -->
<div class="st">
  <div class="rows">
    {#each DEVICES as d (d.id)}
      <div class="row">
        <span class="name">{d.label}</span>
        <button type="button" aria-pressed={s.devices[d.id].online} class:on={s.devices[d.id].online} onclick={() => (s = setOnline(s, d.id, !s.devices[d.id].online))}>{d.label} online</button>
        <button type="button" onclick={() => (s = editOn(s, d.id))}>Edit notes.txt on {d.label}</button>
      </div>
    {/each}
    <button type="button" class="reset" onclick={() => (s = initialSync())}>Reset</button>
  </div>

  <svg viewBox="0 0 400 230" role="img" aria-label={svgLabel}>
    {#each PAIRS as [a, b] (a + b)}
      <line x1={POS[a].x} y1={POS[a].y} x2={POS[b].x} y2={POS[b].y} class="pair" class:up={s.devices[a].online && s.devices[b].online} />
    {/each}
    {#each DEVICES as d (d.id)}
      {@const p = POS[d.id]}
      {@const st = s.devices[d.id]}
      <rect x={p.x - 50} y={p.y - 22} width="100" height="44" rx="5" class="dev" class:off={!st.online} />
      <text x={p.x} y={p.y - 6} class="txt">{d.label}</text>
      <text x={p.x} y={p.y + 8} class="txt faint">{versionText(d.id)}</text>
      {#if !st.online}<text x={p.x} y={p.y + 19} class="txt bad">offline</text>{/if}
      {#if st.conflicts.length}
        <path d="M{p.x - 8} {p.y + 28} h10 l5 5 v14 h-15 z" class="cfile" />
        <text x={p.x + 18} y={p.y + 42} class="txt warn">{st.conflicts.length}</text>
      {/if}
    {/each}
  </svg>

  <div class="result {sum.tone}" aria-live="polite">
    <p class="last">{s.last}</p>
    <h3>{sum.title}</h3>
    <p>{sum.body}</p>
    {#if conflicts.length}
      <ul>
        {#each conflicts as c (c)}<li><code>{c}</code></li>{/each}
      </ul>
    {/if}
  </div>

  <p>Sync is not a backup: a deleted file is deleted everywhere. <a href="/guides/homelab-backups">Back up every computer in the house</a></p>
  <p class="caption">On the Raspberry Pi (Raspberry Pi OS)</p>
  <pre><code>sudo apt install syncthing
sudo systemctl enable --now syncthing@$USER.service</code></pre>
  <p class="caption">Then, on your Mac</p>
  <pre><code>ssh -L 8384:localhost:8384 you@raspberrypi.local</code></pre>
  <p class="note">Leave that running and open http://localhost:8384 on your Mac to reach the Pi’s Syncthing page.</p>
  <p class="note">A simplified model: one file, and devices sync the moment they can reach each other.</p>
</div>

<style>
  .rows {
    display: grid;
    gap: var(--space-2);
    margin-bottom: var(--space-3);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .name {
    min-width: 7em;
    font-weight: 600;
  }
  button {
    font: inherit;
    font-size: var(--fs-sm);
    padding: 6px 12px;
    border-radius: 6px;
    border: var(--border-w) solid var(--border-strong);
    background: var(--bg-panel);
    color: var(--text);
    cursor: pointer;
  }
  button[aria-pressed='true'] {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
  }
  .reset {
    justify-self: start;
  }
  svg {
    display: block;
    width: 100%;
    max-width: 480px;
    margin: 0 auto var(--space-3);
  }
  .pair {
    stroke: var(--text-faint);
    stroke-width: 1.5;
    stroke-dasharray: 5 4;
  }
  .pair.up {
    stroke: var(--accent);
    stroke-width: 2.5;
    stroke-dasharray: none;
  }
  .dev {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
    stroke-width: 1.5;
  }
  .dev.off {
    stroke-dasharray: 4 3;
  }
  .cfile {
    fill: none;
    stroke: var(--warning);
    stroke-width: 1.5;
  }
  .txt {
    fill: var(--text);
    font: 10px var(--font-mono);
    text-anchor: middle;
  }
  .txt.faint {
    fill: var(--text-faint);
  }
  .txt.bad {
    fill: var(--danger);
  }
  .txt.warn {
    fill: var(--warning);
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
  .last {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  h3 {
    margin: 0 0 var(--space-1);
  }
  .result p {
    margin: 0 0 var(--space-2);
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
