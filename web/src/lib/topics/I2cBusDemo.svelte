<script lang="ts">
  // Add breakout boards to an ESP32-C3's I²C bus and see what a scanner
  // finds, including an address clash. Model in sensorsBus.ts (#0777).
  import { BREAKOUTS, SCANNER_SKETCH, addressOf, busVerdict, hex, parallelKohm, scan, type OnBus } from './sensorsBus';

  let on = $state<Record<string, boolean>>({ temp: true, temp2: false, light: true, oled: true });
  let alt = $state<Record<string, boolean>>({ temp: false, temp2: false, light: false, oled: false });
  let noPullups = $state(false);

  const bus = $derived<OnBus[]>(BREAKOUTS.filter((b) => on[b.id]).map((b) => ({ id: b.id, alt: alt[b.id] })));
  const result = $derived(scan(bus, !noPullups));
  const verdict = $derived(busVerdict(bus, !noPullups));
  const clashSet = $derived(new Set(scan(bus, true).clashes));
</script>

<div class="i2c">
  {#each BREAKOUTS as b (b.id)}
    <fieldset>
      <legend>{b.label} ({b.chip})</legend>
      <label><input type="checkbox" bind:checked={on[b.id]} aria-label="{b.label} ({b.chip})" /> On the bus</label>
      {#if on[b.id]}
        <label><input type="checkbox" bind:checked={alt[b.id]} aria-label="{b.label}: address jumper bridged" /> Address jumper bridged</label>
      {/if}
    </fieldset>
  {/each}
  <label class="pull"><input type="checkbox" bind:checked={noPullups} /> Remove the pull-ups</label>

  <svg viewBox="0 0 320 130" role="img" aria-label="I²C bus on GPIO 5 and 6: {verdict.text}">
    <rect x="4" y="30" width="60" height="70" rx="4" class="board" />
    <text x="10" y="50" class="lab">SuperMini</text>
    <text x="10" y="70" class="lab">SDA 5</text>
    <text x="10" y="88" class="lab">SCL 6</text>
    <line x1="64" y1="66" x2="316" y2="66" class="sda" />
    <line x1="64" y1="84" x2="316" y2="84" class="scl" />
    {#each bus as b, i (b.id)}
      {@const x = 90 + i * 58}
      {@const a = addressOf(b)}
      <line x1={x + 20} y1="66" x2={x + 20} y2="100" class="sda" />
      <line x1={x + 30} y1="84" x2={x + 30} y2="100" class="scl" />
      <rect x={x} y="100" width="50" height="26" rx="3" class="board" class:clash={clashSet.has(a)} />
      <text x={x + 4} y="117" class="lab">{hex(a)}</text>
    {/each}
  </svg>

  <p class="note">Pull-ups in parallel: {noPullups || bus.length === 0 ? 'none' : `${parallelKohm(bus.length).toFixed(1)} kΩ`}</p>
  <pre class="code monitor">{result.lines.join('\n')}</pre>
  <p class="verdict" class:bad={!verdict.ok} aria-live="polite">{verdict.text}</p>
  <pre class="code">{SCANNER_SKETCH}</pre>

  <p class="see-also">
    See also: <a href="/guides/sensors-pull-up-resistors">Why an unconnected pin reads random values</a> ·
    <a href="/guides/esp32-c3-reserved-pins">Which ESP32-C3 pins are safe to use?</a> ·
    <a href="/guides/esp32-c3-serial-output">Where did my Serial output go?</a>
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
    font-size: var(--fs-sm);
  }
  .pull {
    display: block;
    margin: 0 0 var(--space-2);
  }
  svg {
    width: 100%;
    display: block;
    margin: 0 0 var(--space-2);
  }
  .board {
    fill: var(--bg-panel);
    stroke: var(--border);
    stroke-width: 1.5;
  }
  .board.clash {
    stroke: var(--warning);
    stroke-width: 2.5;
  }
  .sda {
    stroke: var(--accent);
    stroke-width: 2;
  }
  .scl {
    stroke: var(--text-muted);
    stroke-width: 2;
  }
  .lab {
    font-family: var(--font-mono);
    font-size: 10px;
    fill: var(--text);
  }
  .note {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .verdict {
    font-weight: 600;
  }
  .verdict.bad {
    color: var(--warning);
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
  .monitor {
    color: var(--accent);
  }
  .see-also {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .see-also a {
    color: var(--accent);
  }
</style>
