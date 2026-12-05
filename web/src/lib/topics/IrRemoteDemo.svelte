<script lang="ts">
  // IR receiver: press a simulated remote's buttons and see its flashes, the
  // receiver's OUT pin and what IRremote prints; change the receiver's
  // frequency and the distance until the code stops coming through.
  // Fully static: nothing moves or blinks. Logic in sensorsIr.ts (#0775).
  import {
    IR_LIB_DEPS,
    IR_SKETCH,
    RECEIVERS,
    REMOTES,
    durationUs,
    frameTimings,
    irVerdict,
    maxRangeM,
    nextLed,
    reception,
    receiverOut,
    remoteEdges,
    serialLines,
    tracePoints,
    type Remote,
    type RemoteButton,
  } from './sensorsIr';

  let remoteId = $state<Remote['id']>('kit');
  let receiverKHz = $state(38);
  let distance = $state(2);
  let held = $state(false);
  let last = $state<RemoteButton | null>(null);
  let lines = $state<string[]>([]);
  let ledOn = $state(false);

  const remote = $derived(REMOTES.find((r) => r.id === remoteId)!);
  const r = $derived(reception(remote.carrierKHz, receiverKHz, distance));
  const verdict = $derived(irVerdict(remote, last, receiverKHz, distance));
  const timings = $derived(last ? frameTimings(remote, last) : []);
  const total = $derived(durationUs(timings));
  const ledTrace = $derived(last ? tracePoints(remoteEdges(timings), 'LOW', total, 400, 30) : '0,30 400,30');
  const outTrace = $derived(last ? tracePoints(receiverOut(timings, r), 'HIGH', total, 400, 30) : '0,0 400,0');

  function pickRemote(id: Remote['id']) {
    remoteId = id;
    last = null;
  }

  function press(b: RemoteButton) {
    const rec = reception(remote.carrierKHz, receiverKHz, distance);
    lines = [...lines, ...serialLines(remote, b, rec, held, frameTimings(remote, b))].slice(-8);
    ledOn = nextLed(ledOn, remote, b, rec);
    last = b;
  }
</script>

<div class="ir">
  <fieldset>
    <legend>Remote</legend>
    {#each REMOTES as rm (rm.id)}
      <label><input type="radio" name="ir-remote" checked={remoteId === rm.id} onchange={() => pickRemote(rm.id)} /> {rm.label}</label>
    {/each}
  </fieldset>

  <div class="group" role="group" aria-label="Buttons">
    {#each remote.buttons as b (b.id)}
      <button type="button" onclick={() => press(b)}>{b.label}</button>
    {/each}
    <label class="check"><input type="checkbox" bind:checked={held} /> Hold the button</label>
  </div>

  <fieldset>
    <legend>Receiver</legend>
    {#each RECEIVERS as rc (rc.khz)}
      <label><input type="radio" name="ir-receiver" checked={receiverKHz === rc.khz} onchange={() => (receiverKHz = rc.khz)} /> {rc.label}</label>
    {/each}
  </fieldset>

  <label class="range">Distance: {distance} m <input type="range" min="1" max="12" step="0.5" bind:value={distance} /></label>

  <figure>
    <svg viewBox="0 0 560 190" role="img" aria-label={verdict.text}>
      <text class="t left" x="0" y="14">Remote’s LED</text>
      <polyline class="trace led" transform="translate(150 6)" points={ledTrace} />
      <text class="t left" x="0" y="58">Receiver OUT (GPIO 4)</text>
      <polyline class="trace out" transform="translate(150 50)" points={outTrace} />
      <rect class="node" x="40" y="110" width="90" height="60" rx="5" />
      <text class="t" x="85" y="132">receiver</text>
      <text class="t" x="85" y="150">OUT GND VCC</text>
      <line class="wire" x1="130" y1="125" x2="300" y2="125" />
      <text class="t" x="215" y="120">OUT to GPIO 4</text>
      <line class="wire" x1="130" y1="140" x2="300" y2="140" />
      <text class="t" x="215" y="152">GND to GND</text>
      <line class="wire" x1="130" y1="160" x2="300" y2="160" />
      <text class="t" x="215" y="172">VCC to 3V3</text>
      <rect class="node" x="300" y="105" width="110" height="70" rx="5" />
      <text class="t" x="355" y="128">SuperMini</text>
      <circle class="led-dot" class:lit={ledOn} cx="355" cy="152" r="7" />
      <text class="t" x="380" y="156">8</text>
    </svg>
  </figure>

  <h4>Serial Monitor</h4>
  <pre class="code monitor">{lines.length ? lines.join('\n') : '(nothing yet)'}</pre>
  <button type="button" onclick={() => (lines = [])}>Clear the monitor</button>
  <p>LED on GPIO 8: {ledOn ? 'on' : 'off'}</p>
  <p class="muted">The remote flashes at {remote.carrierKHz} kHz; this receiver hears it up to about {maxRangeM(remote.carrierKHz, receiverKHz)} m.</p>

  <div class="status" class:bad={!verdict.ok} aria-live="polite">{verdict.text}</div>

  <h4>platformio.ini</h4>
  <pre class="code">{IR_LIB_DEPS}</pre>
  <h4>src/main.cpp</h4>
  <pre class="code">{IR_SKETCH}</pre>

  <p class="muted">The remotes, ranges and codes are simulated; the printed lines are shaped like IRremote 4’s short output.</p>
  <p class="see-also">
    See also: <a href="/guides/esp32-c3-serial-output">Where did my Serial output go?</a> ·
    <a href="/guides/esp32-c3-reserved-pins">Which ESP32-C3 pins are safe to use?</a> ·
    <a href="/guides/platformio-first-project">Your first PlatformIO project for the ESP32-C3</a>
  </p>
</div>

<style>
  .group {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    margin-bottom: var(--space-2);
  }
  button {
    font: inherit;
    font-size: var(--fs-base);
    padding: 4px 12px;
    border-radius: 6px;
    border: var(--border-w) solid var(--border-strong);
    background: var(--bg-panel);
    color: var(--text);
    cursor: pointer;
  }
  fieldset {
    margin: 0 0 var(--space-2);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-3);
  }
  label {
    font-size: var(--fs-sm);
  }
  .range {
    display: grid;
    gap: 2px;
  }
  .muted {
    margin: 0 0 var(--space-2);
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
  .trace {
    fill: none;
    stroke-width: 1.5;
  }
  .trace.led {
    stroke: var(--warning);
  }
  .trace.out {
    stroke: var(--accent);
  }
  .node {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
  }
  .wire {
    stroke: var(--border-strong);
    stroke-width: 1.5;
  }
  .led-dot {
    fill: var(--bg-panel);
    stroke: var(--text-faint);
  }
  .led-dot.lit {
    fill: #3b82f6;
    stroke: #3b82f6;
  }
  .t {
    font-size: 10px;
    fill: var(--text-muted);
    text-anchor: middle;
  }
  .t.left {
    text-anchor: start;
  }
  .status {
    margin: var(--space-2) 0;
    padding: var(--space-3);
    border: 2px solid var(--accent);
    border-radius: 6px;
    background: var(--bg-panel);
  }
  .status.bad {
    border-color: var(--warning);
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
