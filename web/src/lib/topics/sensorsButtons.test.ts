import { describe, expect, it } from 'vitest';
import {
  PULLUP_SKETCH,
  countDebounced,
  countNaive,
  debounceSketch,
  debounceVerdict,
  pinLevel,
  pinModeLine,
  pressedCurrentMa,
  pullVerdict,
  readPin,
  scenarioEdges,
  waveformPoints,
} from './sensorsButtons';

describe('pull-ups and debouncing (#0773)', () => {
  it('a released button floats with no resistor, and the reads vary', () => {
    expect(pinLevel('none', 'gnd', false)).toBe('floating');
    const a = readPin('none', 'gnd', false, 1);
    expect(a).toHaveLength(20);
    expect(a).toContain('HIGH');
    expect(a).toContain('LOW');
    expect(readPin('none', 'gnd', false, 1)).toEqual(a);
    expect(readPin('none', 'gnd', false, 2)).not.toEqual(a);
  });
  it('a pull-up and a button to ground: HIGH released, LOW pressed', () => {
    expect(pinLevel('up', 'gnd', false)).toBe('HIGH');
    expect(pinLevel('up', 'gnd', true)).toBe('LOW');
    expect(readPin('up', 'gnd', false, 1).every((l) => l === 'HIGH')).toBe(true);
    expect(readPin('up', 'gnd', true, 1).every((l) => l === 'LOW')).toBe(true);
    expect(pullVerdict('up', 'gnd').ok).toBe(true);
  });
  it('a pull-down and a button to 3.3 V: LOW released, HIGH pressed', () => {
    expect(pinLevel('down', 'v33', false)).toBe('LOW');
    expect(pinLevel('down', 'v33', true)).toBe('HIGH');
    expect(pullVerdict('down', 'v33').ok).toBe(true);
  });
  it('a resistor to the same side as the button makes pressing do nothing', () => {
    expect([pinLevel('up', 'v33', false), pinLevel('up', 'v33', true)]).toEqual(['HIGH', 'HIGH']);
    expect([pinLevel('down', 'gnd', false), pinLevel('down', 'gnd', true)]).toEqual(['LOW', 'LOW']);
    expect(pullVerdict('up', 'v33').ok).toBe(false);
    expect(pullVerdict('down', 'gnd').ok).toBe(false);
  });
  it('pinMode lines name INPUT, INPUT_PULLUP and INPUT_PULLDOWN on GPIO 4', () => {
    expect(pinModeLine('none')).toBe('pinMode(4, INPUT);');
    expect(pinModeLine('up')).toBe('pinMode(4, INPUT_PULLUP);');
    expect(pinModeLine('down')).toBe('pinMode(4, INPUT_PULLDOWN);');
  });
  it('the internal pull-up draws about 0.07 mA when pressed', () => {
    expect(pressedCurrentMa(45)).toBeCloseTo(0.073, 3);
    expect(pressedCurrentMa(10)).toBeCloseTo(0.33, 3);
  });
  it('one press on a worn button bounces to five LOW edges', () => {
    expect(countNaive(scenarioEdges('single', 6))).toBe(5);
    expect(countNaive(scenarioEdges('single', 0))).toBe(1);
  });
  it('debouncing counts one press once the time beats the bounce', () => {
    const worn = scenarioEdges('single', 6);
    expect(countDebounced(worn, 0)).toBe(5);
    expect(countDebounced(worn, 1)).toBe(5);
    expect(countDebounced(worn, 2)).toBe(1);
    expect(countDebounced(worn, 30)).toBe(1);
    expect(countDebounced(scenarioEdges('single', 1), 1)).toBe(1);
  });
  it('a debounce time longer than a press loses presses', () => {
    const d = scenarioEdges('double', 6);
    expect(countDebounced(d, 30)).toBe(2);
    expect(countDebounced(d, 100)).toBe(0);
  });
  it('verdict words', () => {
    expect(debounceVerdict(1, 1).text).toBe('Counted 1 press: right.');
    expect(debounceVerdict(5, 1).text).toContain('the bounce got through');
    expect(debounceVerdict(0, 2).text).toContain('presses get lost');
  });
  it('the sketches use INPUT_PULLUP and rollover-safe subtraction, and no delay() in loop', () => {
    for (const s of [PULLUP_SKETCH, debounceSketch(30)]) {
      expect(s).toContain('INPUT_PULLUP');
      expect(s).toContain('millis() - ');
      expect(s).not.toContain('delay(');
      expect(s).not.toContain('> millis()');
      expect(s).not.toContain('< millis()');
    }
    expect(debounceSketch(45)).toContain('DEBOUNCE_MS = 45');
  });
  it('waveformPoints starts HIGH and ends at the last level', () => {
    const pts = waveformPoints(scenarioEdges('single', 6), 0, 300, 300, 40).split(' ');
    expect(pts[0]).toBe('0,2');
    expect(pts[pts.length - 1]).toBe('300,2');
  });
});
