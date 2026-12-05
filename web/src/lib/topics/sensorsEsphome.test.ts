import { describe, expect, it } from 'vitest';
import {
  BASE_YAML,
  ESPHOME_SENSORS,
  binaryState,
  binaryVerdict,
  entitiesFor,
  entityState,
  i2cResult,
  sensorYaml,
  type GpioSensor,
} from './sensorsEsphome';
import { TOPIC_GUIDES } from '../guides';

describe('ESPHome to Home Assistant (#0775)', () => {
  it('the base YAML is the SuperMini’s, with api, ota and wifi', () => {
    for (const s of ['variant: esp32c3', 'encryption:', '- platform: esphome', '!secret wifi_ssid', 'name: desk-sensor']) expect(BASE_YAML).toContain(s);
    expect(BASE_YAML).not.toContain('board:');
  });

  it('a door switch: pull-up, device_class door, not inverted', () => {
    const y = sensorYaml('reed', { inverted: false, yamlAddress: null });
    for (const s of ['platform: gpio', 'number: GPIO4', 'pullup: true', 'device_class: door', 'inverted: false']) expect(y).toContain(s);
  });

  it('a motion sensor has no pull-up', () => {
    const y = sensorYaml('pir', { inverted: false, yamlAddress: null });
    expect(y).toContain('device_class: motion');
    expect(y).not.toContain('pullup');
  });

  it('an I²C sensor on GPIO5 and GPIO6, the address line only when given', () => {
    const y = sensorYaml('bme280', { inverted: false, yamlAddress: 0x76 });
    for (const s of ['sda: GPIO5', 'scl: GPIO6', 'platform: bme280_i2c', 'address: 0x76']) expect(y).toContain(s);
    expect(sensorYaml('bme280', { inverted: false, yamlAddress: null })).not.toContain('address:');
    const b = sensorYaml('bh1750', { inverted: false, yamlAddress: 0x23 });
    expect(b).toContain('platform: bh1750');
    expect(b).toContain('name: "Light level"');
  });

  it('entity ids', () => {
    expect(entitiesFor('reed')[0].entityId).toBe('binary_sensor.desk_sensor_front_door');
    expect(entitiesFor('bme280').map((e) => e.entityId)).toEqual([
      'sensor.desk_sensor_temperature',
      'sensor.desk_sensor_humidity',
      'sensor.desk_sensor_pressure',
    ]);
    expect(entitiesFor('bh1750')[0].entityId).toBe('sensor.desk_sensor_light_level');
  });

  it('pin levels and states the right way round', () => {
    expect(binaryState('reed', true, false)).toEqual({ level: 'HIGH', on: true, shown: 'Open' });
    expect(binaryState('reed', false, false)).toMatchObject({ level: 'LOW', shown: 'Closed' });
    expect(binaryState('button', true, true)).toMatchObject({ level: 'LOW', on: true });
    expect(binaryState('pir', true, false).shown).toBe('Detected');
    expect(binaryState('pir', false, false).shown).toBe('Clear');
  });

  it('the wrong inverted makes the state backwards', () => {
    expect(binaryState('reed', false, true).shown).toBe('Open');
    const v = binaryVerdict('reed', true);
    expect(v.ok).toBe(false);
    expect(v.text).toContain('Set inverted: false');
    expect(binaryVerdict('button', false).text).toContain('Set inverted: true');
    for (const s of ESPHOME_SENSORS.filter((x): x is GpioSensor => x.kind === 'gpio')) expect(binaryVerdict(s.id, s.correctInverted).ok).toBe(true);
  });

  it('the BME280: 0x76 board, ESPHome’s 0x77 default', () => {
    expect(i2cResult('bme280', false, 0x76).ok).toBe(true);
    const r = i2cResult('bme280', false, null);
    expect(r.ok).toBe(false);
    expect(r.asked).toBe(0x77);
    expect(r.text).toContain('its default when the address: line is left out');
    expect(r.text).toContain('Set address: 0x76');
    expect(i2cResult('bme280', true, null).ok).toBe(true);
  });

  it('the BH1750 default matches the board until ADDR is high', () => {
    expect(i2cResult('bh1750', false, null).ok).toBe(true);
    const r = i2cResult('bh1750', true, null);
    expect(r.ok).toBe(false);
    expect(r.text).toContain('0x5C');
  });

  it('every sensor links the Sensors guide that wires it, by its catalog title (#0778)', () => {
    const want: Record<string, string> = {
      reed: 'sensors-reed-switch',
      button: 'sensors-pull-up-resistors',
      pir: 'sensors-pir-motion',
      bme280: 'sensors-temperature-humidity',
      bh1750: 'sensors-light-level',
    };
    for (const s of ESPHOME_SENSORS) {
      expect(s.guide.slug, s.id).toBe(want[s.id]);
      const g = TOPIC_GUIDES.find((t) => t.slug === s.guide.slug);
      expect(g?.set, s.id).toBe('sensors');
      expect(g?.title, s.id).toBe(s.guide.title);
    }
  });

  it('no reading is ever a temperature', () => {
    const allowed = ['Open', 'Closed', 'On', 'Off', 'Detected', 'Clear', 'Updates every 60 s', 'Unknown'];
    for (const s of ESPHOME_SENSORS)
      for (const active of [false, true])
        for (const inverted of [false, true])
          for (const jumperBridged of [false, true])
            for (const yamlAddress of [null, 0x23, 0x5c, 0x76, 0x77])
              expect(allowed).toContain(entityState(s.id, { active, inverted, jumperBridged, yamlAddress }));
  });
});
