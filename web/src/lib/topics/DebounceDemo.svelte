<script lang="ts">
  // A bouncy button press drawn as a waveform, counted by a plain counter
  // and a debounced one. Model in sensorsButtons.ts (#0773).
  import {
    BUTTONS,
    DEFAULT_DEBOUNCE_MS,
    END_MS,
    SCENARIOS,
    countDebounced,
    countNaive,
    debounceSketch,
    debounceVerdict,
    scenarioEdges,
    waveformPoints,
    type Scenario,
  } from './sensorsButtons';

  let button = $state('new');
  let scenario = $state<Scenario>('single');
  let ms = $state(DEFAULT_DEBOUNCE_MS);

  const bounceMs = $derived(BUTTONS.find((b) => b.id === button)!.bounceMs);
  const presses = $derived(SCENARIOS.find((s) => s.id === scenario)!.presses);
  const edges = $derived(scenarioEdges(scenario, bounceMs));
  const naive = $derived(countNaive(edges));
  const counted = $derived(countDebounced(edges, ms));
  const verdict = $derived(debounceVerdict(counted, presses));
  const zoom = $derived<[number, number]>(bounceMs === 0 ? [9, 13] : [9, 10 + bounceMs + 2]);
  const plural = (n: number) => (n === 1 ? '1 press' : `${n} presses`);
</script>

<div class="debounce">
  <fieldset>
    <legend>Button</legend>
    {#each BUTTONS as b (b.id)}
      <label><input type="radio" name="button" value={b.id} bind:group={button} /> {b.label}</label>
    {/each}
  </fieldset>
  <fieldset>
    <legend>Press</legend>
    {#each SCENARIOS as s (s.id)}
      <label><input type="radio" name="scenario" value={s.id} bind:group={scenario} /> {s.label}</label>
    {/each}
  </fieldset>
  <label class="slider">
    <span>Debounce time: {ms} ms</span>
    <input type="range" min="0" max="100" step="1" bind:value={ms} />
  </label>

  <svg viewBox="0 0 300 110" role="img" aria-label="GPIO 4 over {END_MS} ms: plain counter {plural(naive)}, debounced {plural(counted)}">
    <text x="0" y="10" class="lab">whole {END_MS} ms</text>
    <g transform="translate(0,14)"><polyline points={waveformPoints(edges, 0, END_MS, 300, 30)} class="wave" /></g>
    <text x="0" y="64" class="lab">first press, {zoom[0]}–{zoom[1]} ms</text>
    <g transform="translate(0,68)"><polyline points={waveformPoints(edges, zoom[0], zoom[1], 300, 30)} class="wave" /></g>
  </svg>

  <p class="counts">Plain counter: {plural(naive)}<br />Debounced: {plural(counted)}</p>
  <p class="verdict" class:bad={!verdict.ok} aria-live="polite">{verdict.text}</p>

  <pre class="code">{debounceSketch(ms)}</pre>

  <p class="see-also">
    See also: <a href="/guides/sensors-pull-up-resistors">Why an unconnected pin reads random values</a> ·
    <a href="/guides/delay-vs-millis">Why delay() makes your project ignore you</a> ·
    <a href="/guides/capacitor-rc-charging">How a capacitor charges through a resistor</a>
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
  .slider {
    display: grid;
    gap: var(--space-1);
    margin: 0 0 var(--space-2);
  }
  input[type='range'] {
    accent-color: var(--accent);
  }
  svg {
    width: 100%;
    display: block;
    margin: 0 0 var(--space-2);
  }
  .wave {
    fill: none;
    stroke: var(--accent);
    stroke-width: 2;
  }
  .lab {
    font-family: var(--font-mono);
    font-size: 9px;
    fill: var(--text-muted);
  }
  .counts {
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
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
  .see-also {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .see-also a {
    color: var(--accent);
  }
</style>
