// Reed switch guide (#0774): a door, a magnet, a reed switch on a pin with
// INPUT_PULLUP. Plain functions. The 12 and 16 mm reach is this simulated
// switch and magnet; a real pair's reach is on its datasheet.

export type ReedKind = 'no' | 'nc';
export type MagnetState = 'held' | 'edge' | 'released';
export type Contact = 'closed' | 'open' | 'flickering';
export type PinLevel = 'LOW' | 'HIGH' | 'LOW and HIGH';
export type DoorRead = 'shut' | 'open' | 'unsure';

export const PULL_IN_MM = 12; // closes up to here
export const RELEASE_MM = 16; // lets go past here; between the two it flickers

export const REED_KINDS: readonly {
  id: ReedKind;
  label: string;
  note: string;
}[] = [
  { id: 'no', label: 'Normally open', note: 'Closes when the magnet is near.' },
  {
    id: 'nc',
    label: 'Normally closed',
    note: 'Opens when the magnet is near.',
  },
];

export function magnetState(gapMm: number): MagnetState {
  return gapMm <= PULL_IN_MM ? 'held' : gapMm <= RELEASE_MM ? 'edge' : 'released';
}

export function contact(kind: ReedKind, m: MagnetState): Contact {
  if (m === 'edge') return 'flickering';
  return (kind === 'no') === (m === 'held') ? 'closed' : 'open';
}

export function pinLevel(c: Contact, wireCut: boolean): PinLevel {
  if (wireCut) return 'HIGH';
  return c === 'closed' ? 'LOW' : c === 'open' ? 'HIGH' : 'LOW and HIGH';
}

// The sketch for each kind: LOW means shut for normally open, HIGH for normally closed.
export function sketchSays(kind: ReedKind, level: PinLevel): DoorRead {
  if (level === 'LOW and HIGH') return 'unsure';
  return level === (kind === 'no' ? 'LOW' : 'HIGH') ? 'shut' : 'open';
}

export interface DoorState {
  gapMm: number;
  magnet: MagnetState;
  contact: Contact;
  pin: PinLevel;
  says: DoorRead;
  message: string;
}

export function door(kind: ReedKind, shutGapMm: number, openMm: number, wireCut: boolean): DoorState {
  const gapMm = shutGapMm + openMm;
  const magnet = magnetState(gapMm);
  const c = contact(kind, magnet);
  const pin = pinLevel(c, wireCut);
  const says = sketchSays(kind, pin);
  let message: string;
  if (wireCut)
    message =
      kind === 'no'
        ? 'The wire is cut, so the pull-up holds the pin HIGH: the same as an open door, so you notice.'
        : 'The wire is cut, so the pull-up holds the pin HIGH: the same as a shut door. You would never know.';
  else if (says === 'unsure') message = 'The magnet is at the edge of its reach, so the switch flickers as the door rattles. Mount the magnet closer.';
  else if (says === 'shut' && openMm > 0) message = `Reads shut, though the door is open ${openMm} mm: the magnet still reaches.`;
  else message = says === 'shut' ? 'The door is shut.' : 'The door is open.';
  return { gapMm, magnet, contact: c, pin, says, message };
}

export function mountAdvice(shutGapMm: number): {
  level: 'good' | 'tight' | 'far';
  text: string;
} {
  if (shutGapMm <= PULL_IN_MM / 2)
    return {
      level: 'good',
      text: 'Good: well inside its reach, so a door that sags still reads shut.',
    };
  if (shutGapMm <= PULL_IN_MM)
    return {
      level: 'tight',
      text: 'Works, but near the edge: a little sag and it flickers.',
    };
  return {
    level: 'far',
    text: 'Too far apart: the switch never closes properly. Mount them closer.',
  };
}

export const REED_SKETCH = `#include <Arduino.h>

const int REED_PIN = 10;  // not 9: a switch holding it low at reset starts download mode
int last = -1;

void setup() {
  Serial.begin(115200);
  pinMode(REED_PIN, INPUT_PULLUP);  // HIGH until the switch pulls it to GND
}

void loop() {
  int level = digitalRead(REED_PIN);
  if (level == last) return;
  last = level;
  // A normally open switch is closed (LOW) while the magnet is beside it
  Serial.println(level == LOW ? "Door shut" : "Door open");
}`;
