// Temperature and humidity guide (#0774): what a DHT22, SHT31 or BME280
// reports, how closely, and how much a warm board beside it adds. Plain
// functions: no DOM, no timers, no Math.random. Accuracy figures are the
// makers' typical values; the board-heat offsets are this guide's simulation.
import type { TempUnit } from '../temperature';

export type ClimateSensorId = 'dht22' | 'sht31' | 'bme280';
export type Placement = 'touching' | 'beside' | 'away';

export interface ClimateSensor {
  id: ClimateSensorId;
  label: string;
  bus: string;
  measures: string;
  tempAccC: number;
  rhAcc: number;
  pressureAccHpa: number | null;
  speed: string;
  address: string | null;
  wiring: string[];
  libDeps: string;
}

const I2C_WIRING = ['VIN or VCC to 3V3', 'GND to GND', 'SDA to GPIO 5', 'SCL to GPIO 6'];

export const SENSORS: readonly ClimateSensor[] = [
  {
    id: 'dht22',
    label: 'DHT22 (AM2302)',
    bus: 'One data wire, with its own timing',
    measures: 'Temperature and humidity',
    tempAccC: 0.5,
    rhAcc: 2,
    pressureAccHpa: null,
    speed: 'A new reading every 2 seconds at most',
    address: null,
    wiring: [
      '+ (VCC) to 3V3',
      'OUT (DATA) to GPIO 10',
      '− (GND) to GND',
      'A bare 4-pin DHT22 also needs a 10 kΩ resistor from DATA to 3V3; the 3-pin modules have one on board.',
    ],
    libDeps: 'lib_deps = adafruit/DHT sensor library',
  },
  {
    id: 'sht31',
    label: 'SHT31',
    bus: 'I²C',
    measures: 'Temperature and humidity',
    tempAccC: 0.2,
    rhAcc: 2,
    pressureAccHpa: null,
    speed: 'A reading takes about 15 milliseconds',
    address: '0x44, or 0x45 with ADDR high',
    wiring: I2C_WIRING,
    libDeps: 'lib_deps = adafruit/Adafruit SHT31 Library',
  },
  {
    id: 'bme280',
    label: 'BME280',
    bus: 'I²C',
    measures: 'Temperature, humidity and air pressure',
    tempAccC: 1,
    rhAcc: 3,
    pressureAccHpa: 1,
    speed: 'Humidity catches up with a change in about a second',
    address: '0x76 or 0x77, set by the SDO pin',
    wiring: I2C_WIRING,
    libDeps: 'lib_deps = adafruit/Adafruit BME280 Library',
  },
];

export function sensorById(id: ClimateSensorId): ClimateSensor {
  return SENSORS.find((s) => s.id === id)!;
}

export const PLACEMENTS: readonly { id: Placement; label: string }[] = [
  { id: 'touching', label: 'Touching the board' },
  { id: 'beside', label: 'A few centimeters away' },
  { id: 'away', label: 'On wires, a hand’s width away' },
];

// What the board adds, in degrees C: [WiFi off, WiFi on]. Simulated.
export const BOARD_HEAT_C: Record<Placement, readonly [number, number]> = {
  touching: [1.5, 3],
  beside: [0.5, 1],
  away: [0, 0],
};

export function boardHeatC(p: Placement, wifi: boolean): number {
  return BOARD_HEAT_C[p][wifi ? 1 : 0];
}

// Saturation vapour pressure in hPa (Magnus formula, constants 6.112, 17.62, 243.12).
export function saturationHpa(c: number): number {
  return 6.112 * Math.exp((17.62 * c) / (243.12 + c));
}

// The same air warmed by extraC holds the same water, so it reads a lower RH.
export function warmedRh(roomC: number, rh: number, extraC: number): number {
  return (rh * saturationHpa(roomC)) / saturationHpa(roomC + extraC);
}

export interface ClimateReading {
  tempC: number;
  rh: number;
  pressureHpa: number | null;
  extraC: number;
  verdict: 'good' | 'off';
}

export function climateReading(id: ClimateSensorId, roomC: number, rh: number, p: Placement, wifi: boolean, pressureHpa = 1013): ClimateReading {
  const s = sensorById(id);
  const extraC = boardHeatC(p, wifi);
  return {
    tempC: roomC + extraC,
    rh: warmedRh(roomC, rh, extraC),
    pressureHpa: s.pressureAccHpa === null ? null : pressureHpa,
    extraC,
    verdict: extraC > s.tempAccC ? 'off' : 'good',
  };
}

// A temperature difference in the visitor's unit, in words: a difference
// converts by 1.8 only, without the +32 an absolute temperature needs.
export function formatDelta(c: number, unit: TempUnit): string {
  const v = Math.round((unit === 'F' ? c * 1.8 : c) * 10) / 10;
  return `${v} ${v === 1 ? 'degree' : 'degrees'} ${unit}`;
}

export const BME280_SKETCH = `#include <Arduino.h>
#include <Wire.h>
#include <Adafruit_BME280.h>

Adafruit_BME280 bme;
const uint32_t EVERY_MS = 60000;  // once a minute keeps the sensor cool
uint32_t lastRead = 0;
bool first = true;

void setup() {
  Serial.begin(115200);
  Wire.begin(5, 6);  // SDA, SCL
  if (!bme.begin(0x76)) {  // try 0x77 if this fails
    Serial.println("No BME280 at 0x76: check the wiring and the address");
  }
  bme.setSampling(Adafruit_BME280::MODE_FORCED,
                  Adafruit_BME280::SAMPLING_X1,  // temperature
                  Adafruit_BME280::SAMPLING_X1,  // pressure
                  Adafruit_BME280::SAMPLING_X1,  // humidity
                  Adafruit_BME280::FILTER_OFF);
}

void loop() {
  uint32_t now = millis();
  if (!first && now - lastRead < EVERY_MS) return;
  first = false;
  lastRead = now;
  bme.takeForcedMeasurement();  // one reading, then the sensor sleeps
  Serial.print(bme.readTemperature(), 1);  // Celsius
  Serial.print(" C, ");
  Serial.print(bme.readHumidity(), 0);
  Serial.print(" %RH, ");
  Serial.print(bme.readPressure() / 100.0F, 0);
  Serial.println(" hPa");
}`;
