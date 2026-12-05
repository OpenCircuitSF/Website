import { describe, expect, it } from 'vitest';
import { OUTPUTS, PRESETS, SCANNER_SKETCH, busVerdict, classify, hex, parallelKohm, scan, type Output } from './sensorsBus';

const three = [
  { id: 'temp', alt: false },
  { id: 'light', alt: false },
  { id: 'oled', alt: false },
];

describe('I²C and level shifting (#0773)', () => {
  it('scans the default three boards', () => {
    const s = scan(three, true);
    expect(s.lines).toEqual(['Found a device at 0x23', 'Found a device at 0x3C', 'Found a device at 0x76', '3 device(s) found']);
    expect(s.clashes).toEqual([]);
    expect(busVerdict(three, true).ok).toBe(true);
  });
  it('two BME280s at 0x76 clash and show once', () => {
    const bus = [
      { id: 'temp', alt: false },
      { id: 'temp2', alt: false },
    ];
    const s = scan(bus, true);
    expect(s.lines).toEqual(['Found a device at 0x76', '1 device(s) found']);
    expect(s.clashes).toEqual([0x76]);
    const v = busVerdict(bus, true).text;
    expect(v).toContain('Two boards answer at 0x76');
    expect(v).toContain('SDO jumper');
  });
  it('the address jumper fixes the clash', () => {
    const bus = [
      { id: 'temp', alt: false },
      { id: 'temp2', alt: true },
    ];
    const s = scan(bus, true);
    expect(s.found).toEqual([0x76, 0x77]);
    expect(s.clashes).toEqual([]);
  });
  it('no pull-ups or an empty bus finds nothing', () => {
    expect(scan(three, false).lines).toEqual(['0 device(s) found']);
    expect(scan([], true).found).toEqual([]);
    expect(busVerdict([], true).ok).toBe(false);
    expect(busVerdict(three, false).text).toContain('Without pull-ups');
  });
  it('pull-ups in parallel', () => {
    expect(parallelKohm(1)).toBe(4.7);
    expect(parallelKohm(3)).toBeCloseTo(1.57, 2);
  });
  it('hex pads and uppercases', () => {
    expect(hex(0x3c)).toBe('0x3C');
    expect(hex(0x5)).toBe('0x05');
  });
  it('the scanner sketch uses Wire.begin(5, 6)', () => {
    expect(SCANNER_SKETCH).toContain('Wire.begin(5, 6)');
  });
  it('anything on 3.3 V is safe to wire straight in', () => {
    for (const o of OUTPUTS) expect(classify(3.3, o.id).fix).toBe('direct');
  });
  it('5 V outputs: divider, shifter or safe', () => {
    const rows: [Output, string, number][] = [
      ['regulated', 'direct', 3.3],
      ['open-drain', 'direct', 3.3],
      ['push-pull', 'divider', 3.33],
      ['analog', 'divider', 2.5],
      ['i2c', 'shifter', 3.3],
    ];
    for (const [o, fix, v] of rows) {
      const c = classify(5, o);
      expect(c.fix).toBe(fix);
      expect(c.pinVolts).toBeCloseTo(v, 2);
    }
    expect(classify(5, 'push-pull').text).toContain('5.0 V');
  });
  it('every preset classifies', () => {
    const fix = (id: string) => {
      const p = PRESETS.find((x) => x.id === id)!;
      return classify(p.supply, p.output).fix;
    };
    expect(['hcsr04', 'pir', 'hall', 'i2c5', 'soil', 'bme'].map(fix)).toEqual(['divider', 'direct', 'direct', 'shifter', 'divider', 'direct']);
  });
});
