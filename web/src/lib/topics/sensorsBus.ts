// Sensors on an ESP32-C3 (#0773): what an I²C scanner finds on a bus of
// breakout boards, including an address clash, and whether a 5 V sensor's
// output can go straight into a 3.3 V pin, needs a divider or a level shifter.
// Plain functions: no DOM, no timers, no Math.random.

export interface Breakout {
  id: string;
  label: string;
  chip: string;
  addresses: readonly [number, number];
  jumper: string;
}
export const BREAKOUTS: readonly Breakout[] = [
  { id: 'temp', label: 'Temperature sensor', chip: 'BME280', addresses: [0x76, 0x77], jumper: 'SDO jumper' },
  { id: 'temp2', label: 'Second temperature sensor', chip: 'BME280', addresses: [0x76, 0x77], jumper: 'SDO jumper' },
  { id: 'light', label: 'Light sensor', chip: 'BH1750', addresses: [0x23, 0x5c], jumper: 'ADDR pin' },
  { id: 'oled', label: 'OLED screen', chip: 'SSD1306', addresses: [0x3c, 0x3d], jumper: 'address jumper' },
];
export const BOARD_PULLUP_KOHM = 4.7;

/** alt: the address jumper is bridged. */
export interface OnBus {
  id: string;
  alt: boolean;
}

export function hex(n: number): string {
  return '0x' + n.toString(16).toUpperCase().padStart(2, '0');
}

function breakout(id: string): Breakout {
  const b = BREAKOUTS.find((x) => x.id === id);
  if (!b) throw new Error(`sensorsBus: unknown board ${id}`);
  return b;
}

export function addressOf(b: OnBus): number {
  return breakout(b.id).addresses[b.alt ? 1 : 0];
}

export function scan(bus: readonly OnBus[], pullups: boolean): { lines: string[]; found: number[]; clashes: number[] } {
  if (!pullups || bus.length === 0) return { lines: ['0 device(s) found'], found: [], clashes: [] };
  const counts = new Map<number, number>();
  for (const b of bus) counts.set(addressOf(b), (counts.get(addressOf(b)) ?? 0) + 1);
  const found = [...counts.keys()].sort((a, b) => a - b);
  const clashes = found.filter((a) => (counts.get(a) ?? 0) > 1);
  const lines = found.map((a) => `Found a device at ${hex(a)}`);
  lines.push(`${found.length} device(s) found`);
  return { lines, found, clashes };
}

export function busVerdict(bus: readonly OnBus[], pullups: boolean): { ok: boolean; text: string } {
  if (bus.length === 0) return { ok: false, text: 'Nothing on the bus yet. Add a board.' };
  if (!pullups) return { ok: false, text: 'Without pull-ups, SDA and SCL never get back up to 3.3 V, so nothing answers.' };
  const { found, clashes } = scan(bus, pullups);
  if (clashes.length > 0) {
    const a = clashes[0];
    const b = bus.find((x) => addressOf(x) === a)!;
    return {
      ok: false,
      text: `Two boards answer at ${hex(a)}. The scanner lists it once, and their readings come out garbled. Bridge one board’s ${breakout(b.id).jumper}.`,
    };
  }
  return { ok: true, text: `${found.length === 1 ? 'One board' : `${found.length} boards`}, each at its own address.` };
}

/** Each board's pull-up in parallel, in kΩ; 0 boards gives Infinity. */
export function parallelKohm(n: number, each = BOARD_PULLUP_KOHM): number {
  return n === 0 ? Infinity : each / n;
}

export const SCANNER_SKETCH = `#include <Wire.h>

void setup() {
  Serial.begin(115200);
  delay(2000);                 // give the Serial Monitor time to connect
  Wire.begin(5, 6);            // SDA on GPIO 5, SCL on GPIO 6
  int found = 0;
  for (uint8_t addr = 1; addr < 127; addr++) {
    Wire.beginTransmission(addr);
    if (Wire.endTransmission() == 0) {
      Serial.printf("Found a device at 0x%02X\\n", addr);
      found++;
    }
  }
  Serial.printf("%d device(s) found\\n", found);
}

void loop() {}`;

