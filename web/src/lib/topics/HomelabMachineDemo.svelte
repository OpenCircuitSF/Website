<script lang="ts">
  // Pick a machine and the jobs; see the fit and what it costs to leave on.
  // Fully static: nothing here moves or blinks. Logic in homelabBasics.ts (#0765).
  import { JOBS, MACHINES, machinePlan, monthlyCost, money, parsePrice, type JobId, type MachineId } from './homelabBasics';

  let machine = $state<MachineId>('pi');
  let picked = $state<Record<JobId, boolean>>({
    files: true,
    media: false,
    transcode: false,
    photos: false,
    backups: false,
    house: true,
    health: false,
  });
  let priceRaw = $state('0.40');

  const price = $derived(parsePrice(priceRaw));
  const jobs = $derived(JOBS.filter((j) => picked[j.id]).map((j) => j.id));
  const plan = $derived(machinePlan(machine, jobs, price));
  const mc = $derived(MACHINES.find((m) => m.id === machine) ?? MACHINES[0]);
  const costs = $derived(MACHINES.map((m) => ({ m, cost: monthlyCost(m.idleW, price) })));
  const maxCost = $derived(Math.max(...costs.map((c) => c.cost)));
  const over = $derived(plan.load > plan.capacity);
  const gaugeMax = $derived(Math.max(plan.capacity, plan.load, 1));
  const kwh = (n: number) => (Math.round(n * 100) / 100).toString();
</script>

<div class="hm">
  <div class="group" role="radiogroup" aria-label="Machine">
    {#each MACHINES as m (m.id)}
      <button type="button" role="radio" aria-checked={machine === m.id} class:on={machine === m.id} onclick={() => (machine = m.id)}>{m.label}</button>
    {/each}
  </div>

  <fieldset>
    <legend>Jobs</legend>
    {#each JOBS as j (j.id)}
      <label class="check"><input type="checkbox" bind:checked={picked[j.id]} /> {j.label}</label>
    {/each}
  </fieldset>

  <label class="price">
    Electricity price ($ per kWh)
    <input type="number" min="0.01" max="2" step="0.01" bind:value={priceRaw} />
  </label>

  <figure>
    <svg
      viewBox="0 0 400 170"
      role="img"
      aria-label="{mc.label}: about {money(plan.costMonth)} a month at idle; load {plan.load} of {plan.capacity}. {plan.title}."
    >
      {#each costs as c, i (c.m.id)}
        <text class="t" x="4" y={20 + i * 26}>{c.m.label}</text>
        <rect class="bar" class:sel={c.m.id === machine} x="150" y={9 + i * 26} width={Math.max(2, (c.cost / maxCost) * 190)} height="14" />
        <text class="t" x={156 + (c.cost / maxCost) * 190} y={20 + i * 26}>{money(c.cost)}</text>
      {/each}
      <text class="t" x="4" y="134">Load {plan.load} of {plan.capacity}{over ? ' (over)' : ''}</text>
      <rect class="gauge-bg" x="150" y="124" width="190" height="14" />
      <rect class="gauge" class:over x="150" y="124" width={(Math.min(plan.load, gaugeMax) / gaugeMax) * 190} height="14" />
      <line class="cap" x1={150 + (plan.capacity / gaugeMax) * 190} y1="118" x2={150 + (plan.capacity / gaugeMax) * 190} y2="144" />
      <text class="t" x="150" y="160">monthly idle cost at {money(price)} per kWh</text>
    </svg>
  </figure>

  <div class="status {plan.tone}" aria-live="polite">
    <h3>{plan.title}</h3>
    <p>About {plan.idleW} W at idle: {kwh(plan.kWhMonth)} kWh, {money(plan.costMonth)} a month, {money(plan.costYear)} a year.</p>
    <p>{mc.good}</p>
    <p>{mc.watch}</p>
    {#if plan.notes.length}
      <ul>
        {#each plan.notes as n (n)}<li>{n}</li>{/each}
      </ul>
    {/if}
    <p class="lbl"><em>Illustrative figures: real idle draw depends on the model, its drives and its settings. A plug-in power meter tells you yours.</em></p>
  </div>

  <p class="see-also">
    {#if machine === 'pi'}<a href="/guides/pi-models-compared">Which Raspberry Pi to buy</a>,{/if}
    <a href="/guides/homelab-always-on-server">Set it up as an always-on server</a>
  </p>
</div>

<style>
  .group {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-bottom: var(--space-3);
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
  fieldset {
    border: var(--border-w) solid var(--border);
    margin: 0 0 var(--space-3);
  }
  .check {
    display: block;
    font-size: var(--fs-base);
  }
  .price {
    display: flex;
    gap: var(--space-2);
    align-items: center;
    margin-bottom: var(--space-3);
  }
  .price input {
    width: 6em;
    font: inherit;
  }
  figure {
    margin: 0 0 var(--space-2);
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
  }
  .bar {
    fill: var(--border-strong);
  }
  .bar.sel {
    fill: var(--accent);
  }
  .gauge-bg {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
  }
  .gauge {
    fill: var(--accent);
  }
  .gauge.over {
    fill: var(--warning);
  }
  .cap {
    stroke: var(--text);
    stroke-width: 2;
  }
  .status h3 {
    margin: var(--space-3) 0 var(--space-1);
    font-size: var(--fs-lg);
  }
  .status p {
    margin: 0 0 var(--space-1);
    font-size: var(--fs-md);
  }
  .status.good h3 {
    color: var(--accent);
  }
  .status.meh h3 {
    color: var(--warning);
  }
  .status.bad h3 {
    color: var(--danger);
  }
  .lbl {
    color: var(--text-muted);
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
