<script lang="ts">
  // Pick a sensor's supply and output and see whether it goes straight into
  // a 3.3 V ESP32-C3 pin, needs a divider or a level shifter. Model in
  // sensorsBus.ts (#0773).
  import { OUTPUTS, PRESETS, classify, pinVoltsUnfixed, type Output, type Supply } from './sensorsBus';

  let supply = $state<Supply>(5);
  let output = $state<Output>('push-pull');

  const c = $derived(classify(supply, output));
  const unfixed = $derived(pinVoltsUnfixed(supply, output));
  const SUPPLIES: { v: Supply; label: string }[] = [
    { v: 3.3, label: '3.3 V' },
    { v: 5, label: '5 V' },
  ];
  function pick(p: (typeof PRESETS)[number]) {
    supply = p.supply;
    output = p.output;
  }
</script>

<div class="shift">
  <div class="presets">
    {#each PRESETS as p (p.id)}
      <button type="button" aria-pressed={p.supply === supply && p.output === output} onclick={() => pick(p)}>{p.label}</button>
    {/each}
  </div>
  <fieldset>
    <legend>Supply</legend>
    {#each SUPPLIES as s (s.v)}
      <label><input type="radio" name="supply" value={s.v} bind:group={supply} /> {s.label}</label>
    {/each}
  </fieldset>
  <fieldset>
    <legend>Output</legend>
    {#each OUTPUTS as o (o.id)}
      <label><input type="radio" name="output" value={o.id} bind:group={output} /> {o.label}</label>
    {/each}
  </fieldset>

  <svg viewBox="0 0 320 110" role="img" aria-label="Sensor on {supply} V: {c.title}. The pin sees {c.pinVolts.toFixed(1)} V.">
    <rect x="4" y="30" width="70" height="50" rx="4" class="box" />
    <text x="10" y="50" class="lab">sensor</text>
    <text x="10" y="68" class="lab">{supply} V</text>
    <line x1="74" y1="55" x2="120" y2="55" class="wire" />
    {#if c.fix === 'direct'}
      <line x1="120" y1="55" x2="220" y2="55" class="wire" />
    {:else if c.fix === 'divider'}
      <rect x="120" y="49" width="40" height="12" class="res" />
      <line x1="160" y1="55" x2="220" y2="55" class="wire" />
      <line x1="180" y1="55" x2="180" y2="70" class="wire" />
      <rect x="174" y="70" width="12" height="30" class="res" />
      <line x1="170" y1="100" x2="190" y2="100" class="wire" />
    {:else}
      <rect x="120" y="35" width="70" height="40" rx="3" class="box shifter" />
      <text x="126" y="58" class="lab">HV · LV</text>
      <line x1="190" y1="55" x2="220" y2="55" class="wire" />
    {/if}
    <rect x="220" y="30" width="96" height="50" rx="4" class="box" />
    <text x="226" y="50" class="lab">ESP32-C3 pin</text>
    <text x="226" y="68" class="lab">{c.pinVolts.toFixed(1)} V</text>
  </svg>

  {#if unfixed > 3.3}
    <p class="warn">Straight in, the pin would see {unfixed.toFixed(1)} V</p>
  {/if}
  <div class="verdict" class:bad={c.fix !== 'direct'} aria-live="polite">
    <strong>{c.title}</strong>
    <p>{c.text}</p>
  </div>

  <p class="see-also">
    See also: <a href="/guides/esp32-c3-analog-input">Reading analog voltages on the ESP32-C3</a> ·
    <a href="/guides/multimeter-voltage">Measuring voltage with a multimeter</a> ·
    <a href="/guides/sensors-i2c-basics">I²C in two wires</a>
  </p>
</div>

<style>
  .presets {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
    margin: 0 0 var(--space-2);
  }
  fieldset {
    margin: 0 0 var(--space-2);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    display: grid;
    gap: var(--space-1);
  }
  label {
    font-size: var(--fs-sm);
  }
  svg {
    width: 100%;
    display: block;
    margin: 0 0 var(--space-2);
  }
  .box {
    fill: var(--bg-panel);
    stroke: var(--border);
    stroke-width: 1.5;
  }
  .shifter {
    stroke: var(--accent);
  }
  .res {
    fill: var(--bg-panel);
    stroke: var(--accent);
    stroke-width: 2;
  }
  .wire {
    stroke: var(--text);
    stroke-width: 2;
  }
  .lab {
    font-family: var(--font-mono);
    font-size: 10px;
    fill: var(--text);
  }
  .warn {
    color: var(--warning);
    font-weight: 600;
  }
  .verdict p {
    margin: var(--space-1) 0 var(--space-2);
  }
  .verdict.bad strong {
    color: var(--warning);
  }
  .see-also {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .see-also a {
    color: var(--accent);
  }
</style>
