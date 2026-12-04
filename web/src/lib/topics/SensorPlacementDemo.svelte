<script lang="ts">
  // Sensor placement: put each sensor in a spot and see which everyday questions it answers.
  // Fully static: nothing here moves or blinks. Logic in homelabAutomate.ts (#0762).
  import { DEFAULT_PLACED, QUESTIONS, SENSORS, placementResult, type SensorId } from './homelabAutomate';

  let placed = $state<Record<SensorId, string>>({ ...DEFAULT_PLACED });

  const out = $derived(placementResult(placed));
  const marks = $derived(
    SENSORS.flatMap((s) => {
      const spot = s.spots.find((p) => p.id === placed[s.id]);
      return spot ? [{ id: s.id, mark: s.mark, x: spot.x, y: spot.y, warn: !!spot.warning }] : [];
    }),
  );
  const svgLabel = $derived(
    `${marks.length === 0 ? 'No sensors placed' : SENSORS.filter((s) => placed[s.id] !== 'none')
          .map((s) => `${s.label}: ${s.spots.find((p) => p.id === placed[s.id])?.label}`)
          .join('; ')}. ${out.title}${out.warnings.length ? `, ${out.warnings.length} in a bad spot` : ''}.`,
  );
</script>

<div class="sp">
  <div class="selects">
    {#each SENSORS as s (s.id)}
      <label>
        <span class="name">{s.label}</span>
        <select aria-label={s.label} bind:value={placed[s.id]}>
          <option value="none">Not placed</option>
          {#each s.spots as p (p.id)}
            <option value={p.id}>{p.label}</option>
          {/each}
        </select>
        <span class="muted">{s.power}</span>
      </label>
    {/each}
  </div>

  <figure>
    <svg viewBox="0 0 400 220" role="img" aria-label={svgLabel}>
      <rect class="room" x="10" y="10" width="100" height="200" />
      <rect class="room" x="110" y="10" width="160" height="110" />
      <rect class="room" x="270" y="10" width="120" height="110" />
      <rect class="room" x="110" y="120" width="280" height="90" />
      <text class="t" x="60" y="110" text-anchor="middle">hall</text>
      <text class="t" x="190" y="60" text-anchor="middle">living room</text>
      <text class="t" x="330" y="60" text-anchor="middle">bedroom</text>
      <text class="t" x="250" y="170" text-anchor="middle">kitchen and laundry</text>
      {#each SENSORS as s (s.id)}
        {#each s.spots as p (p.id)}
          <circle class="spot" cx={p.x} cy={p.y} r="3" />
        {/each}
      {/each}
      {#each marks as m (m.id)}
        <circle class="mark" class:warn={m.warn} cx={m.x} cy={m.y} r="9" />
        <text class="t strong" x={m.x} y={m.y + 3.5} text-anchor="middle">{m.mark}</text>
        {#if m.warn}<text class="t bad" x={m.x + 11} y={m.y - 6}>✕</text>{/if}
      {/each}
    </svg>
  </figure>

  <div class="status {out.tone}" aria-live="polite">
    <h3>{out.title}</h3>
    <ul>
      {#each QUESTIONS as q (q.id)}
        <li>{q.text} <strong class:yes={out.answered.includes(q.id)}>{out.answered.includes(q.id) ? 'answered' : 'not yet'}</strong></li>
      {/each}
    </ul>
    {#each out.warnings as w (w)}
      <p class="warning">✕ {w}</p>
    {/each}
  </div>

  <h4>Buy or build</h4>
  <p>
    Zigbee and Thread sensors run on a coin cell or AA battery for a long time. Wi-Fi sensors usually want a plug. Or build your own with an ESP32 and
    ESPHome.
  </p>

  <p class="see-also">
    <a href="/guides/homelab-home-automation">Next: build your first automation</a>. See also:
    <a href="/guides/esp32-c3-analog-input">Read an analog sensor with an ESP32</a>,
    <a href="/guides/homelab-local-first-devices">Pick sensors that keep working without the internet</a>
  </p>
</div>

<style>
  .selects {
    display: grid;
    gap: var(--space-2);
    margin-bottom: var(--space-3);
  }
  label {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .name {
    min-width: 12em;
    font-weight: 600;
  }
  select {
    font: inherit;
    font-size: var(--fs-sm);
    color: var(--text);
    background: var(--bg-panel);
    border: var(--border-w) solid var(--border-strong);
    border-radius: 6px;
    padding: 4px 8px;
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
  .room {
    fill: none;
    stroke: var(--border-strong);
  }
  .spot {
    fill: var(--text-faint);
    opacity: 0.5;
  }
  .mark {
    fill: var(--bg-panel);
    stroke: var(--accent);
    stroke-width: 2;
  }
  .mark.warn {
    stroke: var(--danger);
    stroke-dasharray: 3 2;
  }
  .t {
    font-size: 10px;
    fill: var(--text-faint);
  }
  .strong {
    fill: var(--text);
  }
  .t.bad {
    fill: var(--danger);
  }
  .status h3 {
    margin: var(--space-3) 0 var(--space-1);
    font-size: var(--fs-lg);
  }
  .status.good h3,
  strong.yes {
    color: var(--accent);
  }
  .status.meh h3 {
    color: var(--warning);
  }
  .status.bad h3,
  .warning {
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
