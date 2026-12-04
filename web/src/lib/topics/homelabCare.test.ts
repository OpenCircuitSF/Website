import { describe, expect, it } from 'vitest';
import { DISASTERS, EVENING, rule321, runEvening, survive, type Place } from './homelabCare';

describe('backups', () => {
  it('the laptop alone survives nothing but itself', () => {
    for (const d of DISASTERS) expect(survive(d.id, ['laptop'], true).outcome, d.id).toBe('lost');
    // With no backup at all, the reason is the missing copy, not the versions setting.
    expect(survive('deleted', ['laptop'], true).why).toBe('The laptop was the only copy.');
    expect(survive('ransomware', ['laptop'], true).why).toBe('The laptop was the only copy.');
  });

  it('a homelab copy survives a dead drive and theft but not a fire', () => {
    const p: Place[] = ['laptop', 'homelab'];
    expect(survive('dead-drive', p, true)).toMatchObject({ outcome: 'safe', savedBy: ['homelab'] });
    expect(survive('stolen', p, true).outcome).toBe('safe');
    expect(survive('fire', p, true)).toMatchObject({ outcome: 'lost', why: 'Every copy was in the house.' });
  });

  it('deleting a folder needs older versions', () => {
    expect(survive('deleted', ['laptop', 'homelab'], true).outcome).toBe('safe');
    expect(survive('deleted', ['laptop', 'homelab'], false).outcome).toBe('lost');
    expect(survive('deleted', ['laptop', 'offsite'], false)).toMatchObject({ outcome: 'risky', savedBy: ['offsite'] });
  });

  it('ransomware: an unplugged drive is safe, a versioned homelab is risky', () => {
    expect(survive('ransomware', ['laptop', 'offsite'], false).outcome).toBe('safe');
    expect(survive('ransomware', ['laptop', 'offsite', 'cloud'], true).savedBy).toEqual(['offsite', 'cloud']);
    expect(survive('ransomware', ['laptop', 'cloud'], true).outcome).toBe('safe');
    expect(survive('ransomware', ['laptop', 'homelab'], true).outcome).toBe('risky');
    expect(survive('ransomware', ['laptop', 'homelab'], false).outcome).toBe('lost');
  });

  it('only a copy away from home survives a fire', () => {
    expect(survive('fire', ['laptop', 'cloud'], false)).toMatchObject({ outcome: 'safe', savedBy: ['cloud'] });
    expect(survive('fire', ['laptop', 'homelab', 'offsite'], false)).toMatchObject({ outcome: 'safe', savedBy: ['offsite'] });
  });

  it('3-2-1 is met with laptop, homelab and one copy away', () => {
    expect(rule321(['laptop', 'homelab']).met).toBe(false);
    expect(rule321(['laptop', 'homelab', 'offsite'])).toEqual({ copies: 3, kinds: 3, away: 1, met: true });
  });
});

describe('home assistant automation', () => {
  it('the evening runs in time order and starts with someone home', () => {
    const mins = EVENING.map((e) => e.minutes);
    expect([...mins].sort((a, b) => a - b)).toEqual(mins);
    expect(EVENING[0]).toMatchObject({ kind: 'leave', minutes: 17 * 60 + 30 });
  });

  it('sunset with no condition runs once at 18:05', () => {
    const r = runEvening('sunset', 'none', 'light');
    expect(r.fired).toBe(1);
    expect(r.steps.find((s) => s.fired)!.event.time).toBe('18:05');
    expect(r.summary).toBe('Ran 1 time(s) this evening.');
  });

  it('sunset only after 10 pm never runs and says why', () => {
    const r = runEvening('sunset', 'after-10pm', 'light');
    expect(r.fired).toBe(0);
    expect(r.summary).toContain('condition stopped it');
  });

  it('door when nobody is home catches only the dog walker', () => {
    const r = runEvening('door', 'nobody-home', 'notify');
    expect(r.fired).toBe(1);
    expect(r.steps.find((s) => s.fired)!.event.time).toBe('18:40');
    expect(runEvening('door', 'none', 'notify').fired).toBe(3);
  });

  it('door after 10 pm runs only for the bins', () => {
    const r = runEvening('door', 'after-10pm', 'light');
    expect(r.fired).toBe(1);
    expect(r.steps.find((s) => s.fired)!.event.time).toBe('22:30');
  });

  it('arriving home can never pass "nobody is home"', () => {
    expect(runEvening('arrive', 'none', 'light').fired).toBe(1);
    expect(runEvening('arrive', 'nobody-home', 'light').fired).toBe(0);
  });

  it('non-matching events have passes null', () => {
    const r = runEvening('sunset', 'none', 'light');
    for (const s of r.steps.filter((x) => !x.matches)) {
      expect(s.passes).toBeNull();
      expect(s.note).toBe('');
    }
  });
});

describe('demo sources have no motion', () => {
  it('backups and Home Assistant demos', () => {
    const sources = import.meta.glob(['./BackupDisasterDemo.svelte', './HaAutomationDemo.svelte'], {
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