// Level shifting

export type Supply = 3.3 | 5;
export type Output = 'push-pull' | 'regulated' | 'open-drain' | 'i2c' | 'analog';
export const OUTPUTS: readonly { id: Output; label: string }[] = [
  { id: 'push-pull', label: 'Digital, drives its own supply' },
  { id: 'regulated', label: 'Digital, 3.3 V from its own regulator' },
  { id: 'open-drain', label: 'Open-drain (only pulls low)' },
  { id: 'i2c', label: 'I²C' },
  { id: 'analog', label: 'Analog, up to its supply' },
];
export type Fix = 'direct' | 'divider' | 'shifter';
export const PRESETS: readonly { id: string; label: string; supply: Supply; output: Output }[] = [
  { id: 'hcsr04', label: 'HC-SR04 distance sensor', supply: 5, output: 'push-pull' },
  { id: 'pir', label: 'HC-SR501 motion sensor', supply: 5, output: 'regulated' },
  { id: 'hall', label: 'Hall sensor, open-drain', supply: 5, output: 'open-drain' },
  { id: 'i2c5', label: '5 V I²C board', supply: 5, output: 'i2c' },
  { id: 'soil', label: 'Analog soil sensor on 5 V', supply: 5, output: 'analog' },
  { id: 'bme', label: 'BME280 board on 3.3 V', supply: 3.3, output: 'i2c' },
];

/** What reaches the pin with no fix. */
export function pinVoltsUnfixed(supply: Supply, output: Output): number {
  return output === 'regulated' || output === 'open-drain' ? 3.3 : supply;
}

export function dividerOut(vin: number, r1k: number, r2k: number): number {
  return (vin * r2k) / (r1k + r2k);
}

/** pinVolts is what reaches the pin with the fix in place. */
export function classify(supply: Supply, output: Output): { fix: Fix; pinVolts: number; title: string; text: string } {
  if (supply === 3.3)
    return { fix: 'direct', pinVolts: 3.3, title: 'Safe: wire it straight in', text: 'Powered from 3.3 V, its output never goes above 3.3 V.' };
  const over = `Straight in, the pin would see ${pinVoltsUnfixed(supply, output).toFixed(1)} V.`;
  switch (output) {
    case 'regulated':
      return { fix: 'direct', pinVolts: 3.3, title: 'Safe: its output is already 3.3 V', text: 'It runs on 5 V but its own regulator sends a 3.3 V signal, so wire the output straight to the pin.' };
    case 'open-drain':
      return {
        fix: 'direct',
        pinVolts: 3.3,
        title: 'Safe, with the pull-up to 3.3 V',
        text: 'It only ever pulls the line low. Use INPUT_PULLUP or a resistor to 3V3, never to 5V, and the pin never sees more than 3.3 V.',
      };
    case 'push-pull':
      return {
        fix: 'divider',
        pinVolts: dividerOut(5, 10, 20),
        title: 'Needs a divider: 10 kΩ and 20 kΩ',
        text: `${over} 10 kΩ from the sensor to the pin and 20 kΩ from the pin to ground bring 5 V down to 3.3 V.`,
      };
    case 'analog':
      return {
        fix: 'divider',
        pinVolts: dividerOut(5, 10, 10),
        title: 'Needs a divider: two 10 kΩ',
        text: `${over} Two 10 kΩ resistors halve 5 V to 2.5 V, the top of the ADC’s calibrated range; double the reading in code.`,
      };
    case 'i2c':
      return {
        fix: 'shifter',
        pinVolts: 3.3,
        title: 'Needs a level shifter',
        text: `${over} I²C sends data both ways, so use a MOSFET level shifter: LV to 3.3 V, HV to 5 V, SDA and SCL through two channels.`,
      };
  }
}
