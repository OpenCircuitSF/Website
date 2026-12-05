import { describe, expect, it } from 'vitest';
import { BME280_SKETCH, climateReading, formatDelta, sensorById, warmedRh } from './sensorsClimate';

const BACKSLASH = String.fromCharCode(92);

describe('temperature and humidity sensors (#0774)', () => {
  it('lists the makers’ typical accuracy for each sensor', () => {
    expect(sensorById('dht22').tempAccC).toBe(0.5);
    expect(sensorById('dht22').rhAcc).toBe(2);
    expect(sensorById('sht31').tempAccC).toBe(0.2);
    expect(sensorById('sht31').rhAcc).toBe(2);
    expect(sensorById('bme280').tempAccC).toBe(1);
    expect(sensorById('bme280').rhAcc).toBe(3);
    expect(sensorById('bme280').pressureAccHpa).toBe(1);
    expect(sensorById('dht22').pressureAccHpa).toBeNull();
    expect(sensorById('sht31').pressureAccHpa).toBeNull();
    expect(sensorById('dht22').address).toBeNull();
    expect(sensorById('sht31').address).toContain('0x44');
    expect(sensorById('sht31').address).toContain('0x45');
    expect(sensorById('bme280').address).toContain('0x76');
    expect(sensorById('bme280').address).toContain('0x77');
  });

  it('a sensor away from the board reads the room', () => {
    const r = climateReading('sht31', 21, 50, 'away', true);
    expect(r.tempC).toBe(21);
    expect(r.rh).toBe(50);
    expect(r.extraC).toBe(0);
    expect(r.verdict).toBe('good');
    expect(r.pressureHpa).toBeNull();
  });

  it('touching the board with WiFi on reads 3 degrees warm and drier', () => {
    const r = climateReading('dht22', 21, 50, 'touching', true);
    expect(r.tempC).toBe(24);
    expect(r.extraC).toBe(3);
    expect(r.verdict).toBe('off');
    expect(r.rh).toBeGreaterThan(41);
    expect(r.rh).toBeLessThan(42.5);
  });

  it('the board’s heat counts as off once it exceeds the sensor’s accuracy', () => {
    expect(climateReading('dht22', 21, 50, 'beside', false).verdict).toBe('good');
    expect(climateReading('bme280', 21, 50, 'beside', false).verdict).toBe('good');
    expect(climateReading('sht31', 21, 50, 'beside', false).verdict).toBe('off');
  });

  it('only the BME280 reports pressure', () => {
    expect(climateReading('bme280', 21, 50, 'away', false).pressureHpa).toBe(1013);
    expect(climateReading('dht22', 21, 50, 'away', false).pressureHpa).toBeNull();
  });

  it('warmedRh is unchanged with no extra heat and falls as heat rises', () => {
    expect(warmedRh(21, 50, 0)).toBeCloseTo(50);
    expect(warmedRh(21, 50, 1)).toBeLessThan(50);
    expect(warmedRh(21, 50, 1)).toBeGreaterThan(warmedRh(21, 50, 3));
  });

  it('formatDelta converts a difference without the 32', () => {
    expect(formatDelta(0.5, 'C')).toBe('0.5 degrees C');
    expect(formatDelta(0.5, 'F')).toBe('0.9 degrees F');
    expect(formatDelta(1, 'C')).toBe('1 degree C');
    expect(formatDelta(3, 'F')).toBe('5.4 degrees F');
    expect(formatDelta(0.2, 'F')).toBe('0.4 degrees F');
    expect(formatDelta(0, 'C')).toBe('0 degrees C');
  });

  it('the sketch is rollover-safe, reads once a minute and has no backslash', () => {
    for (const s of ['Wire.begin(5, 6)', 'MODE_FORCED', 'now - lastRead < EVERY_MS', '60000']) expect(BME280_SKETCH).toContain(s);
    expect(BME280_SKETCH).not.toContain(BACKSLASH);
    expect(BME280_SKETCH).not.toContain('delay(');
  });
});
