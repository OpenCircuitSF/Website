<script lang="ts">
  // History to automations: spot a pattern in a week, then combine data points and step through a day.
  // Fully static: nothing here moves or blinks. Logic in homelabAutomate.ts (#0762).
  import { formatTemp } from '../temperature';
  import { tempUnit } from '../tempUnit.svelte';
  import {
    DAY,
    DAY_CONDITIONS,
    DAY_NAMES,
    HOURS,
    SERIES,
    SUNSET_MIN,
    clock,
    duration,
    falseTriggersWithout,
    isPatternHour,
    runDay,
    seriesStory,
    weekSeries,
    type CondId,
    type SeriesId,
  } from './homelabAutomate';

  // Part 1: a week of readings.
  let series = $state<SeriesId>('washer');
  const meta = $derived(SERIES.find((s) => s.id === series)!);
  const values = $derived(weekSeries(series));
  const story = $derived(seriesStory(series, tempUnit.value));
  const cx = (i: number) => 30 + (i / (HOURS - 1)) * 380;
  const cy = (v: number) => 130 - (Math.min(v, meta.max) / meta.max) * 110;
  const points = $derived(values.map((v, i) => `${cx(i).toFixed(1)},${cy(v).toFixed(1)}`).join(' '));
  const pattern = $derived(values.map((v, i) => ({ i, v })).filter((p) => isPatternHour(series, p.i)));
  const maxLabel = $derived(meta.unit === 'temp' ? formatTemp(meta.max, tempUnit.value) : `${meta.max} ${meta.unit === 'W' ? 'W' : 'motions'}`);

  // Part 2: put data points together.
  let on = $state<Record<CondId, boolean>>({ arrive: true, away30: true, dark: true });
  let index = $state(-1);
  const run = $derived(runDay(on));
  const current = $derived(index >= 0 ? run.steps[index] : null);
  const heading = $derived(current === null ? 'Start of the day: you’re at home' : current.note);
  const facts = $derived(current?.facts ?? null);
  const factsLine = $derived(
    facts === null
      ? 'Home: yes · Sun: up'
      : `Home: ${facts.home ? 'yes' : 'no'}${facts.awayMin !== null && facts.leftAt !== null ? ` · Left at ${clock(facts.leftAt)}, away ${duration(facts.awayMin)}` : ''} · Sun: ${facts.dark ? 'set' : 'up'}`,
  );
  const wrongTimes = (n: number) => `${n} wrong ${n === 1 ? 'time' : 'times'}`;
  const without = $derived(
    `Drop any one condition and the lights come on at a wrong moment: without arriving, ${wrongTimes(falseTriggersWithout('arrive'))}; without the 30 minutes, ${wrongTimes(falseTriggersWithout('away30'))}; without sunset, ${wrongTimes(falseTriggersWithout('dark'))}.`,
  );

  const T0 = 6 * 60;
  const T1 = 24 * 60;
  const tx = (m: number) => 20 + ((m - T0) / (T1 - T0)) * 390;
  // Home/away spans from the start of the day: [from, to, home].
  const spans = $derived.by(() => {
    const out: { from: number; to: number; home: boolean }[] = [];
    let from = T0;
    let home = true;
    for (const e of DAY) {
      if (e.kind === 'sunset') continue;
      out.push({ from, to: e.minutes, home });
      from = e.minutes;
      home = e.kind === 'arrive';
    }
    out.push({ from, to: T1, home });
    return out;
  });
  const timelineLabel = $derived(
    `${run.sentence} ${run.steps.map((s) => `${clock(s.event.minutes)} ${s.event.label}: ${s.fired ? (s.falseTrigger ? 'lights on, unwanted' : 'lights on') : 'nothing'}`).join('; ')}. ${run.title}.`,
  );
</script>

