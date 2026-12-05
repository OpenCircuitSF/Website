<script lang="ts">
  // Light level: drag the light from night to full sun and compare a
  // photoresistor in a divider with a BH1750's lux. Fully static.
  // Logic in sensorsLight.ts (#0774).
  import {
    ADC_TOP_MV,
    DARK_MV,
    FIXED_RESISTORS,
    LIGHT_LEVELS,
    LIGHT_LIB_DEPS,
    LIGHT_SKETCH,
    SUPPLY_MV,
    bh1750Reading,
    formatLux,
    ldrReading,
    luxFromSlider,
    ohmsLabel,
    sliderFromLux,
  } from './sensorsLight';

  let pos = $state(sliderFromLux(150));
  let fixedIdx = $state(1);

  const lux = $derived(luxFromSlider(pos));
  const fixed = $derived(FIXED_RESISTORS[fixedIdx]);
  const ldr = $derived(ldrReading(lux, fixed));
  const bh = $derived(bh1750Reading(lux));
  const nearest = $derived(
    LIGHT_LEVELS.reduce((a, b) => (Math.abs(Math.log10(b.lux / lux)) < Math.abs(Math.log10(a.lux / lux)) ? b : a)).label,
  );
  const bx = (mv: number) => 220 + (mv / SUPPLY_MV) * 200;
  const svgLabel = $derived(
    `At ${formatLux(lux)} lux the divider gives ${ldr.mv} mV${ldr.flat ? ', above what the ADC tracks' : ''}, read as ${ldr.dark ? 'dark' : 'light'}; the BH1750 reports ${bh.lux} lux.`,
  );
</script>

<div class="light">
  <label
    >Light: {formatLux(lux)} lux ({nearest})
    <input type="range" min="0" max="600" step="1" aria-valuetext="{formatLux(lux)} lux, {nearest}" bind:value={pos} /></label
  >
  <div class="group" role="group" aria-label="Light levels">
    {#each LIGHT_LEVELS as l (l.label)}
      <button type="button" onclick={() => (pos = sliderFromLux(l.lux))}>{l.label}</button>
    {/each}
  </div>

  <div class="group" role="radiogroup" aria-label="Fixed resistor in the divider">
    {#each FIXED_RESISTORS as o, i (o)}
      <button type="button" role="radio" aria-checked={fixedIdx === i} class:on={fixedIdx === i} onclick={() => (fixedIdx = i)}>{ohmsLabel(o)}</button>
    {/each}
  </div>

  <figure>
    <svg viewBox="0 0 440 150" role="img" aria-label={svgLabel}>
      <text class="t" x="60" y="14">3V3</text>
      <line class="w" x1="60" y1="18" x2="60" y2="30" />
      <rect class="part" x="50" y="30" width="20" height="35" rx="3" />
      <text class="t" x="110" y="51">photoresistor</text>
      <line class="w" x1="60" y1="65" x2="60" y2="85" />
      <circle class="node" cx="60" cy="75" r="5" style="opacity: {0.25 + (0.75 * Math.min(ldr.mv, SUPPLY_MV)) / SUPPLY_MV}" />
      <line class="w" x1="60" y1="75" x2="100" y2="75" />
      <text class="t" x="125" y="78">GPIO 3</text>
      <rect class="part" x="50" y="85" width="20" height="35" rx="3" />
      <text class="t" x="105" y="106">{ohmsLabel(fixed)}</text>
      <line class="w" x1="60" y1="120" x2="60" y2="132" />
      <text class="t" x="60" y="145">GND</text>

      <rect class="flat" x={bx(ADC_TOP_MV)} y="60" width={bx(SUPPLY_MV) - bx(ADC_TOP_MV)} height="30" />
      <rect class="bar" x="220" y="60" width="200" height="30" />
      <line class="dark" x1={bx(DARK_MV)} y1="55" x2={bx(DARK_MV)} y2="95" />
      <text class="t" x={bx(DARK_MV)} y="50">dark</text>
      <text class="t" x={bx(2900)} y="50">flat</text>
      <line class="marker" x1={bx(ldr.mv)} y1="56" x2={bx(ldr.mv)} y2="94" />
      <text class="t" x="220" y="108">0 mV</text>
      <text class="t" x="420" y="108">3300 mV</text>
    </svg>
  </figure>

  <div class="status" aria-live="polite">
    <h3>{nearest}: {formatLux(lux)} lux</h3>
    <p>
      Photoresistor with {ohmsLabel(fixed)}: {ldr.mv} mV, “{ldr.dark ? 'dark' : 'light'}”{ldr.flat
        ? '. Above about 2.5 V the ADC reads the same, so it can’t tell brighter light apart.'
        : '.'}
    </p>
    <p>
      BH1750: {bh.lux.toLocaleString('en-US')} lux{bh.saturated
        ? ', its maximum: direct sun is brighter than it can count.'
        : bh.belowOne
          ? ': below 1 lux it reads 0.'
          : '.'}
    </p>
  </div>

  <h4>Try it on a board</h4>
  <ul>
    <li>Photoresistor from 3V3 to GPIO 3</li>
    <li>10 kΩ resistor from GPIO 3 to GND</li>
    <li>BH1750: VCC to 3V3, GND to GND, SDA to GPIO 5, SCL to GPIO 6, ADDR to GND</li>
  </ul>
  <pre><code>{LIGHT_SKETCH}</code></pre>
  <pre><code>{LIGHT_LIB_DEPS}</code></pre>
  <p>
    Upload it and open the serial monitor at 115200 baud: it works the same on Mac, Windows and Linux. See
    <a href="/guides/platformio-first-project">your first PlatformIO project</a> and <a href="/guides/esp32-c3-serial-output">serial output</a>.
  </p>

  <p class="muted">Simulated with a typical photoresistor; real ones vary by a factor of two. The BH1750 is within about 20 percent.</p>
  <p class="see-also">
    See also: <a href="/guides/esp32-c3-analog-input">Reading analog voltages</a> ·
    <a href="/guides/sensors-i2c-basics">I²C in two wires</a> ·
    <a href="/guides/ohms-law-resistors">Ohm’s law and resistors</a>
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
  .muted {
    margin: 0 0 var(--space-2);
    color: var(--text-faint);
    font-size: var(--fs-sm);
  }
  label {
    display: grid;
    gap: 2px;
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
  .t {
    font-size: 10px;
    fill: var(--text-faint);
    text-anchor: middle;
  }
  .status {
    padding: var(--space-4);
    border: 2px solid var(--accent);
    border-radius: 6px;
    background: var(--bg-panel);
  }
  .status h3 {
    margin: 0 0 var(--space-1);
  }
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
  .w {
    stroke: var(--border-strong);
    stroke-width: 1.5;
  }
  .part {
    fill: var(--bg-panel);
    stroke: var(--text);
  }
  .node {
    fill: var(--accent);
  }
  .bar {
    fill: none;
    stroke: var(--border-strong);
  }
  .flat {
    fill: var(--warning);
    fill-opacity: 0.25;
  }
  .dark {
    stroke: var(--text-faint);
    stroke-dasharray: 3 3;
  }
  .marker {
    stroke: var(--accent);
    stroke-width: 3;
  }
</style>
