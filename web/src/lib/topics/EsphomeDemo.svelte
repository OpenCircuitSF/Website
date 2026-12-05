<script lang="ts">
  // ESPHome to Home Assistant: pick a sensor and see the YAML that describes
  // it and the entity Home Assistant makes from it; flip inverted or change
  // the I²C address to see the two mistakes that bite first.
  // Fully static: nothing moves or blinks. Logic in sensorsEsphome.ts (#0775).
  import {
    ESPHOME_SENSORS,
    binaryState,
    binaryVerdict,
    entitiesFor,
    entityState,
    fullYaml,
    hex,
    i2cResult,
    type EsphomeSensorId,
  } from './sensorsEsphome';

  let sensorId = $state<EsphomeSensorId>('reed');
  let active = $state(false);
  let inverted = $state(false);
  let jumperBridged = $state(false);
  let yamlAddress = $state<number | null>(null);

  const s = $derived(ESPHOME_SENSORS.find((x) => x.id === sensorId)!);
  const yaml = $derived(fullYaml(sensorId, { inverted, yamlAddress }));
  const st = $derived({ active, inverted, jumperBridged, yamlAddress });
  const entities = $derived(entitiesFor(sensorId).map((e) => ({ ...e, state: entityState(sensorId, st) })));
  const result = $derived(s.kind === 'gpio' ? binaryVerdict(s.id, inverted) : i2cResult(s.id, jumperBridged, yamlAddress));
  const level = $derived(s.kind === 'gpio' ? binaryState(s.id, active, inverted).level : null);
  const svgLabel = $derived(`Home Assistant shows ${entities.map((e) => `${e.name}: ${e.state}`).join(', ')}.`);

  function pick(id: EsphomeSensorId) {
    const next = ESPHOME_SENSORS.find((x) => x.id === id)!;
    sensorId = id;
    active = false;
    if (next.kind === 'gpio') inverted = next.correctInverted;
    else yamlAddress = next.addresses[0];
  }
</script>

<div class="eh">
  <fieldset>
    <legend>Sensor</legend>
    {#each ESPHOME_SENSORS as x (x.id)}
      <label><input type="radio" name="eh-sensor" checked={sensorId === x.id} onchange={() => pick(x.id)} /> {x.label}</label>
    {/each}
  </fieldset>

  {#if s.kind === 'gpio'}
    <div class="group">
      <button type="button" class:on={active} onclick={() => (active = !active)}>{active ? s.undo : s.action}</button>
      <label><input type="checkbox" bind:checked={inverted} /> inverted: true</label>
    </div>
  {:else}
    <label class="check"><input type="checkbox" bind:checked={jumperBridged} /> {s.jumper} bridged</label>
    <fieldset>
      <legend>address: in the YAML</legend>
      {#each s.addresses as a (a)}
        <label><input type="radio" name="eh-address" checked={yamlAddress === a} onchange={() => (yamlAddress = a)} /> {hex(a)}</label>
      {/each}
      <label><input type="radio" name="eh-address" checked={yamlAddress === null} onchange={() => (yamlAddress = null)} /> Leave it out</label>
    </fieldset>
  {/if}

  <p class="muted">Wiring it: <a href="/guides/{s.guide.slug}">{s.guide.title}</a></p>

  <h4>desk-sensor.yaml</h4>
  <pre class="code">{yaml}</pre>
  {#if level}<p>GPIO 4 reads {level}</p>{/if}

  <figure>
    <svg viewBox="0 0 440 150" role="img" aria-label={svgLabel}>
      <rect class="node" x="5" y="45" width="100" height="60" rx="5" />
      <text class="t" x="55" y="70">SuperMini</text>
      <text class="t" x="55" y="88">desk-sensor</text>
      <path class="arc" d="M 120 60 Q 132 75 120 90" />
      <path class="arc" d="M 132 52 Q 150 75 132 98" />
      <path class="arc" d="M 144 44 Q 168 75 144 106" />
      <rect class="card" x="190" y="15" width="245" height="120" rx="12" />
      <text class="t left strong" x="205" y="38">Home Assistant</text>
      {#each entities as e, i (e.entityId)}
        <text class="t left" x="205" y={62 + i * 22}>{e.name}</text>
        <text class="t right" class:bad={e.state === 'Unknown'} x="425" y={62 + i * 22}>{e.state}</text>
      {/each}
    </svg>
  </figure>
  <ul class="entities">
    {#each entities as e (e.entityId)}
      <li><code>{e.entityId}: {e.state}</code></li>
    {/each}
  </ul>
  <p class="muted">The same entities show in the Home Assistant app on iPhone and Android.</p>

  <div class="status" class:bad={!result.ok} aria-live="polite">{result.text}</div>

  <p class="muted">Simulated: no board is flashed and no readings are shown. The YAML is the wizard’s, shortened, with your secrets kept in secrets.yaml.</p>
  <p class="see-also">
    See also: <a href="/guides/homelab-home-automation">Your homelab is the foundation for home automation</a> ·
    <a href="/guides/homelab-sensors-at-home">Sensors are your automations’ eyes: what to measure at home</a> ·
    <a href="/guides/esp32-ota-updates">Updating your ESP32 over WiFi</a>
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
  button.on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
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
  label.check {
    display: block;
    margin-bottom: var(--space-2);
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
  .node {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
  }
  .card {
    fill: var(--bg-panel);
    stroke: var(--accent);
    stroke-width: 1.5;
  }
  .arc {
    fill: none;
    stroke: var(--accent);
    stroke-width: 1.5;
  }
  .t {
    font-size: 11px;
    fill: var(--text-muted);
    text-anchor: middle;
  }
  .t.left {
    text-anchor: start;
  }
  .t.right {
    text-anchor: end;
    fill: var(--text);
  }
  .t.strong {
    fill: var(--text);
    font-weight: 600;
  }
  .t.bad {
    fill: var(--warning);
  }
  .entities {
    margin: 0 0 var(--space-2);
    font-size: var(--fs-sm);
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
