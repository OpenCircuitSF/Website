import { describe, expect, it } from 'vitest';
import {
  IR_LIB_DEPS,
  IR_SKETCH,
  NEC_REPEAT,
  REMOTES,
  acTimings,
  hex,
  irVerdict,
  maxRangeM,
  necRawData,
  necTimings,
  nextLed,
  rangeFactor,
  reception,
  receiverOut,
  remoteEdges,
  serialLines,
  sonyRawData,
  sonyTimings,
} from './sensorsIr';

const kit = REMOTES.find((r) => r.id === 'kit')!;
const sony = REMOTES.find((r) => r.id === 'sony')!;
const ac = REMOTES.find((r) => r.id === 'ac')!;
const one = kit.buttons.find((b) => b.id === '1')!;
const two = kit.buttons.find((b) => b.id === '2')!;
const power = sony.buttons[0];

describe('IR receiver (#0775)', () => {
  it('NEC frames: 67 timings, a 9 ms header, and the kit remote’s 1 is 0xBA45FF00', () => {
    const t = necTimings(0, 0x45);
    expect(t.length).toBe(67);
    expect(t.slice(0, 2)).toEqual([9000, 4500]);
    expect(t[t.length - 1]).toBe(560);
    expect(necRawData(0, 0x45)).toBe(0xba45ff00);
    expect(NEC_REPEAT).toEqual([9000, 2250, 560]);
  });

  it('Sony frames: 12 bits, command then address', () => {
    expect(sonyRawData(1, 0x15)).toBe(0x95);
    const t = sonyTimings(1, 0x15);
    expect(t.length).toBe(25);
    expect(t.slice(0, 5)).toEqual([2400, 600, 1200, 600, 600]);
  });

  it('the air conditioner frame is 112 bits', () => {
    const t = acTimings();
    expect(t.length).toBe(227);
    expect(t.slice(0, 2)).toEqual([3500, 1750]);
  });

  it('hex prints like IRremote', () => {
    expect(hex(0)).toBe('0x0');
    expect(hex(0x1c)).toBe('0x1C');
    expect(hex(0xba45ff00)).toBe('0xBA45FF00');
  });

  it('a matched receiver hears 8 m, an off-by-2 kHz one 4 m, a 56 kHz remote nothing', () => {
    expect(rangeFactor(38, 38)).toBe(1);
    expect(rangeFactor(40, 38)).toBe(0.5);
    expect(rangeFactor(36, 38)).toBe(0.5);
    expect(rangeFactor(56, 38)).toBe(0);
    expect(rangeFactor(38, 56)).toBe(0);
    expect(maxRangeM(40, 38)).toBe(4);
  });

  it('reception: clean, then garbled, then none as the remote moves away', () => {
    expect(reception(38, 38, 8)).toBe('clean');
    expect(reception(38, 38, 9)).toBe('garbled');
    expect(reception(38, 38, 10.5)).toBe('none');
    expect(reception(40, 38, 4)).toBe('clean');
    expect(reception(40, 38, 4.5)).toBe('garbled');
    expect(reception(40, 38, 5.5)).toBe('none');
    expect(reception(56, 38, 1)).toBe('none');
  });

  it('the receiver’s OUT is inverted and loses pieces when garbled', () => {
    const t = necTimings(0, 0x45);
    const clean = receiverOut(t, 'clean');
    expect(clean[0]).toEqual({ t: 0, level: 'LOW' });
    expect(clean.filter((e) => e.level === 'LOW').length).toBe(34);
    expect(receiverOut(t, 'none')).toEqual([]);
    expect(receiverOut(t, 'garbled').filter((e) => e.level === 'LOW').length).toBe(29);
    expect(remoteEdges(t).filter((e) => e.level === 'HIGH').length).toBe(34);
  });

  it('serial lines for each case', () => {
    const t = necTimings(0, 0x45);
    expect(serialLines(kit, one, 'clean', false, t)).toEqual(['Protocol=NEC Address=0x0 Command=0x45 Raw-Data=0xBA45FF00 32 bits LSB first']);
    const held = serialLines(kit, one, 'clean', true, t);
    expect(held.length).toBe(3);
    expect(held[1].endsWith(' Repeat')).toBe(true);
    expect(held[2].endsWith(' Repeat')).toBe(true);
    expect(serialLines(sony, power, 'clean', false, sonyTimings(1, 0x15))[0].startsWith('Protocol=Sony Address=0x1 Command=0x15 Raw-Data=0x95 12 bits LSB first')).toBe(true);
    expect(serialLines(ac, ac.buttons[0], 'clean', false, acTimings())).toEqual(['Protocol=PulseDistance 112 bits LSB first']);
    const g = serialLines(kit, one, 'garbled', false, t);
    expect(g.length).toBe(1);
    expect(g[0].startsWith('Protocol=UNKNOWN Hash=0x')).toBe(true);
    expect(serialLines(kit, one, 'garbled', false, t)).toEqual(g);
    expect(serialLines(kit, one, 'none', false, t)).toEqual([]);
  });

  it('only a clean 1 on the kit remote toggles the LED, once even when held', () => {
    expect(nextLed(false, kit, one, 'clean')).toBe(true);
    expect(nextLed(true, kit, one, 'clean')).toBe(false);
    expect(nextLed(false, kit, one, 'garbled')).toBe(false);
    expect(nextLed(false, kit, two, 'clean')).toBe(false);
    expect(nextLed(false, sony, power, 'clean')).toBe(false);
  });

  it('verdict words', () => {
    expect(irVerdict(kit, null, 38, 2).text).toContain('Press a button');
    const k = irVerdict(kit, one, 38, 2);
    expect(k.text).toContain('Decoded: NEC, address 0x0, command 0x45.');
    expect(k.text).toContain('the LED toggles');
    const s = irVerdict(sony, power, 38, 2).text;
    expect(s).toContain('only because it’s close');
    expect(s).toContain('4 m');
    const g = irVerdict(sony, power, 38, 4.5).text;
    expect(g.startsWith('UNKNOWN')).toBe(true);
    expect(g).toContain('use a 40 kHz receiver');
    expect(irVerdict(kit, one, 56, 2).text).toContain('never hears it');
    const far = irVerdict(kit, one, 38, 11).text;
    expect(far).toContain('out of range');
    expect(far).toContain('8 m');
  });

  it('the sketch receives on GPIO 4, skips repeats, matches all three, and never calls delay', () => {
    for (const s of ['IrReceiver.begin(IR_PIN, DISABLE_LED_FEEDBACK)', 'IR_PIN = 4', 'IRDATA_FLAGS_IS_REPEAT', 'd.address == 0x0 && d.command == 0x45', 'IrReceiver.resume()'])
      expect(IR_SKETCH).toContain(s);
    expect(IR_SKETCH).not.toContain('delay(');
    expect(IR_SKETCH).not.toContain('decodedRawData');
    expect(IR_LIB_DEPS).toContain('arduino-irremote/IRremote@^4.7.1');
  });
});
