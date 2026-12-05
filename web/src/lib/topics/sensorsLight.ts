// Light level guide (#0774): a photoresistor in a divider read by the ADC,
// beside a BH1750 that reports lux. Plain functions. The photoresistor is a
// GL5528-like part (8 to 20 kΩ at 10 lux, gamma about 0.7); the values are
// typical, and real parts vary.

export const SUPPLY_MV = 3300;
export const ADC_TOP_MV = 2500; // the analog input guide: tracks up to about 2.5 V
export const LDR_R10_OHMS = 14000;
export const LDR_GAMMA = 0.7;
export const DARK_MV = 500;
export const FIXED_RESISTORS = [1000, 10000, 100000] as const;
export const BH1750_MAX_COUNT = 65535;
export const BH1750_MAX_LUX = 54612; // 65535 / 1.2, at the default setting

export const LIGHT_LEVELS: readonly { label: string; lux: number }[] = [
  { label: 'Moonlight', lux: 0.2 },
  { label: 'Dusk', lux: 5 },
  { label: 'Living room', lux: 150 },
  { label: 'Office', lux: 500 },
  { label: 'Cloudy day outside', lux: 10000 },
  { label: 'Direct sun', lux: 100000 },
];

// Slider 0 to 600 maps to 0.1 to 100,000 lux, a tenfold step every 100.
export function luxFromSlider(p: number): number {
  return 10 ** (p / 100 - 1);
}
export function sliderFromLux(lux: number): number {
  return Math.round((Math.log10(lux) + 1) * 100);
}

export function ldrOhms(lux: number): number {
  return LDR_R10_OHMS * (lux / 10) ** -LDR_GAMMA;
}

// Photoresistor from 3V3 to the pin, fixed resistor from the pin to GND.
export function dividerMv(lux: number, fixedOhms: number): number {
  return Math.round((SUPPLY_MV * fixedOhms) / (fixedOhms + ldrOhms(lux)));
}

export interface LdrReading {
  mv: number;
  flat: boolean; // above what the ADC tracks
  dark: boolean;
}
export function ldrReading(lux: number, fixedOhms: number): LdrReading {
  const mv = dividerMv(lux, fixedOhms);
  return { mv, flat: mv > ADC_TOP_MV, dark: mv < DARK_MV };
}

export interface Bh1750Reading {
  lux: number;
  saturated: boolean;
  belowOne: boolean;
}
export function bh1750Reading(lux: number): Bh1750Reading {
  const count = Math.min(Math.floor(lux * 1.2), BH1750_MAX_COUNT);
  return {
    lux: Math.floor(count / 1.2),
    saturated: count === BH1750_MAX_COUNT,
    belowOne: lux < 1,
  };
}

export function formatLux(lux: number): string {
  return lux < 10 ? String(Math.round(lux * 10) / 10) : Math.round(lux).toLocaleString('en-US');
}

export function ohmsLabel(o: number): string {
  return o >= 1000 ? `${o / 1000} kΩ` : `${o} Ω`;
}

export const LIGHT_SKETCH = `#include <Arduino.h>
#include <Wire.h>
#include <BH1750.h>

const int LDR_PIN = 3;     // analog: GPIO 0 to 4
const int DARK_MV = 500;   // find yours by testing in place
BH1750 meter;              // ADDR to GND or unconnected: address 0x23
uint32_t lastRead = 0;

void setup() {
  Serial.begin(115200);
  Wire.begin(5, 6);  // SDA, SCL
  if (!meter.begin()) Serial.println("No BH1750: check the wiring");
}

void loop() {
  uint32_t now = millis();
  if (now - lastRead < 1000) return;
  lastRead = now;
  int mv = analogReadMilliVolts(LDR_PIN);
  Serial.print(mv < DARK_MV ? "dark, " : "light, ");
  Serial.print(mv);
  Serial.print(" mV; BH1750: ");
  Serial.print(meter.readLightLevel(), 0);
  Serial.println(" lx");
}`;

export const LIGHT_LIB_DEPS = 'lib_deps = claws/BH1750';
