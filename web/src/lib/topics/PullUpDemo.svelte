<script lang="ts">
  // A button on GPIO 4 with no resistor, a pull-up or a pull-down: press it
  // and read the pin 20 times. Model in sensorsButtons.ts (#0777).
  import {
    BUTTON_TO,
    INTERNAL_PULL_KOHM,
    PULLS,
    PULLUP_SKETCH,
    pinModeLine,
    pressedCurrentMa,
    pullVerdict,
    readPin,
    type ButtonTo,
    type Pull,
  } from './sensorsButtons';

  let pull = $state<Pull>('none');
  let to = $state<ButtonTo>('gnd');
  let pressed = $state(false);
  let seed = $state(1);

  const reads = $derived(readPin(pull, to, pressed, seed));
  const verdict = $derived(pullVerdict(pull, to));
  // The sketch follows the wiring: a button to 3.3 V reads HIGH when pressed.
  const sketch = $derived(
    to === 'gnd'
      ? PULLUP_SKETCH.replace('pinMode(BUTTON, INPUT_PULLUP);', pinModeLine(pull).replace('4', 'BUTTON'))
      : PULLUP_SKETCH.replace('pinMode(BUTTON, INPUT_PULLUP);', pinModeLine(pull).replace('4', 'BUTTON'))
          .replace('from GPIO 4 to GND', 'from GPIO 4 to 3.3 V')
          .replace('digitalRead(BUTTON) == LOW', 'digitalRead(BUTTON) == HIGH'),
  );
  const btnY = $derived(to === 'gnd' ? 110 : 10);
</script>

<div class="pullup">
  <fieldset>
    <legend>Resistor</legend>
    {#each PULLS as p (p.id)}
      <label><input type="radio" name="pull" value={p.id} bind:group={pull} /> {p.label}</label>
    {/each}
  </fieldset>
  <fieldset>
    <legend>Button wired to</legend>
    {#each BUTTON_TO as b (b.id)}
      <label><input type="radio" name="to" value={b.id} bind:group={to} /> {b.label}</label>
    {/each}
  </fieldset>
  <div class="buttons">
    <button type="button" aria-pressed={pressed} onclick={() => (pressed = !pressed)}>{pressed ? 'Release the button' : 'Press the button'}</button>
    <button type="button" onclick={() => (seed += 1)}>Read 20 times</button>
  </div>

  <svg viewBox="0 0 240 120" role="img" aria-label="GPIO 4 with {PULLS.find((p) => p.id === pull)?.label}, button {pressed ? 'pressed' : 'released'}: {verdict.text}">
    <line x1="10" y1="10" x2="230" y2="10" class="rail" />
    <text x="12" y="24" class="lab">3.3 V</text>
    <line x1="10" y1="110" x2="230" y2="110" class="rail" />
    <text x="12" y="104" class="lab">GND</text>
    <circle cx="120" cy="60" r="6" class="pin" />
    <text x="60" y="64" class="lab">GPIO 4</text>
    {#if pull !== 'none'}
      <line x1="120" y1={pull === 'up' ? 10 : 110} x2="120" y2={pull === 'up' ? 30 : 90} class="wire" />
      <rect x="114" y={pull === 'up' ? 30 : 70} width="12" height="20" class="res" />
      <line x1="120" y1={pull === 'up' ? 50 : 66} x2="120" y2={pull === 'up' ? 54 : 70} class="wire" />
    {/if}
    <line x1="126" y1="60" x2="180" y2="60" class="wire" />
    <line x1="180" y1="60" x2={pressed ? 180 : 192} y2={pressed ? btnY : (60 + btnY) / 2} class="wire" />
    <line x1="180" y1={btnY} x2="180" y2={(60 + btnY) / 2 + (to === 'gnd' ? 8 : -8)} class="wire" />
    <text x="196" y="64" class="lab">button</text>
  </svg>

  <ol class="reads" aria-label="20 reads of GPIO 4">
    {#each reads as r, i (i)}<li class={r}>{r === 'HIGH' ? 'H' : 'L'}</li>{/each}
  </ol>

  <p class="verdict" class:bad={!verdict.ok} aria-live="polite">{verdict.text}</p>
  {#if pull === 'up'}
    <p class="note">Pressed, the internal pull-up lets {pressedCurrentMa(INTERNAL_PULL_KOHM).toFixed(2)} mA flow.</p>
  {/if}

  <pre class="code">{pinModeLine(pull)}</pre>
  <pre class="code">{sketch}</pre>

  <p class="see-also">
    See also: <a href="/guides/esp32-c3-boot-pins">The pins that can stop your ESP32-C3 from booting</a> ·
    <a href="/guides/esp32-c3-boot-reset-buttons">The BOOT and RESET buttons on the ESP32-C3</a> ·
    <a href="/guides/sensors-debounce-button">One press, not five: debouncing a button</a>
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
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin: 0 0 var(--space-2);
  }
  svg {
    width: 100%;
    max-width: 360px;
    display: block;
    margin: 0 0 var(--space-2);
  }
  .rail,
  .wire {
    stroke: var(--text);
    stroke-width: 2;
  }
  .res {
    fill: var(--bg-panel);
    stroke: var(--accent);
    stroke-width: 2;
  }
  .pin {
    fill: var(--accent);
  }
  .lab {
    font-family: var(--font-mono);
    font-size: 10px;
    fill: var(--text-muted);
  }
  .reads {
    display: flex;
    flex-wrap: wrap;
    gap: 2px;
    margin: 0 0 var(--space-2);
    padding: 0;
    list-style: none;
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
  }
  .reads li {
    width: 1.6em;
    text-align: center;
    border: var(--border-w) solid var(--border);
    border-radius: 3px;
  }
  .reads li.HIGH {
    background: var(--accent);
    color: var(--bg-page);
  }
  .verdict {
    font-weight: 600;
  }
  .verdict.bad {
    color: var(--warning);
  }
  .note {
    font-size: var(--fs-sm);
    color: var(--text-muted);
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
