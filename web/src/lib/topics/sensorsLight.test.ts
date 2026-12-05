import { describe, expect, it } from 'vitest';
import { LIGHT_LEVELS, LIGHT_SKETCH, bh1750Reading, formatLux, ldrOhms, ldrReading, luxFromSlider, ohmsLabel, sliderFromLux } from './sensorsLight';

describe('light level (#0774)', () => {
  it('the photoresistor is 14 kΩ at 10 lux and falls as light rises', () => {
    expect(ldrOhms(10)).toBe(14000);
    expect(ldrOhms(100)).toBeGreaterThan(2790);
    expect(ldrOhms(100)).toBeLessThan(2800);
    expect(ldrOhms(1)).toBeGreaterThan(70000);
    expect(ldrOhms(1000)).toBeLessThan(600);
  });

  it('with 10 kΩ: dark at moonlight, light at dusk, flat by 100 lux', () => {
    expect(ldrReading(0.2, 10000)).toEqual({
      mv: 146,
      flat: false,
      dark: true,
    });
    expect(ldrReading(5, 10000)).toEqual({
      mv: 1008,
      flat: false,
      dark: false,
    });
    expect(ldrReading(10, 10000).mv).toBe(1375);
    expect(ldrReading(100, 10000).flat).toBe(true);
  });

  it('with 1 kΩ it tells an office from daylight but calls dusk dark', () => {
    expect(ldrReading(1000, 1000).mv).toBe(2119);
    expect(ldrReading(1000, 1000).flat).toBe(false);
    expect(ldrReading(10000, 1000).flat).toBe(true);
    expect(ldrReading(10, 1000).dark).toBe(true);
  });

  it('with 100 kΩ everything past dusk reads the same', () => {
    expect(ldrReading(5, 100000).flat).toBe(true);
    expect(ldrReading(0.2, 100000).flat).toBe(false);
  });

  it('the BH1750 reports lux, nothing below 1, and tops out at 54,612', () => {
    expect(bh1750Reading(150).lux).toBe(150);
    expect(bh1750Reading(0.5).lux).toBe(0);
    expect(bh1750Reading(0.5).belowOne).toBe(true);
    expect(bh1750Reading(100000).lux).toBe(54612);
    expect(bh1750Reading(100000).saturated).toBe(true);
    expect(bh1750Reading(54000).saturated).toBe(false);
  });

  it('the slider spans 0.1 to 100,000 lux, ten times per 100 steps', () => {
    expect(luxFromSlider(0)).toBeCloseTo(0.1);
    expect(luxFromSlider(300)).toBeCloseTo(100);
    expect(luxFromSlider(600)).toBeCloseTo(100000);
    expect(sliderFromLux(150)).toBe(318);
    for (const l of LIGHT_LEVELS) expect(Math.abs(luxFromSlider(sliderFromLux(l.lux)) / l.lux - 1), l.label).toBeLessThan(0.03);
  });

  it('labels', () => {
    expect(formatLux(0.2)).toBe('0.2');
    expect(formatLux(54612)).toBe('54,612');
    expect(ohmsLabel(10000)).toBe('10 kΩ');
    expect(ohmsLabel(1000)).toBe('1 kΩ');
    expect(ohmsLabel(100000)).toBe('100 kΩ');
  });

  it('the sketch reads the ADC in millivolts and the BH1750 over I²C', () => {
    for (const s of ['analogReadMilliVolts(LDR_PIN)', 'LDR_PIN = 3', 'Wire.begin(5, 6)', 'now - lastRead < 1000']) expect(LIGHT_SKETCH).toContain(s);
    expect(LIGHT_SKETCH).not.toContain(String.fromCharCode(92));
  });
});
