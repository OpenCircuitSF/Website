// From a sensor on your desk to Home Assistant with ESPHome (#0775): the YAML
// an ESP32-C3 SuperMini needs for one sensor, the entity Home Assistant makes
// from it, and the two mistakes that bite first (inverted: the wrong way round,
// and an I²C address that isn't the board's). Sources: esphome.io's esp32,
// api, ota, binary_sensor/gpio, i2c, sensor/bme280 and sensor/bh1750 pages.
// Plain functions: no DOM, no timers. No readings are shown; temperatures stay
// out (tempLiterals guard).

export type EsphomeSensorId = 'reed' | 'button' | 'pir' | 'bme280' | 'bh1750';
export type GpioId = 'reed' | 'button' | 'pir';
export type I2cId = 'bme280' | 'bh1750';

/** The guide in the Sensors set that covers wiring this sensor (#0778). */
export interface SensorGuide {
  slug: string;
  title: string;
}

export interface GpioSensor {
  id: GpioId;
  kind: 'gpio';
  label: string;
  guide: SensorGuide;
  entityName: string;
  pullup: boolean;
  correctInverted: boolean;
  deviceClass: 'door' | 'motion' | null;
  action: string; // the toggle's label when idle
  undo: string; // the toggle's label when active
}
export interface I2cSensor {
  id: I2cId;
  kind: 'i2c';
  label: string;
  guide: SensorGuide;
  platform: string;
  addresses: readonly [number, number];
  esphomeDefault: number;
  jumper: string;
}

export const ESPHOME_SENSORS: readonly (GpioSensor | I2cSensor)[] = [
  { id: 'reed', kind: 'gpio', label: 'Door switch (reed switch)', guide: { slug: 'sensors-reed-switch', title: 'Is the door open? Reed switches and magnets' }, entityName: 'Front door', pullup: true, correctInverted: false, deviceClass: 'door', action: 'Open the door', undo: 'Close the door' },
  { id: 'button', kind: 'gpio', label: 'Push button', guide: { slug: 'sensors-pull-up-resistors', title: 'Why an unconnected pin reads random values: pull-up and pull-down resistors' }, entityName: 'Button', pullup: true, correctInverted: true, deviceClass: null, action: 'Press the button', undo: 'Release the button' },
  { id: 'pir', kind: 'gpio', label: 'Motion sensor (HC-SR501)', guide: { slug: 'sensors-pir-motion', title: 'A PIR motion sensor: what it sees, and why it keeps triggering' }, entityName: 'Motion', pullup: false, correctInverted: false, deviceClass: 'motion', action: 'Walk past', undo: 'Walk away' },
  { id: 'bme280', kind: 'i2c', label: 'BME280 (temperature, humidity, pressure)', guide: { slug: 'sensors-temperature-humidity', title: 'Temperature and humidity: DHT22, SHT31 or BME280?' }, platform: 'bme280_i2c', addresses: [0x76, 0x77], esphomeDefault: 0x77, jumper: 'SDO jumper' },
  { id: 'bh1750', kind: 'i2c', label: 'BH1750 light sensor', guide: { slug: 'sensors-light-level', title: 'How much light? A photoresistor or a BH1750' }, platform: 'bh1750', addresses: [0x23, 0x5c], esphomeDefault: 0x23, jumper: 'ADDR pin to 3.3 V' },
];

export const DEVICE_NAME = 'desk-sensor';

function sensor(id: EsphomeSensorId): GpioSensor | I2cSensor {
  return ESPHOME_SENSORS.find((s) => s.id === id)!;
}
function gpio(id: GpioId): GpioSensor {
  return sensor(id) as GpioSensor;
}
function i2c(id: I2cId): I2cSensor {
  return sensor(id) as I2cSensor;
}

/** '0x' + two uppercase digits. */
export function hex(n: number): string {
  return '0x' + n.toString(16).toUpperCase().padStart(2, '0');
}

export const BASE_YAML = `esphome:
  name: desk-sensor

esp32:
  variant: esp32c3

logger:

api:
  encryption:
    key: !secret api_key   # the wizard writes a key here

ota:
  - platform: esphome

wifi:
  ssid: !secret wifi_ssid
  password: !secret wifi_password
`;

export interface YamlOpts {
  inverted: boolean;
  yamlAddress: number | null; // null: the address: line is left out
}

