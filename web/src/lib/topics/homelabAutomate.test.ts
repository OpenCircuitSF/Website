import { describe, expect, it } from 'vitest';
import { formatTemp } from '../temperature';
import {
  DAY,
  DEFAULT_LINKS,
  DEFAULT_PLACED,
  SENSORS,
  clock,
  devicePath,
  duration,
  factsAt,
  falseTriggersWithout,
  houseResult,
  isPatternHour,
  placementResult,
  runDay,
  seriesStory,
  weekSeries,
  type DeviceId,
  type LinkKind,
  type SensorId,
} from './homelabAutomate';

const ALL_LOCAL: Record<DeviceId, LinkKind> = { light: 'local', door: 'local', thermostat: 'local', plug: 'local' };
const firedAt = (on: { arrive: boolean; away30: boolean; dark: boolean }) =>
  runDay(on)
    .steps.map((s, i) => (s.fired ? i : -1))
    .filter((i) => i >= 0);

describe('local first', () => {
  it('all local keeps everything working in every outage', () => {
    for (const o of ['normal', 'internet', 'shutdown'] as const) {
      const r = houseResult(ALL_LOCAL, o);
      expect(r.tone).toBe('good');
      expect(r.broken).toEqual([]);
      expect(r.rules.every((x) => x.ok)).toBe(true);
    }
  });
  it('the default house loses the light and thermostat when the internet drops', () => {
    const r = houseResult(DEFAULT_LINKS, 'internet');
    expect(r.broken).toEqual(['light', 'thermostat']);
    expect(r.title).toBe('2 of 4 devices stopped answering');
    const ok = Object.fromEntries(r.rules.map((x) => [x.id, x.ok]));
    expect(ok).toEqual({ 'door-light': false, 'night-heat': false, 'heater-off': true });
  });
  it('normal day with cloud devices is meh and counts them', () => {
    const r = houseResult(DEFAULT_LINKS, 'normal');
    expect(r.tone).toBe('meh');
    expect(r.story).toContain('2 devices');
    expect(houseResult({ ...ALL_LOCAL, plug: 'cloud' }, 'normal').story).toContain('1 device sends');
  });
  it('a shutdown story names the April 2022 case', () => {
    expect(houseResult(DEFAULT_LINKS, 'shutdown').story).toContain('April 2022');
  });
  it('devicePath shows the round trip for cloud only', () => {
    expect(devicePath('cloud')).toContain('maker’s server');
    expect(devicePath('local')).not.toContain('internet');
  });
});

describe('sensor placement', () => {
  it('defaults: the window-facing motion sensor warns and the bedroom sensor answers warm', () => {
    const r = placementResult(DEFAULT_PLACED);
    expect(r.tone).toBe('bad');
    expect(r.answered).toEqual(['warm']);
    expect(r.warnings.length).toBe(1);
  });
  it('a good spot for every sensor answers six or seven questions', () => {
    const r = placementResult({ motion: 'hall', temp: 'bedroom', contact: 'front', leak: 'sink', power: 'washer', light: 'living' });
    expect(r.answered).toEqual(['home', 'door', 'laundry', 'warm', 'leak', 'dark']);
    expect(r.unanswered).toEqual(['window']);
    expect(r.tone).toBe('good');
  });
  it('answers are not duplicated', () => {
    const none: Record<SensorId, string> = { temp: 'none', motion: 'hall', contact: 'front', leak: 'none', power: 'none', light: 'none' };
    expect(placementResult(none).answered).toEqual(['home', 'door']);
  });
  it('every spot sits inside the 400 by 220 plan', () => {
    for (const s of SENSORS)
      for (const p of s.spots) {
        expect(p.x).toBeGreaterThan(0);
        expect(p.x).toBeLessThan(400);
        expect(p.y).toBeGreaterThan(0);
        expect(p.y).toBeLessThan(220);
      }
  });
});

