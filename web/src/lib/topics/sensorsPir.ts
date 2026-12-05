// PIR motion guide (#0774): an HC-SR501 in a room over two minutes, a second
// at a time. Plain functions: no DOM, no timers, no Math.random. The scene and
// the warm-up false triggers are this guide's simulation.

export type Jumper = 'H' | 'L';
export type PirThing = 'person' | 'cat' | 'heater' | 'sun';
export type TriggerSource = PirThing | 'warm-up';

export interface PirSettings {
  rangeM: number;
  holdS: number;
  jumper: Jumper;
  justPowered: boolean;
}

export const DURATION_S = 120;
export const WARM_UP_S = 60;
export const BLOCK_S = 3; // after the output drops it ignores triggers for a few seconds
export const RANGE_MIN_M = 3;
export const RANGE_MAX_M = 7;
export const HOLD_STEPS = [5, 10, 20, 30, 60, 120, 300] as const;
export const WARM_UP_FALSE = [6, 22] as const;

export const START: PirSettings = {
  rangeM: 5,
  holdS: 5,
  jumper: 'H',
  justPowered: false,
};

export interface PirScene {
  id: PirThing;
  label: string;
  times: readonly number[];
  distanceM: number;
  reach: number; // fraction of the set range at which it is seen
  wanted: boolean;
}

export const SCENES: readonly PirScene[] = [
  {
    id: 'person',
    label: 'A person walks around the room',
    times: [15, 17, 19, 21, 23, 25, 27, 29, 31, 33, 35],
    distanceM: 3,
    reach: 1,
    wanted: true,
  },
  {
    id: 'cat',
    label: 'A cat walks past',
    times: [55, 57],
    distanceM: 2.5,
    reach: 0.5,
    wanted: false,
  },
  {
    id: 'heater',
    label: 'A heater switches on',
    times: [75],
    distanceM: 4,
    reach: 1,
    wanted: false,
  },
  {
    id: 'sun',
    label: 'Sun moves across the floor',
    times: [95, 100],
    distanceM: 6,
    reach: 1,
    wanted: false,
  },
];

export const SOURCE_LABEL: Record<TriggerSource, string> = {
  person: 'the person',
  cat: 'the cat',
  heater: 'the heater',
  sun: 'the sun',
  'warm-up': 'warm-up',
};

export function seen(scene: PirScene, rangeM: number): boolean {
  return scene.distanceM <= rangeM * scene.reach;
}

export function holdLabel(s: number): string {
  return s < 60 ? `${s} s` : `${s / 60} min`;
}

export interface Trigger {
  t: number;
  source: TriggerSource;
  wanted: boolean;
}

export interface Pulse {
  start: number;
  end: number;
  wanted: boolean;
}

export interface PirResult {
  high: boolean[];
  pulses: Pulse[];
  triggers: Trigger[];
  ignored: Trigger[];
}

export function simulatePir(s: PirSettings, on: readonly PirThing[]): PirResult {
  const at = new Map<number, Trigger[]>();
  const add = (tr: Trigger) => at.set(tr.t, [...(at.get(tr.t) ?? []), tr]);
  for (const sc of SCENES) if (on.includes(sc.id) && seen(sc, s.rangeM)) for (const t of sc.times) add({ t, source: sc.id, wanted: sc.wanted });
  if (s.justPowered) for (const t of WARM_UP_FALSE) add({ t, source: 'warm-up', wanted: false });

  const high: boolean[] = [];
  const pulses: Pulse[] = [];
  const triggers: Trigger[] = [];
  const ignored: Trigger[] = [];
  let isHigh = false;
  let until = 0;
  let blockedUntil = 0;
  let start = 0;
  let wanted = false;
  for (let t = 0; t < DURATION_S; t++) {
    if (isHigh && t >= until) {
      isHigh = false;
      pulses.push({ start, end: t, wanted });
      blockedUntil = t + BLOCK_S;
    }
    for (const tr of at.get(t) ?? []) {
      if (!isHigh && t >= blockedUntil) {
        isHigh = true;
        start = t;
        until = t + s.holdS;
        wanted = tr.wanted;
        triggers.push(tr);
      } else if (isHigh && s.jumper === 'H') {
        until = t + s.holdS;
        triggers.push(tr);
      } else ignored.push(tr);
    }
    high.push(isHigh);
  }
  if (isHigh) pulses.push({ start, end: DURATION_S, wanted });
  return { high, pulses, triggers, ignored };
}

export function pirVerdict(r: PirResult): { title: string; detail: string } {
  const n = r.pulses.length;
  const bad = r.pulses.filter((p) => !p.wanted).length;
  if (n === 0)
    return {
      title: 'Quiet',
      detail: 'The output stayed low for the whole two minutes.',
    };
  const times = n === 1 ? 'once' : `${n} times`;
  if (bad === 0)
    return {
      title: 'Motion seen',
      detail: `The output went high ${times}, every time for the person.`,
    };
  const from = [...new Set(r.triggers.filter((t) => !t.wanted).map((t) => SOURCE_LABEL[t.source]))].join(', ');
  return {
    title: bad === 1 ? '1 false trigger' : `${bad} false triggers`,
    detail: `The output went high ${times}. Not for a person: ${from}.`,
  };
}

export const PIR_SKETCH = `#include <Arduino.h>

const int PIR_PIN = 7;  // not 2, 8 or 9: the chip reads those at reset
const int LED_PIN = 8;  // the SuperMini's LED, lit when the pin is LOW
const uint32_t WARM_UP_MS = 60000;
uint32_t bootMs = 0;
bool warm = false;
int last = LOW;

void setup() {
  Serial.begin(115200);
  pinMode(PIR_PIN, INPUT);
  pinMode(LED_PIN, OUTPUT);
  digitalWrite(LED_PIN, HIGH);  // LED off
  bootMs = millis();
}

void loop() {
  if (!warm) {
    if (millis() - bootMs < WARM_UP_MS) return;  // let it settle for a minute
    warm = true;
    Serial.println("Ready");
  }
  int now = digitalRead(PIR_PIN);
  if (now == last) return;
  last = now;
  digitalWrite(LED_PIN, now == HIGH ? LOW : HIGH);
  Serial.println(now == HIGH ? "Motion" : "Quiet");
}`;
