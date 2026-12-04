<script lang="ts">
  // Homelab with Claude guide (#0760): pick a question and see the steps
  // Claude would take; reads run right away, changes wait for your yes.
  // Illustrative, not a recording. Logic in homelabWatch.ts.
  import { REQUESTS, runRequest, type Decision, type RequestId } from './homelabWatch';

  let request = $state<RequestId>('disk');
  let decisions = $state<Record<number, Decision>>({});

  const run = $derived(runRequest(request, decisions));
  const ssh = $derived(run.rows.filter((r) => r.step.via === 'SSH'));
  const ha = $derived(run.rows.filter((r) => r.step.via === 'Home Assistant'));

  function pick(id: RequestId) {
    request = id;
    decisions = {};
  }
  function decide(i: number, d: Decision) {
    decisions = { ...decisions, [i]: d };
  }

  type Path = 'ran' | 'waiting' | 'done' | 'skipped' | 'none';
  // The strongest state on a path: a waiting change shows first, then skipped.
  function pathState(rows: typeof run.rows): Path {
    if (rows.length === 0) return 'none';
    for (const s of ['waiting', 'skipped', 'done'] as const) if (rows.some((r) => r.status === s)) return s;
    return 'ran';
  }
  const sshState = $derived(pathState(ssh));
  const haState = $derived(pathState(ha));
  const svgLabel = $derived(`You ask, Claude reads over SSH and Home Assistant. ${run.summary}`);
</script>

<div class="ch">
  <p class="group">Ask Claude</p>
  <div class="opts" role="radiogroup" aria-label="Ask Claude">
    {#each REQUESTS as r (r.id)}
      <button type="button" role="radio" aria-checked={request === r.id} class:on={request === r.id} onclick={() => pick(r.id)}>{r.ask}</button>
    {/each}
  </div>

  <svg viewBox="0 0 560 120" role="img" aria-label={svgLabel}>
    <rect x="10" y="40" width="70" height="40" rx="5" class="box" />
    <text x="45" y="65" class="txt">you</text>
    <line x1="80" y1="60" x2="150" y2="60" class="link ran" />
    <rect x="150" y="40" width="90" height="40" rx="5" class="box" />
    <text x="195" y="65" class="txt">Claude</text>
    {#each [{ y: 25, label: 'SSH: machines', st: sshState }, { y: 95, label: 'Home Assistant MCP', st: haState }] as p (p.label)}
      <line x1="240" y1="60" x2="400" y2={p.y} class="link {p.st}" />
      {#if p.st === 'waiting'}
        <rect x="312" y={(60 + p.y) / 2 - 10} width="14" height="20" class="gate" />
        <text x="319" y={(60 + p.y) / 2 + 22} class="txt small">waiting</text>
      {:else if p.st === 'skipped'}
        <path d="M312 {(60 + p.y) / 2 - 7} l14 14 M326 {(60 + p.y) / 2 - 7} l-14 14" class="cross" />
      {/if}
      <rect x="400" y={p.y - 15} width="150" height="30" rx="5" class="box" class:muted={p.st === 'none'} />
      <text x="475" y={p.y + 4} class="txt small">{p.label}</text>
    {/each}
  </svg>

  <ol class="rows">
    {#each run.rows as row, i (row.step.text)}
      <li class={row.status}>
        <span class="tag {row.step.kind}">{row.step.kind === 'read' ? 'Read: runs right away' : 'Change: waits for you'}</span>
        <span>{row.step.text}</span>
        {#if row.step.command}<code>{row.step.command}</code>{/if}
        <span class="via">via {row.step.via}</span>
        <span class="status">{row.note}</span>
        {#if row.status === 'waiting'}
          <span class="act">
            <button type="button" aria-label={`Approve: ${row.step.text}`} onclick={() => decide(i, 'approved')}>Approve</button>
            <button type="button" aria-label={`Decline: ${row.step.text}`} onclick={() => decide(i, 'declined')}>Decline</button>
          </span>
        {/if}
      </li>
    {/each}
  </ol>

  <div class="result" class:wait={run.waiting > 0} aria-live="polite">
    <h3>{run.summary}</h3>
  </div>

  <p class="note">Illustrative, not a recording of a real session.</p>

  <p class="group">Good habits</p>
  <ul class="habits">
    <li>Use a normal user, not root.</li>
    <li>Keep passwords and tokens out of the chat.</li>
    <li>Back up before letting it edit a config file.</li>
    <li>Start with read-only questions.</li>
  </ul>

  <p class="see-also">
    See also: <a href="/guides/homelab-home-automation">Your homelab is the foundation for home automation</a> ·
    <a href="/guides/homelab-grafana-health">Watch every device’s health</a> ·
    <a href="/guides/pi-undervoltage">Power supplies and the lightning bolt</a> ·
    <a href="/guides/tailscale-homelab">Reach it from anywhere with Tailscale</a>
  </p>
</div>

<style>
  .group {
    margin: var(--space-2) 0 var(--space-1);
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
  button[role='radio'].on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
  }
  svg {
    display: block;
    width: 100%;
    max-width: 560px;
    margin: 0 auto var(--space-3);
  }
  .box {
    fill: var(--bg-panel);
    stroke: var(--text-muted);
    stroke-width: 1.5;
  }
  .box.muted {
    stroke: var(--text-faint);
    stroke-dasharray: 5 4;
  }
  .link {
    stroke: var(--accent);
    stroke-width: 2.5;
  }
  .link.none {
    stroke: var(--text-faint);
    stroke-dasharray: 3 4;
  }
  .link.waiting {
    stroke-dasharray: 6 4;
  }
  .link.skipped {
    stroke: var(--text-muted);
  }
  .gate {
    fill: var(--warning);
  }
  .cross {
    stroke: var(--danger);
    stroke-width: 3;
  }
  .txt {
    fill: var(--text);
    font: 12px var(--font-mono);
    text-anchor: middle;
  }
  .txt.small {
    font-size: 10px;
  }
  .rows {
    padding-left: var(--space-4);
    display: grid;
    gap: var(--space-2);
    font-size: var(--fs-sm);
  }
  .rows li > span,
  .rows li > code {
    margin-right: var(--space-2);
  }
  .tag {
    font-weight: 600;
  }
  .tag.read {
    color: var(--accent);
  }
  .tag.change {
    color: var(--warning);
  }
  .via,
  .status {
    color: var(--text-muted);
  }
  .act {
    display: inline-flex;
    gap: var(--space-1);
  }
  .result {
    padding: var(--space-4);
    border: 2px solid var(--accent);
    border-radius: 6px;
    background: var(--bg-panel);
  }
  .result.wait {
    border-color: var(--warning);
  }
  h3 {
    margin: 0;
  }
  .habits {
    font-size: var(--fs-sm);
  }
  .note,
  .see-also {
    margin: var(--space-2) 0 0;
    font-size: var(--fs-sm);
    color: var(--text-muted);
  }
</style>
