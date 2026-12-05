<script lang="ts">
  // Reed switch: slide a door open and shut and see the gap, the switch and
  // what an INPUT_PULLUP pin reads, for both kinds of switch. Fully static.
  // Logic in sensorsReed.ts (#0774).
  import { REED_KINDS, REED_SKETCH, door, mountAdvice, type ReedKind } from './sensorsReed';

  let kind = $state<ReedKind>('no');
  let shutGap = $state(5);
  let openMm = $state(0);
  let wireCut = $state(false);

  const d = $derived(door(kind, shutGap, openMm, wireCut));
  const adv = $derived(mountAdvice(shutGap));
  const kindInfo = $derived(REED_KINDS.find((k) => k.id === kind)!);
  const warn = $derived(d.says === 'unsure' || (wireCut && kind === 'nc'));
  const heading = $derived(d.says === 'shut' ? 'Shut' : d.says === 'open' ? 'Open' : 'Can’t tell');
  const magnetX = $derived(90 + d.gapMm * 2.5);
  const svgLabel = $derived(
    `${kindInfo.label}, door open ${openMm} mm, gap ${d.gapMm} mm: the switch is ${d.contact}, the pin reads ${d.pin}, the sketch says the door is ${d.says}.`,
  );
</script>

<div class="reed">
  <div class="group" role="radiogroup" aria-label="Kind of reed switch">
    {#each REED_KINDS as k (k.id)}
      <button type="button" role="radio" aria-checked={kind === k.id} class:on={kind === k.id} onclick={() => (kind = k.id)}>{k.label}</button>
    {/each}
  </div>
  <p class="muted">{kindInfo.note}</p>

  <fieldset>
    <legend>The door</legend>
    <label>Door open: {openMm} mm <input type="range" min="0" max="60" step="1" aria-valuetext="{openMm} millimeters" bind:value={openMm} /></label>
    <label
      >Gap between magnet and switch when shut: {shutGap} mm
      <input type="range" min="2" max="20" step="1" aria-valuetext="{shutGap} millimeters" bind:value={shutGap} /></label
    >
    <p class="muted">{adv.text}</p>
    <label class="check"><input type="checkbox" bind:checked={wireCut} /> Cut the wire</label>
  </fieldset>

  <figure>
    <svg viewBox="0 0 440 150" role="img" aria-label={svgLabel}>
      <rect class="frame" x="20" y="15" width="40" height="120" />
      <text class="t" x="40" y="146">frame</text>
      <rect class="glass" x="60" y="62" width="30" height="16" rx="8" />
      <g class="strips" class:faint={d.contact === 'flickering'}>
        <line x1="62" y1="68" x2={d.contact === 'closed' ? 77 : 74} y2="68" />
        <line x1="88" y1={d.contact === 'closed' ? 68 : 72} x2="75" y2={d.contact === 'closed' ? 68 : 72} />
      </g>
      <line class="gap" x1="90" y1="70" x2={magnetX} y2="70" />
      <rect class="door" x={magnetX} y="15" width="30" height="120" />
      <rect class="magnet" x={magnetX} y="60" width="10" height="20" />
      <text class="t" x={magnetX + 15} y="146">door</text>
      <path class="wire" d={wireCut ? 'M40 20 L 200 5 M 230 5 L 330 20' : 'M40 20 L 200 5 L 330 20'} />
      <rect class="pin" x="320" y="20" width="115" height="30" rx="4" />
      <text class="t strong" x="377" y="39">GPIO 10: {d.pin}</text>
    </svg>
  </figure>

  <div class="status" class:warn aria-live="polite">
    <h3>{heading}</h3>
    <p>{d.message}</p>
    <p class="muted">Gap {d.gapMm} mm · switch {d.contact} · pin {d.pin}</p>
  </div>

  <h4>Try it on a board</h4>
  <ul>
    <li>One leg to GPIO 10</li>
    <li>The other leg to GND (either way round)</li>
    <li>No resistor: INPUT_PULLUP is the pull-up</li>
  </ul>
  <pre><code>{REED_SKETCH}</code></pre>
  <p class="muted">
    One opening can print twice, because the strips bounce; <a href="/guides/sensors-debounce-button">the debouncing guide in this set</a> fixes that.
  </p>
  <p>
    Upload it and open the serial monitor at 115200 baud: it works the same on Mac, Windows and Linux. See
    <a href="/guides/platformio-first-project">your first PlatformIO project</a> and <a href="/guides/esp32-c3-serial-output">serial output</a>.
  </p>

  <p class="muted">Simulated: this switch and magnet reach 12 mm. Check the reach printed for yours.</p>
  <p class="see-also">
    See also: <a href="/guides/sensors-pull-up-resistors">Pull-up and pull-down resistors</a> ·
    <a href="/guides/homelab-sensors-at-home">Door sensors you can buy, and where to put them</a> ·
    <a href="/guides/esp32-c3-boot-pins">Pins read at reset</a>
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
  .frame,
  .door {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
  }
  .glass {
    fill: none;
    stroke: var(--text-faint);
  }
  .strips line {
    stroke: var(--text);
    stroke-width: 2;
  }
  .strips.faint line {
    stroke: var(--warning);
    stroke-dasharray: 2 2;
  }
  .gap {
    stroke: var(--text-faint);
    stroke-dasharray: 4 4;
  }
  .magnet {
    fill: var(--danger);
  }
  .wire {
    fill: none;
    stroke: var(--accent);
    stroke-width: 1.5;
  }
  .pin {
    fill: var(--bg-panel);
    stroke: var(--accent);
  }
  .status.warn {
    border-color: var(--warning);
  }
</style>
