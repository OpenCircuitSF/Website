<script lang="ts">
  // Port forwarding versus a tailnet: who reaches what at home.
  // Fully static: nothing here moves or blinks. Logic in homelabBasics.ts (#0765).
  import { NET_LINKS, REACH_MODES, linkResult, modeSummary, type LinkId, type ReachMode } from './homelabBasics';

  let mode = $state<ReachMode>('forward');
  let sel = $state<LinkId>('phone-media');

  const summary = $derived(modeSummary(mode));
  const result = $derived(linkResult(mode, sel));
  const lines = $derived(NET_LINKS.map((l) => ({ l, r: linkResult(mode, l.id) })));

  const FROM: Record<string, [number, number]> = { phone: [70, 50], laptop: [70, 110], stranger: [70, 170] };
  const TO: Record<string, [number, number]> = { server: [330, 80], pi: [330, 140] };
  const ROUTER_X = 262;
  const portY = (port: number) => (port === 8096 ? 80 : port === 22 ? 140 : 110);
  const states = $derived(
    lines.map(({ l, r }) => `${l.label}: ${r.exposed ? 'open to a stranger' : r.works ? 'works' : 'blocked'}`).join('; '),
  );
</script>

<div class="tn">
  <div class="group" role="radiogroup" aria-label="How you reach home">
    {#each REACH_MODES as m (m.id)}
      <button type="button" role="radio" aria-checked={mode === m.id} class:on={mode === m.id} onclick={() => (mode = m.id)}>{m.label}</button>
    {/each}
  </div>
  <div class="group" role="radiogroup" aria-label="Connection">
    {#each NET_LINKS as l (l.id)}
      <button type="button" role="radio" aria-checked={sel === l.id} class:on={sel === l.id} onclick={() => (sel = l.id)}>{l.label}</button>
    {/each}
  </div>

  <figure>
    <svg viewBox="0 0 400 200" role="img" aria-label="{summary.title}. {states}.">
      <rect class="home" x="250" y="20" width="140" height="170" rx="6" />
      <text class="t" x="320" y="34" text-anchor="middle">home</text>
      <line class="router" x1={ROUTER_X} y1="45" x2={ROUTER_X} y2="180" />
      <text class="t" x={ROUTER_X} y="192" text-anchor="middle">router</text>
      {#each summary.openPorts as p (p)}
        <rect class="gap" x={ROUTER_X - 4} y={portY(p) - 7} width="8" height="14" />
        <text class="t bad" x={ROUTER_X - 6} y={portY(p) - 10} text-anchor="end">:{p}</text>
      {/each}
      {#each lines as { l, r } (l.id)}
        {@const a = FROM[l.from]}
        {@const b = TO[l.to]}
        <line
          class="ln"
          class:works={r.works && !r.exposed}
          class:exposed={r.exposed}
          class:blocked={!r.works}
          class:sel={l.id === sel}
          x1={a[0] + 22}
          y1={a[1]}
          x2={b[0] - 26}
          y2={b[1]}
        />
        {#if !r.works}
          <text class="t" x={(a[0] + b[0]) / 2} y={(a[1] + b[1]) / 2 - 3} text-anchor="middle">✕</text>
        {:else if r.exposed}
          <text class="t bad" x={(a[0] + b[0]) / 2 - 20} y={(a[1] + b[1]) / 2 - 4} text-anchor="middle">open</text>
        {/if}
      {/each}
      <rect class="dev" x="300" y="66" width="56" height="28" rx="4" />
      <text class="t strong" x="328" y="84" text-anchor="middle">server</text>
      <rect class="dev" x="300" y="126" width="56" height="28" rx="4" />
      <text class="t strong" x="328" y="144" text-anchor="middle">pi</text>
      <rect class="dev" x="20" y="36" width="70" height="28" rx="4" />
      <text class="t strong" x="55" y="50" text-anchor="middle">phone</text>
      <text class="t" x="55" y="60" text-anchor="middle">cellular</text>
      <rect class="dev" x="20" y="96" width="70" height="28" rx="4" />
      <text class="t strong" x="55" y="110" text-anchor="middle">laptop</text>
      <text class="t" x="55" y="120" text-anchor="middle">café</text>
      <rect class="dev stranger" x="20" y="156" width="70" height="28" rx="4" />
      <text class="t strong" x="55" y="170" text-anchor="middle">stranger</text>
      <text class="t" x="55" y="180" text-anchor="middle">internet</text>
      {#if mode === 'tailscale'}
        <path class="tailnet" d="M 12 28 H 372 V 162 H 98 V 132 H 12 Z" />
        <text class="t acc" x="372" y="174" text-anchor="end">tailnet</text>
      {/if}
    </svg>
  </figure>

  <div class="status {summary.tone}" aria-live="polite">
    <h3>{summary.title}</h3>
    <p>{summary.body}</p>
    <p><code>{result.address}</code> {result.note}</p>
  </div>

  <h4>Try it</h4>
  <pre><code
      >{`# On a Linux box or a Pi
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up
tailscale status
# Optional, Linux only: let Tailscale handle SSH logins
sudo tailscale set --ssh
# Or use ordinary SSH keys, from a Mac or Linux computer
ssh-keygen -t ed25519
ssh-copy-id you@server
ssh you@server`}</code
    ></pre>
  <p>On a Mac or Windows PC, an iPhone, an iPad or an Android phone, install the Tailscale app and sign in with the same account. On Windows, ssh and ssh-keygen work in PowerShell but there is no ssh-copy-id, so add your .pub key to ~/.ssh/authorized_keys on the server by hand.</p>

  <p class="see-also">
    See also: <a href="/guides/pi-find-on-network">Finding a Pi on your home network</a>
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
  figure {
    margin: 0 0 var(--space-2);
  }
  svg {
    display: block;
    width: 100%;
    max-width: 560px;
    height: auto;
  }
  .home {
    fill: none;
    stroke: var(--border-strong);
  }
  .router {
    stroke: var(--text);
    stroke-width: 3;
  }
  .gap {
    fill: var(--bg-panel);
    stroke: var(--danger);
  }
  .dev {
    fill: var(--bg-panel);
    stroke: var(--border-strong);
  }
  .t {
    font-size: 10px;
    fill: var(--text-faint);
  }
  .strong {
    fill: var(--text);
  }
  .bad {
    fill: var(--danger);
  }
  .acc {
    fill: var(--accent);
  }
  .ln {
    stroke-width: 1.5;
  }
  .ln.sel {
    stroke-width: 3.5;
  }
  .ln.works {
    stroke: var(--accent);
  }
  .ln.exposed {
    stroke: var(--danger);
  }
  .ln.blocked {
    stroke: var(--text-faint);
    stroke-dasharray: 4 4;
  }
  .tailnet {
    fill: none;
    stroke: var(--accent);
    stroke-dasharray: 6 4;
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
  pre {
    margin: var(--space-1) 0 var(--space-3);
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