<div class="hp">
  <section>
    <h4>1. Spot a pattern</h4>
    <div class="group" role="radiogroup" aria-label="Sensor">
      {#each SERIES as s (s.id)}
        <button type="button" role="radio" aria-checked={series === s.id} class:on={series === s.id} onclick={() => (series = s.id)}>{s.label}</button>
      {/each}
    </div>
    <svg viewBox="0 0 420 160" role="img" aria-label="{meta.label} over a simulated week. {story.pattern}">
      <text class="t" x="28" y="16" text-anchor="end">{maxLabel}</text>
      <line class="axis" x1="30" y1="130" x2="410" y2="130" />
      {#each DAY_NAMES as d, k (d)}
        <line class="sep" x1={cx(k * 24)} y1="20" x2={cx(k * 24)} y2="130" />
        <text class="t" x={cx(k * 24 + 12)} y="146" text-anchor="middle">{d}</text>
      {/each}
      <polyline class="line" {points} />
      {#each pattern as p (p.i)}
        <circle class="pat" cx={cx(p.i)} cy={cy(p.v)} r="3" />
      {/each}
    </svg>
    <div class="result" aria-live="polite">
      <h3>{story.pattern}</h3>
    </div>
    <p class="card">When {story.when}, and {story.andIf}, {story.then}.</p>
    <p class="note">A simulated week. Home Assistant keeps 10 days of history by default; Grafana can chart months.</p>
  </section>

  <section>
    <h4>2. Put data points together</h4>
    <fieldset>
      <legend>Conditions</legend>
      {#each DAY_CONDITIONS as c (c.id)}
        <label class="check"><input type="checkbox" bind:checked={on[c.id]} /> {c.label}</label>
      {/each}
    </fieldset>
    <p class="card">{run.sentence}</p>

    <div class="step">
      <button type="button" disabled={index <= -1} onclick={() => (index -= 1)}>Previous event</button>
      <span>{current === null ? 'Start of the day' : `${index + 1} of ${DAY.length}: ${clock(current.event.minutes)} ${current.event.label}`}</span>
      <button type="button" disabled={index >= DAY.length - 1} onclick={() => (index += 1)}>Next event</button>
    </div>
    <p class="facts">{factsLine}</p>

    <svg viewBox="0 0 420 120" role="img" aria-label={timelineLabel}>
      <rect class="night" x={tx(SUNSET_MIN)} y="10" width={tx(T1) - tx(SUNSET_MIN)} height="80" />
      <text class="t" x={tx(SUNSET_MIN) + 4} y="22">after sunset</text>
      {#each spans as s (s.from)}
        <rect class="bar" class:away={!s.home} x={tx(s.from)} y="70" width={Math.max(0, tx(s.to) - tx(s.from))} height="8" />
      {/each}
      <text class="t" x="20" y="66">home</text>
      <line class="axis" x1="20" y1="50" x2="410" y2="50" />
      {#each [6, 9, 12, 15, 18, 21, 24] as h (h)}
        <text class="t" x={tx(h * 60)} y="106" text-anchor="middle">{clock((h * 60) % 1440)}</text>
      {/each}
      {#each run.steps as s, i (s.event.minutes)}
        {@const x = tx(s.event.minutes)}
        <g class:later={i > index}>
          <circle class="ev" class:fired={s.fired && !s.falseTrigger} class:wrong={s.falseTrigger} cx={x} cy="50" r="5" />
          {#if s.falseTrigger}<text class="t bad" x={x} y="40" text-anchor="middle">✕</text>{/if}
        </g>
      {/each}
      {#if current}
        <line class="now" x1={tx(current.event.minutes)} y1="10" x2={tx(current.event.minutes)} y2="90" />
        <text class="t strong" x={tx(current.event.minutes)} y="8" text-anchor="middle">now</text>
      {/if}
    </svg>

    <div class="result {run.tone}" aria-live="polite">
      <h3>{heading}</h3>
      <p>Whole day: {run.title}</p>
    </div>
    <p>{without}</p>
    <p class="note">A simulated day. Your homelab wrote down when you left; that record is what makes the 30-minute condition possible.</p>
  </section>

  <p class="see-also">
    <a href="/guides/homelab-home-automation">Next: build your first automation</a>. See also:
    <a href="/guides/homelab-grafana-health">Keep months of readings in Grafana</a>,
    <a href="/guides/homelab-sensors-at-home">Add more sensors</a>. A Sensors set is coming next: building and placing sensors that collect more of these
    data points.
  </p>
</div>

<style>
  .group {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-bottom: var(--space-3);
  }
  button {
    font: inherit;
    font-size: var(--fs-sm);
    padding: 4px 12px;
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
  .group button {
    border-radius: 999px;
  }
  .group button.on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
  }
  fieldset {
    border: var(--border-w) solid var(--border);
    margin: 0 0 var(--space-3);
  }
  .check {
    display: block;
  }
  svg {
    display: block;
    width: 100%;
    max-width: 560px;
    height: auto;
    margin-bottom: var(--space-2);
  }
  .axis,
  .sep {
    stroke: var(--border-strong);
  }
  .sep {
    stroke-dasharray: 2 3;
  }
  .line {
    fill: none;
    stroke: var(--text);
    stroke-width: 1.2;
  }
  .pat {
    fill: var(--accent);
  }
  .night {
    fill: var(--bg-panel);
  }
  .bar {
    fill: var(--accent);
  }
  .bar.away {
    fill: none;
    stroke: var(--text-faint);
    stroke-dasharray: 3 2;
  }
  .ev {
    fill: none;
    stroke: var(--text-faint);
    stroke-width: 2;
  }
  .ev.fired {
    fill: var(--accent);
    stroke: var(--accent);
  }
  .ev.wrong {
    fill: var(--danger);
    stroke: var(--danger);
  }
  .later {
    opacity: 0.35;
  }
  .now {
    stroke: var(--text);
    stroke-dasharray: 4 3;
  }
  .t {
    font-size: 10px;
    fill: var(--text-faint);
  }
  .strong {
    fill: var(--text);
  }
  .t.bad {
    fill: var(--danger);
  }
  .card {
    padding: var(--space-3);
    border: var(--border-w) solid var(--border);
    border-radius: 6px;
    background: var(--bg-panel);
  }
  .step {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    margin: var(--space-3) 0 var(--space-1);
  }
  .facts {
    margin: 0 0 var(--space-2);
    font-size: var(--fs-sm);
  }
  .result h3 {
    margin: var(--space-2) 0 var(--space-1);
    font-size: var(--fs-lg);
  }
  .result p {
    margin: 0 0 var(--space-1);
  }
  .result.good p {
    color: var(--accent);
  }
  .result.bad p {
    color: var(--danger);
  }
  .note,
  .see-also {
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
  .see-also a {
    color: var(--accent);
  }
</style>
