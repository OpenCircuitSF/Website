import { describe, expect, it } from 'vitest';
import { HOLD_STEPS, PIR_SKETCH, RANGE_MAX_M, RANGE_MIN_M, START, holdLabel, pirVerdict, simulatePir, type PirSettings } from './sensorsPir';

const S = (o: Partial<PirSettings>): PirSettings => ({ ...START, ...o });

describe('PIR motion sensor (#0774)', () => {
  it('repeat trigger (H) holds the output high while the person keeps moving', () => {
    const r = simulatePir(S({}), ['person']);
    expect(r.pulses).toEqual([{ start: 15, end: 40, wanted: true }]);
    expect(pirVerdict(r).title).toBe('Motion seen');
    expect(pirVerdict(r).detail).toContain('went high once');
  });

  it('single trigger (L) drops after the hold time and flickers', () => {
    const r = simulatePir(S({ jumper: 'L' }), ['person']);
    expect(r.pulses.map((p) => [p.start, p.end])).toEqual([
      [15, 20],
      [23, 28],
      [31, 36],
    ]);
    expect(r.ignored.length).toBeGreaterThan(0);
  });

  it('a long hold covers the rest of the timeline', () => {
    expect(simulatePir(S({ holdS: 300 }), ['person']).pulses).toEqual([{ start: 15, end: 120, wanted: true }]);
  });

  it('the cat is seen only at a range of 5 m or more', () => {
    const near = simulatePir(S({ rangeM: 4 }), ['cat']);
    expect(near.pulses).toEqual([]);
    expect(pirVerdict(near).title).toBe('Quiet');
    const far = simulatePir(S({ rangeM: 5 }), ['cat']);
    expect(far.pulses).toEqual([{ start: 55, end: 62, wanted: false }]);
    expect(pirVerdict(far).title).toBe('1 false trigger');
    expect(pirVerdict(far).detail).toContain('the cat');
  });

  it('the heater and the sun are false triggers within range', () => {
    const r = simulatePir(S({ rangeM: 7 }), ['heater', 'sun']);
    expect(r.pulses).toEqual([
      { start: 75, end: 80, wanted: false },
      { start: 95, end: 100, wanted: false },
    ]);
    expect(r.ignored.some((t) => t.t === 100 && t.source === 'sun')).toBe(true);
    expect(simulatePir(S({ rangeM: 5 }), ['sun']).pulses).toEqual([]);
  });

  it('just after power-on it triggers by itself', () => {
    const r = simulatePir(S({ justPowered: true }), []);
    expect(r.pulses).toEqual([
      { start: 6, end: 11, wanted: false },
      { start: 22, end: 27, wanted: false },
    ]);
    expect(pirVerdict(r).detail).toContain('warm-up');
  });

  it('high[] matches the pulses second by second', () => {
    const { high } = simulatePir(S({ jumper: 'L' }), ['person']);
    expect(high[15]).toBe(true);
    expect(high[19]).toBe(true);
    expect(high[20]).toBe(false);
    expect(high[22]).toBe(false);
    expect(high[23]).toBe(true);
    expect(high.length).toBe(120);
  });

  it('holdLabel and the knob limits', () => {
    expect(holdLabel(5)).toBe('5 s');
    expect(holdLabel(60)).toBe('1 min');
    expect(holdLabel(300)).toBe('5 min');
    expect(HOLD_STEPS[0]).toBe(5);
    expect(HOLD_STEPS[HOLD_STEPS.length - 1]).toBe(300);
    expect(RANGE_MIN_M).toBe(3);
    expect(RANGE_MAX_M).toBe(7);
  });

  it('the sketch waits out the warm-up without comparing absolute times', () => {
    for (const s of ['millis() - bootMs < WARM_UP_MS', 'const int PIR_PIN = 7', 'pinMode(PIR_PIN, INPUT)']) expect(PIR_SKETCH).toContain(s);
    expect(PIR_SKETCH).not.toContain(String.fromCharCode(92));
    expect(PIR_SKETCH).not.toContain('delay(');
  });
});
