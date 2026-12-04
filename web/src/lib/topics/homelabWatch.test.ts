import { describe, expect, it } from 'vitest';
import { PLANS, QUERIES, START_MACHINES, alertText, alerts, panelStatus, runRequest, type Machine } from './homelabWatch';

const withM = (id: Machine['id'], patch: Partial<Machine>): Machine[] => START_MACHINES.map((m) => (m.id === id ? { ...m, ...patch } : { ...m }));

describe('health dashboard', () => {
  it('everything starts OK with no alerts', () => {
    expect(START_MACHINES.map(panelStatus)).toEqual(['ok', 'ok', 'ok']);
    expect(alerts(START_MACHINES)).toEqual([]);
  });

  it('disk at 80 warns without an alert; at 90 it alerts', () => {
    let ms = withM('minipc', { diskPct: 80 });
    expect(panelStatus(ms[1])).toBe('warn');
    expect(alerts(ms)).toEqual([]);
    ms = withM('minipc', { diskPct: 90 });
    expect(panelStatus(ms[1])).toBe('alert');
    expect(alerts(ms)).toEqual([{ machine: 'minipc', kind: 'disk' }]);
    expect(alertText(alerts(ms)[0], ms, 'C')).toBe('Mini PC: disk 90% full.');
  });

  it('a hot Pi alerts at the threshold', () => {
    const ms = withM('pi', { tempC: 80 });
    expect(panelStatus(ms[0])).toBe('alert');
    const a = alerts(ms)[0];
    expect(a).toEqual({ machine: 'pi', kind: 'temp' });
    expect(alertText(a, ms, 'C')).toContain('80');
    expect(alertText(a, ms, 'F')).toContain('176');
  });

  it('an offline machine is down and sends only the quiet alert', () => {
    const ms = withM('minipc', { online: false, diskPct: 95 });
    expect(panelStatus(ms[1])).toBe('down');
    expect(alerts(ms)).toEqual([{ machine: 'minipc', kind: 'down' }]);
    expect(alertText(alerts(ms)[0], ms, 'C')).toBe('Mini PC has gone quiet: no data for 5 minutes.');
  });

  it('the Mac has no temperature reading', () => {
    expect(START_MACHINES.find((m) => m.id === 'mac')!.tempC).toBeNull();
  });

  it('queries name node_filesystem_avail_bytes and up', () => {
    expect(QUERIES.disk).toContain('node_filesystem_avail_bytes');
    expect(QUERIES.down).toBe('up == 0');
  });
});

describe('claude helper', () => {
  it('reads always run', () => {
    for (const id of ['disk', 'reboot', 'updates'] as const) {
      for (const r of runRequest(id, {}).rows.filter((x) => x.step.kind === 'read')) expect(r.status).toBe('ran');
    }
  });

  it('changes wait until you decide', () => {
    const r = runRequest('disk', {});
    expect(r.waiting).toBe(1);
    expect(r.summary).toBe('1 change(s) waiting for your approval.');
    expect(r.rows[3].note).toBe('Waits for your yes.');
  });

  it('approve runs the change, decline skips it', () => {
    const a = runRequest('disk', { 3: 'approved' });
    expect(a.rows[3]).toMatchObject({ status: 'done', note: 'Freed space on the mini PC: unused images are gone.' });
    expect(a.summary).toBe(PLANS.disk.answer);
    expect(runRequest('disk', { 3: 'declined' }).rows[3]).toMatchObject({ status: 'skipped', note: 'Skipped: nothing was changed.' });
    expect(runRequest('updates', { 3: 'approved', 4: 'approved' }).rows[4].note).toBe('Done.');
  });

  it('the reboot question needs no change', () => {
    const r = runRequest('reboot', {});
    expect(PLANS.reboot.steps.some((s) => s.kind === 'change')).toBe(false);
    expect(r.summary).toBe(PLANS.reboot.answer);
    expect(r.summary).toContain('0x50005');
  });

  it('updates has two changes', () => {
    expect(runRequest('updates', {}).waiting).toBe(2);
  });

  it('every change step is a change, never a read', () => {
    for (const p of Object.values(PLANS)) {
      for (const s of p.steps) if (/^(Delete|Install)/.test(s.text)) expect(s.kind, s.text).toBe('change');
    }
  });
});

describe('demo sources have no motion', () => {
  it('health dashboard and Claude helper demos', () => {
    const sources = import.meta.glob(['./HealthDashboardDemo.svelte', './ClaudeHelperDemo.svelte'], {
      query: '?raw',
      import: 'default',
      eager: true,
    }) as Record<string, string>;
    expect(Object.keys(sources).length).toBe(2);
    for (const [k, src] of Object.entries(sources)) {
      expect(src, k).not.toMatch(/@keyframes|animation\s*:|transition\s*:|transition:|<animate|setInterval|setTimeout|requestAnimationFrame/);
    }
  });
});