export function sensorYaml(id: EsphomeSensorId, opts: YamlOpts): string {
  const s = sensor(id);
  if (s.kind === 'gpio') {
    const lines = ['binary_sensor:', '  - platform: gpio', `    name: "${s.entityName}"`];
    if (s.deviceClass) lines.push(`    device_class: ${s.deviceClass}`);
    lines.push('    pin:', '      number: GPIO4', '      mode:', '        input: true');
    if (s.pullup) lines.push('        pullup: true');
    lines.push(`      inverted: ${opts.inverted}`);
    return lines.join('\n') + '\n';
  }
  const lines = ['i2c:', '  sda: GPIO5', '  scl: GPIO6', '', 'sensor:', `  - platform: ${s.platform}`];
  const addr = opts.yamlAddress !== null ? [`    address: ${hex(opts.yamlAddress)}`] : [];
  if (s.id === 'bme280') {
    lines.push(...addr, '    temperature:', '      name: "Temperature"', '    humidity:', '      name: "Humidity"', '    pressure:', '      name: "Pressure"');
  } else {
    lines.push('    name: "Light level"', ...addr);
  }
  return lines.join('\n') + '\n';
}

export function fullYaml(id: EsphomeSensorId, opts: YamlOpts): string {
  return BASE_YAML + '\n' + sensorYaml(id, opts);
}

export function entityId(domain: 'sensor' | 'binary_sensor', name: string): string {
  return `${domain}.desk_sensor_${name.toLowerCase().replace(/[^a-z0-9]+/g, '_')}`;
}

export function entitiesFor(id: EsphomeSensorId): { entityId: string; name: string }[] {
  const s = sensor(id);
  const names = s.kind === 'gpio' ? [s.entityName] : s.id === 'bme280' ? ['Temperature', 'Humidity', 'Pressure'] : ['Light level'];
  const domain = s.kind === 'gpio' ? 'binary_sensor' : 'sensor';
  return names.map((name) => ({ entityId: entityId(domain, name), name }));
}

/** reed: open door HIGH (switch apart, pull-up); button: pressed LOW; pir: motion HIGH. */
export function pinLevel(id: GpioId, active: boolean): 'HIGH' | 'LOW' {
  if (id === 'button') return active ? 'LOW' : 'HIGH';
  return active ? 'HIGH' : 'LOW';
}

export function binaryState(id: GpioId, active: boolean, inverted: boolean): { level: 'HIGH' | 'LOW'; on: boolean; shown: string } {
  const level = pinLevel(id, active);
  const on = (level === 'HIGH') !== inverted;
  const dc = gpio(id).deviceClass;
  const shown = dc === 'door' ? (on ? 'Open' : 'Closed') : dc === 'motion' ? (on ? 'Detected' : 'Clear') : on ? 'On' : 'Off';
  return { level, on, shown };
}

const VERDICTS: Record<GpioId, { ok: string; wrong: string }> = {
  reed: {
    ok: 'Right way round: Front door shows Open when the door opens and Closed when it shuts.',
    wrong: 'Backwards: Front door shows Open while the door is shut. Set inverted: false.',
  },
  button: {
    ok: 'Right way round: Button shows On while it’s pressed. The pull-up makes a press read LOW, and inverted: true flips it.',
    wrong: 'Backwards: Button shows On until you press it, because a press reads LOW. Set inverted: true.',
  },
  pir: {
    ok: 'Right way round: Motion shows Detected while someone moves in front of it.',
    wrong: 'Backwards: Motion shows Detected when nobody is there. Set inverted: false.',
  },
};

export function binaryVerdict(id: GpioId, inverted: boolean): { ok: boolean; text: string } {
  const ok = inverted === gpio(id).correctInverted;
  return { ok, text: ok ? VERDICTS[id].ok : VERDICTS[id].wrong };
}

export function i2cResult(id: I2cId, jumperBridged: boolean, yamlAddress: number | null): { ok: boolean; board: number; asked: number; text: string } {
  const s = i2c(id);
  const board = s.addresses[jumperBridged ? 1 : 0];
  const asked = yamlAddress ?? s.esphomeDefault;
  if (board === asked) return { ok: true, board, asked, text: `Found at ${hex(board)}. The entities get a new reading every 60 s.` };
  return {
    ok: false,
    board,
    asked,
    text:
      `The board answers at ${hex(board)} but ESPHome asks ${hex(asked)}` +
      (yamlAddress === null ? ', its default when the address: line is left out' : '') +
      `. The log says it can’t reach the sensor, and the entities show Unknown. Set address: ${hex(board)}.`,
  };
}

export function entityState(id: EsphomeSensorId, s: { active: boolean; inverted: boolean; jumperBridged: boolean; yamlAddress: number | null }): string {
  if (id === 'bme280' || id === 'bh1750') return i2cResult(id, s.jumperBridged, s.yamlAddress).ok ? 'Updates every 60 s' : 'Unknown';
  return binaryState(id, s.active, s.inverted).shown;
}