describe('week history', () => {
  it('every series has 168 values', () => {
    for (const id of ['washer', 'hallway', 'bedroom'] as const) expect(weekSeries(id).length).toBe(168);
  });
  it('the washer drops to 1 W the hour after each load', () => {
    const w = weekSeries('washer');
    const pats = w.map((_, i) => i).filter((i) => isPatternHour('washer', i));
    expect(pats).toEqual([2 * 24 + 21, 5 * 24 + 12, 5 * 24 + 16]);
    for (const i of pats) {
      expect(w[i]).toBe(1);
      expect(w[i - 1]).toBe(380);
    }
  });
  it('the hallway peaks at 7 am on weekdays only', () => {
    const h = weekSeries('hallway');
    for (let d = 0; d < 7; d++) {
      expect(h[d * 24 + 7]).toBe(d < 5 ? 9 : 0);
      expect(isPatternHour('hallway', d * 24 + 7)).toBe(d < 5);
    }
  });
  it('the bedroom peaks near 27 around 4 pm', () => {
    const b = weekSeries('bedroom');
    expect(b[16]).toBe(27);
    expect(b[3]).toBe(20);
    expect(isPatternHour('bedroom', 16)).toBe(true);
    expect(isPatternHour('bedroom', 3)).toBe(false);
  });
  it('bedroom story follows the unit', () => {
    expect(seriesStory('bedroom', 'F').when).toContain(formatTemp(26, 'F'));
    expect(seriesStory('bedroom', 'C').when).toContain(formatTemp(26, 'C'));
  });
});

describe('intersections', () => {
  it('facts read time away from the recorded leave', () => {
    expect(factsAt(1).awayMin).toBe(280);
    expect(factsAt(4).awayMin).toBe(270);
    expect(factsAt(6).awayMin).toBe(6);
    expect(factsAt(3).home).toBe(false);
    expect(factsAt(3).dark).toBe(true);
  });
  it('all three conditions fire once, at the after-dark arrival', () => {
    const r = runDay({ arrive: true, away30: true, dark: true });
    expect(r.fired).toBe(1);
    expect(r.falseTriggers).toBe(0);
    expect(firedAt({ arrive: true, away30: true, dark: true })).toEqual([4]);
    expect(r.title).toBe('On once, exactly when you came home in the dark');
  });
  it('each missing condition lets one wrong moment through', () => {
    expect([falseTriggersWithout('arrive'), falseTriggersWithout('away30'), falseTriggersWithout('dark')]).toEqual([1, 1, 1]);
    expect(firedAt({ arrive: false, away30: true, dark: true })).toEqual([3, 4]);
    expect(firedAt({ arrive: true, away30: false, dark: true })).toEqual([4, 6]);
    expect(firedAt({ arrive: true, away30: true, dark: false })).toEqual([1, 4]);
  });
  it('arrive alone fires at lunch and after the mailbox', () => {
    expect(firedAt({ arrive: true, away30: false, dark: false })).toEqual([1, 4, 6]);
    expect(runDay({ arrive: true, away30: false, dark: false }).falseTriggers).toBe(2);
  });
  it('dark alone fires four times', () => {
    expect(firedAt({ arrive: false, away30: false, dark: true })).toEqual([3, 4, 5, 6]);
    expect(runDay({ arrive: false, away30: false, dark: true }).falseTriggers).toBe(3);
  });
  it('no conditions fire at every event', () => {
    const r = runDay({ arrive: false, away30: false, dark: false });
    expect([r.fired, r.falseTriggers]).toEqual([DAY.length, 6]);
    expect(r.title).toBe('On 6 times when you didn’t want it');
  });
  it('sentence lists the switched-on conditions', () => {
    expect(runDay({ arrive: true, away30: true, dark: true }).sentence).toBe(
      'When you arrive home, and you were away more than 30 minutes, and the sun has set: turn on the lights.',
    );
    expect(runDay({ arrive: false, away30: false, dark: false }).sentence).toBe('Whenever anything changes: turn on the lights.');
    expect(runDay({ arrive: true, away30: false, dark: false }).steps[0].note).toBe('Nothing happens: you’re not arriving.');
  });
  it('clock and duration format', () => {
    expect([clock(470), clock(750), clock(1015)]).toEqual(['7:50 am', '12:30 pm', '4:55 pm']);
    expect([duration(6), duration(270), duration(60)]).toEqual(['6 min', '4 h 30 min', '1 h']);
  });
});
