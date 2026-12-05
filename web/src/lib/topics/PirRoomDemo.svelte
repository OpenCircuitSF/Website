<script lang="ts">
  // PIR motion: set the HC-SR501's knobs and jumper, send things through the
  // room, and see when the output goes high over two minutes. Fully static.
  // Logic in sensorsPir.ts (#0774).
  import { DURATION_S, HOLD_STEPS, PIR_SKETCH, SCENES, WARM_UP_S, holdLabel, pirVerdict, seen, simulatePir, type Jumper, type PirThing } from './sensorsPir';

  let rangeM = $state(5);
  let holdIdx = $state(0);
  let jumper = $state<Jumper>('H');
  let justPowered = $state(false);
  let on = $state<PirThing[]>(['person']);

  const r = $derived(simulatePir({ rangeM, holdS: HOLD_STEPS[holdIdx], jumper, justPowered }, on));
  const v = $derived(pirVerdict(r));
  const warn = $derived(r.pulses.some((p) => !p.wanted));

  const PX_M = 50;
  const SX = 20;
  const SY = 60;
  const tx = (t: number) => 20 + (t / DURATION_S) * 400;
  const ANGLE = Math.PI / 6;
  const fan = $derived.by(() => {
    const rad = rangeM * PX_M;
    const x = SX + rad * Math.cos(ANGLE);
    return `M${SX} ${SY} L${x} ${SY - rad * Math.sin(ANGLE)} A${rad} ${rad} 0 0 1 ${x} ${SY + rad * Math.sin(ANGLE)} Z`;
  });
  const THING_Y: Record<PirThing, number> = { person: 40, cat: 78, heater: 70, sun: 50 };
  const THING_SHORT: Record<PirThing, string> = { person: 'person', cat: 'cat', heater: 'heater', sun: 'sun' };

  function toggle(id: PirThing, checked: boolean) {
    on = checked ? [...on, id] : on.filter((x) => x !== id);
  }
</script>

