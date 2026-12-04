<script lang="ts">
  // Homelab home automation guide (#0760): build a trigger, condition and
  // action, then step through a simulated evening. Logic in homelabCare.ts.
  import { ACTIONS, CONDITIONS, EVENING, TRIGGERS, runEvening, type Action, type Condition, type Trigger } from './homelabCare';

  let trigger = $state<Trigger>('sunset');
  let condition = $state<Condition>('none');
  let action = $state<Action>('light');
  let index = $state(-1);

  const run = $derived(runEvening(trigger, condition, action));
  const tPhrase = $derived(TRIGGERS.find((t) => t.id === trigger)!.phrase);
  const cPhrase = $derived(CONDITIONS.find((c) => c.id === condition)!.phrase);
  const aPhrase = $derived(ACTIONS.find((a) => a.id === action)!.phrase);
  const sentence = $derived(`When ${tPhrase}${cPhrase ? `, only if ${cPhrase}` : ''}, ${aPhrase}.`);
  const current = $derived(index >= 0 ? run.steps[index] : null);
  const heading = $derived(current === null ? 'Before the evening' : current.note || `${current.event.time} ${current.event.label}`);

  const START = 17 * 60;
  const END = 23 * 60;
  const x = (m: number) => 30 + ((m - START) / (END - START)) * 500;
  const svgLabel = $derived(`${sentence} ${run.summary}`);
</script>

<div class="ha">
  <p class="lead">Your homelab runs this; Home Assistant is the program.</p>

  <p class="group">When</p>
  <div class="opts" role="radiogroup" aria-label="When">
    {#each TRIGGERS as t (t.id)}
      <button type="button" role="radio" aria-checked={trigger === t.id} class:on={trigger === t.id} onclick={() => (trigger = t.id)}>{t.label}</button>
    {/each}
  </div>
  <p class="group">Only if</p>
  <div class="opts" role="radiogroup" aria-label="Only if">
    {#each CONDITIONS as c (c.id)}
      <button type="button" role="radio" aria-checked={condition === c.id} class:on={condition === c.id} onclick={() => (condition = c.id)}
        >{c.label}</button
      >
    {/each}
  </div>
  <p class="group">Then</p>
  <div class="opts" role="radiogroup" aria-label="Then">
    {#each ACTIONS as a (a.id)}
      <button type="button" role="radio" aria-checked={action === a.id} class:on={action === a.id} onclick={() => (action = a.id)}>{a.label}</button>
    {/each}
  </div>

  <p class="card">{sentence}</p>

  <div class="step">
    <button type="button" disabled={index <= -1} onclick={() => (index -= 1)}>Previous event</button>
    <span>{current === null ? 'Before the evening' : `${index + 1} of ${EVENING.length}: ${current.event.time}`}</span>
    <button type="button" disabled={index >= EVENING.length - 1} onclick={() => (index += 1)}>Next event</button>
  </div>

  <svg viewBox="0 0 560 120" role="img" aria-label={svgLabel}>
    <line x1="30" y1="60" x2="530" y2="60" class="axis" />
    {#each [17, 18, 19, 20, 21, 22, 23] as h (h)}
      <text x={x(h * 60)} y="100" class="txt faint">{h}:00</text>
    {/each}
    {#each run.steps as s, i (s.event.time)}
      {@const cx = x(s.event.minutes)}
      {@const past = i <= index}
      <circle {cx} cy="60" r="7" class="dot" class:past class:fired={past && s.fired} class:muted={!s.matches} />
      {#if past && s.matches && !s.fired}
        <path d="M{cx - 6} 48 l12 -12 M{cx + 6} 48 l-12 -12" class="cross" />
      {/if}
    {/each}
    {#if current}
      <line x1={x(current.event.minutes)} y1="20" x2={x(current.event.minutes)} y2="84" class="now" />
    {/if}
  </svg>

  <div class="result" aria-live="polite">
    <h3>{heading}</h3>
    {#if current && current.note}<p>{current.event.time} {current.event.label}</p>{/if}
    <p>Whole evening: {run.summary}</p>
  </div>

  <p class="note">A simulated evening; Home Assistant’s editor calls these triggers, conditions and actions.</p>

  <p class="see-also">Get ready to automate:</p>
  <ul class="see-also">
    <li><a href="/guides/homelab-local-first-devices">Devices that work without the cloud</a></li>
    <li><a href="/guides/homelab-sensors-at-home">Sensors around the house</a></li>
    <li><a href="/guides/homelab-history-to-automations">Use your history to decide what to automate</a></li>
  </ul>
  <p class="see-also">Run it well:</p>
  <ul class="see-also">
    <li><a href="/guides/homelab-backups">Back up every computer in the house</a></li>
    <li><a href="/guides/tailscale-homelab">Reach it from anywhere with Tailscale</a></li>
    <li><a href="/guides/homelab-grafana-health">Watch every device’s health</a></li>
  </ul>
</div>

<style>
  .lead {
    margin: 0 0 var(--space-3);
  }
  .group {
    margin: 0 0 var(--space-1);
    font-weight: 600;
  }
  .opts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-bottom: var(--space-3);
  }
  button {
    font: inherit;
    font-size: var(--fs-sm);
    padding: 6px 12px;
    border-radius: 6px;
    border: var(--border-w) solid var(--border-strong);
    background: var(--bg-panel);
    color: var(--text);
    cursor: pointer;
  }
  button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  button[role='radio'].on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
  }
  .card {
    padding: var(--space-3);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    background: var(--bg-panel);
    font-family: var(--font-mono);
    font-size: var(--fs-sm);
  }
  .step {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    margin: var(--space-3) 0;
  }
  svg {
    display: block;
    width: 100%;
    max-width: 560px;
    margin: 0 auto var(--space-3);
  }
  .axis {
    stroke: var(--border-strong);
    stroke-width: 1.5;
  }
  .dot {
    fill: var(--bg-panel);
    stroke: var(--text-muted);
    stroke-width: 2;
  }
  .dot.muted {
    stroke: var(--text-faint);
  }
  .dot.past {
    fill: var(--text-faint);
  }
  .dot.fired {
    fill: var(--accent);
    stroke: var(--accent);
  }
  .cross {
    stroke: var(--danger);
    stroke-width: 3;
  }
  .now {
    stroke: var(--text);
    stroke-dasharray: 4 3;
  }
  .txt {
    fill: var(--text);
    font: 11px var(--font-mono);
    text-anchor: middle;
  }
  .txt.faint {
    fill: var(--text-faint);
  }
  .result {
    padding: var(--space-4);
    border: 2px solid var(--accent);
    border-radius: 6px;
    background: var(--bg-panel);
  }
  h3 {
    margin: 0 0 var(--space-1);
  }
  .result p {
    margin: 0 0 var(--space-2);
  }
  .note,
  .see-also {
    margin: var(--space-2) 0 0;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
</style>
