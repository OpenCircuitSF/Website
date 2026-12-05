<script lang="ts">
  // Temperature and humidity: pick a DHT22, SHT31 or BME280, see how it wires
  // and how close it reads, then move it next to the board and watch it read
  // warm and dry. Fully static. Logic in sensorsClimate.ts (#0774).
  import { formatTemp } from '../temperature';
  import { tempUnit } from '../tempUnit.svelte';
  import { BME280_SKETCH, PLACEMENTS, SENSORS, boardHeatC, climateReading, formatDelta, sensorById, type ClimateSensorId, type Placement } from './sensorsClimate';

  let id = $state<ClimateSensorId>('bme280');
  let roomC = $state(21);
  let rh = $state(50);
  let placement = $state<Placement>('touching');
  let wifi = $state(true);

  const s = $derived(sensorById(id));
  const r = $derived(climateReading(id, roomC, rh, placement, wifi));
  const unit = $derived(tempUnit.value);
  const ft = (c: number) => formatTemp(c, tempUnit.value);
  const placementLabel = $derived(PLACEMENTS.find((p) => p.id === placement)!.label.toLowerCase());
  const sensorX = $derived(placement === 'touching' ? 131 : placement === 'beside' ? 210 : 340);
  const heat = $derived(0.2 + boardHeatC('touching', wifi) / 3.75);
  const svgLabel = $derived(
    `${s.label} ${placementLabel}${wifi ? ', WiFi on' : ''}: reads ${ft(r.tempC)} and ${Math.round(r.rh)}% in a room at ${ft(roomC)} and ${rh}%.`,
  );
  const bme = sensorById('bme280');
</script>

<div class="cs">
  <div class="group" role="radiogroup" aria-label="Sensor">
    {#each SENSORS as x (x.id)}
      <button type="button" role="radio" aria-checked={id === x.id} class:on={id === x.id} onclick={() => (id = x.id)}>{x.label}</button>
    {/each}
  </div>
  <div class="card">
    <p><strong>{s.measures}.</strong> {s.bus}. {s.speed}.</p>
    {#if s.address}<p>Address: {s.address}</p>{/if}
    <ul>
      {#each s.wiring as w (w)}<li>{w}</li>{/each}
    </ul>
    <p>
      Accurate to about {formatDelta(s.tempAccC, unit)} and {s.rhAcc}% humidity{#if s.pressureAccHpa !== null}, and {s.pressureAccHpa} hPa pressure{/if}.
    </p>
  </div>

  <fieldset>
    <legend>The room</legend>
    <label>Room temperature: {ft(roomC)} <input type="range" min="10" max="35" step="1" aria-valuetext={ft(roomC)} bind:value={roomC} /></label>
    <label>Humidity: {rh}% <input type="range" min="20" max="90" step="5" aria-valuetext="{rh}%" bind:value={rh} /></label>
  </fieldset>

  <div class="group" role="radiogroup" aria-label="Where the sensor sits">
    {#each PLACEMENTS as p (p.id)}
      <button type="button" role="radio" aria-checked={placement === p.id} class:on={placement === p.id} onclick={() => (placement = p.id)}>{p.label}</button>
    {/each}
  </div>
  <label class="check"><input type="checkbox" bind:checked={wifi} /> WiFi on</label>

  <figure>
    <svg viewBox="0 0 440 140" role="img" aria-label={svgLabel}>
      <rect class="bb" x="10" y="50" width="420" height="60" rx="4" />
      <circle class="halo" cx="80" cy="80" r={wifi ? 70 : 50} style="opacity: {heat}" />
      <rect class="board" x="40" y="60" width="90" height="40" rx="3" />
      <text class="t strong" x="85" y="84">ESP32-C3</text>
      {#if placement === 'away'}
        <path class="wire" d="M130 72 C 220 30, 280 30, {sensorX} 72" />
        <path class="wire" d="M130 88 C 220 120, 280 120, {sensorX} 88" />
      {/if}
      <rect class="sensor {r.verdict}" x={sensorX} y="65" width="30" height="30" rx="3" />
      <text class="t" x={sensorX + 15} y="125">{s.id === 'dht22' ? 'DHT22' : s.label}</text>
    </svg>
  </figure>

  <div class="status {r.verdict}" aria-live="polite">
    <h3>{r.verdict === 'good' ? 'Reads the room' : 'Reads the board, not the room'}</h3>
    <p>Reads {ft(r.tempC)} and {Math.round(r.rh)}% humidity{r.pressureHpa !== null ? `, ${r.pressureHpa} hPa` : ''}.</p>
    {#if r.extraC > 0}
      <p>
        That is {formatDelta(r.extraC, unit)} too warm and {Math.round(rh - r.rh)}% too dry, {r.verdict === 'good' ? 'within' : 'more than'} the sensor’s own error
        of {formatDelta(s.tempAccC, unit)}.
      </p>
    {/if}
  </div>

  <h4>Try it on a board: a BME280</h4>
  <p>{bme.wiring.join(', ')}.</p>
  <pre><code>{BME280_SKETCH}</code></pre>
  <pre><code>{bme.libDeps}</code></pre>
  <p class="muted">readTemperature() gives Celsius; multiply by 1.8 and add 32 for Fahrenheit.</p>
  <p>
    Upload it and open the serial monitor at 115200 baud: it works the same on Mac, Windows and Linux. See
    <a href="/guides/platformio-first-project">your first PlatformIO project</a> and <a href="/guides/esp32-c3-serial-output">serial output</a>.
  </p>

  <p class="muted">
    Readings are simulated. The accuracy figures are the makers’ typical values; how much a board warms a sensor depends on the board, the case and the air
    around it.
  </p>
  <p class="see-also">
    See also: <a href="/guides/sensors-i2c-basics">I²C in two wires</a> ·
    <a href="/guides/homelab-sensors-at-home">Where to put sensors at home</a> ·
    <a href="/guides/esp32-c3-deep-sleep">Deep sleep, for a battery sensor</a>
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
  .card {
    margin: var(--space-2) 0;
    padding: var(--space-3);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    font-size: var(--fs-sm);
  }
  .card p,
  .card ul {
    margin: 0 0 var(--space-1);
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
  .bb {
    fill: var(--bg-panel);
    stroke: var(--border);
  }
  .halo {
    fill: var(--warning);
    fill-opacity: 0.25;
  }
  .board {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
    stroke-width: 2;
  }
  .wire {
    fill: none;
    stroke: var(--border-strong);
    stroke-width: 1.5;
  }
  .sensor {
    fill: var(--bg-panel);
    stroke: var(--accent);
    stroke-width: 2;
  }
  .sensor.off {
    stroke: var(--warning);
  }
  .t {
    font-size: 10px;
    fill: var(--text-faint);
    text-anchor: middle;
  }
  .t.strong {
    fill: var(--text);
  }
  .status {
    padding: var(--space-4);
    border: 2px solid var(--accent);
    border-radius: 6px;
    background: var(--bg-panel);
  }
  .status.off {
    border-color: var(--warning);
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
</style>