<div class="pir">
  <fieldset>
    <legend>The HC-SR501’s knobs and jumper</legend>
    <label
      >Range (sensitivity knob): {rangeM} m <input type="range" min="3" max="7" step="0.5" aria-valuetext="{rangeM} meters" bind:value={rangeM} /></label
    >
    <label
      >Hold time (time knob): {holdLabel(HOLD_STEPS[holdIdx])}
      <input type="range" min="0" max="6" step="1" aria-valuetext={holdLabel(HOLD_STEPS[holdIdx])} bind:value={holdIdx} /></label
    >
    <div class="group" role="radiogroup" aria-label="Trigger jumper">
      <button type="button" role="radio" aria-checked={jumper === 'H'} class:on={jumper === 'H'} onclick={() => (jumper = 'H')}>H: repeat trigger</button>
      <button type="button" role="radio" aria-checked={jumper === 'L'} class:on={jumper === 'L'} onclick={() => (jumper = 'L')}>L: single trigger</button>
    </div>
    <label class="check"><input type="checkbox" bind:checked={justPowered} /> Just powered on (still warming up)</label>
  </fieldset>

  <fieldset>
    <legend>What happens in the room</legend>
    {#each SCENES as sc (sc.id)}
      <label class="check"
        ><input type="checkbox" checked={on.includes(sc.id)} onchange={(e) => toggle(sc.id, e.currentTarget.checked)} /> {sc.label}</label
      >
    {/each}
  </fieldset>

  <figure>
    <svg viewBox="0 0 440 170" role="img" aria-label="{v.title}. {v.detail}">
      <defs><clipPath id="pir-room-clip"><rect x="0" y="0" width="440" height="118" /></clipPath></defs>
      <path class="fan" d={fan} clip-path="url(#pir-room-clip)" />
      <line class="axis" x1="0" y1="118" x2="440" y2="118" />
      <circle class="dome" cx={SX} cy={SY} r="8" />
      {#each SCENES as sc (sc.id)}
        {#if on.includes(sc.id)}
          <circle class="thing" class:faint={!seen(sc, rangeM)} class:wanted={sc.wanted} cx={SX + sc.distanceM * PX_M} cy={THING_Y[sc.id]} r="6" />
          <text class="t" x={SX + sc.distanceM * PX_M} y={THING_Y[sc.id] - 10}>{THING_SHORT[sc.id]}</text>
        {/if}
      {/each}
      <line class="axis" x1="20" y1="150" x2="420" y2="150" />
      {#if justPowered}<rect class="warmup" x="20" y="125" width={tx(WARM_UP_S) - 20} height="25" />{/if}
      {#each r.pulses as p (p.start)}
        <rect class="pulse" class:bad={!p.wanted} x={tx(p.start)} y="130" width={Math.max(1, tx(p.end) - tx(p.start))} height="20" />
      {/each}
      {#each [...r.triggers, ...r.ignored] as tr (`${tr.t}-${tr.source}`)}
        <line class="tick" x1={tx(tr.t)} y1="150" x2={tx(tr.t)} y2="156" />
      {/each}
      <text class="t" x="20" y="167">0 s</text>
      <text class="t" x="420" y="167">120 s</text>
    </svg>
  </figure>

  <div class="status" class:warn aria-live="polite">
    <h3>{v.title}</h3>
    <p>{v.detail}</p>
    <ul>
      {#each r.pulses as p (p.start)}<li>High from {p.start} s to {p.end} s{p.wanted ? '' : ' (not a person)'}</li>{/each}
    </ul>
    {#if r.ignored.length}
      <p>
        {r.ignored.length}
        {r.ignored.length === 1 ? 'movement' : 'movements'} came while the output was already high or blocked, and changed nothing.
      </p>
    {/if}
  </div>

  <h4>Try it on a board</h4>
  <ul>
    <li>VCC to the SuperMini’s 5V pin</li>
    <li>OUT to GPIO 7</li>
    <li>GND to GND</li>
  </ul>
  <pre><code>{PIR_SKETCH}</code></pre>
  <p>
    Upload it and open the serial monitor at 115200 baud: it works the same on Mac, Windows and Linux. See
    <a href="/guides/platformio-first-project">your first PlatformIO project</a> and <a href="/guides/esp32-c3-serial-output">serial output</a>.
  </p>
  <p class="muted">
    To use it in Home Assistant, ESPHome can read the same pin as a motion sensor: see <a href="/guides/homelab-home-automation">Home Assistant</a>.
  </p>

  <p class="muted">
    Simulated. Real ranges, hold times and the pause after each trigger vary from module to module; the knobs’ ends are the HC-SR501’s published 3 to 7
    meters and 5 seconds to 5 minutes.
  </p>
  <p class="see-also">
    See also: <a href="/guides/sensors-level-shifting">5 V sensors on a 3.3 V board</a> ·
    <a href="/guides/esp32-c3-boot-pins">Pins read at reset</a> ·
    <a href="/guides/homelab-sensors-at-home">Where to put sensors at home</a>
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
  .fan {
    fill: var(--accent);
    fill-opacity: 0.12;
    stroke: var(--accent);
  }
  .dome {
    fill: var(--bg-panel);
    stroke: var(--text);
    stroke-width: 2;
  }
  .thing {
    fill: var(--warning);
  }
  .thing.wanted {
    fill: var(--accent);
  }
  .thing.faint {
    fill: var(--text-faint);
    opacity: 0.5;
  }
  .axis,
  .tick {
    stroke: var(--border-strong);
  }
  .warmup {
    fill: var(--text-faint);
    fill-opacity: 0.2;
  }
  .pulse {
    fill: var(--accent);
  }
  .pulse.bad {
    fill: var(--warning);
  }
  .status.warn {
    border-color: var(--warning);
  }
</style>
