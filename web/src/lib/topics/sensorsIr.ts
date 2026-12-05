// Reading a TV remote with an IR receiver (#0775): the frames three remotes
// send, what a 38 kHz receiver module passes on to GPIO 4, and what IRremote
// prints for it. Plain functions: no DOM, no timers, no Math.random. Every
// frame is simulated; the serial lines are shaped like IRremote 4's
// printIRResultShort(), simplified. Timings follow the esp32-guidance
// skill's IR notes.

export type Level = 'HIGH' | 'LOW';
export interface Edge {
  t: number; // µs from the frame's start
  level: Level;
}
export interface RemoteButton {
  id: string;
  label: string;
  command: number;
}
export interface Remote {
  id: 'kit' | 'sony' | 'ac';
  label: string;
  protocol: 'NEC' | 'Sony' | 'PulseDistance';
  carrierKHz: number;
  address: number;
  buttons: readonly RemoteButton[];
}

export const REMOTES: readonly Remote[] = [
  {
    id: 'kit',
    label: 'Small kit remote',
    protocol: 'NEC',
    carrierKHz: 38,
    address: 0x00,
    buttons: [
      { id: '1', label: '1', command: 0x45 },
      { id: '2', label: '2', command: 0x46 },
      { id: 'ok', label: 'OK', command: 0x1c },
      { id: 'up', label: 'Up', command: 0x18 },
      { id: 'down', label: 'Down', command: 0x52 },
    ],
  },
  {
    id: 'sony',
    label: 'Sony TV remote',
    protocol: 'Sony',
    carrierKHz: 40,
    address: 0x01,
    buttons: [
      { id: 'power', label: 'Power', command: 0x15 },
      { id: 'volup', label: 'Volume up', command: 0x12 },
      { id: 'voldown', label: 'Volume down', command: 0x13 },
    ],
  },
  {
    id: 'ac',
    label: 'Air conditioner remote',
    protocol: 'PulseDistance',
    carrierKHz: 38,
    address: 0,
    buttons: [{ id: 'acpower', label: 'Power', command: 0 }],
  },
];

export const RECEIVERS: readonly { khz: number; label: string }[] = [
  { khz: 36, label: '36 kHz (TSOP38236)' },
  { khz: 38, label: '38 kHz (VS1838B, TSOP38238)' },
  { khz: 40, label: '40 kHz (TSOP38240)' },
  { khz: 56, label: '56 kHz (TSOP38256)' },
];

export const IR_PIN = 4;
export const LED_PIN = 8;
export const NOMINAL_RANGE_M = 8;
// 14 bytes = 112 bits, illustrative: an air conditioner sends its whole state.
export const AC_BYTES: readonly number[] = [0x23, 0xcb, 0x26, 0x01, 0x00, 0x20, 0x08, 0x06, 0x30, 0x45, 0x67, 0x00, 0x00, 0x9f];

/** IRremote style: '0x' + uppercase hex, no padding. */
export function hex(n: number): string {
  return '0x' + (n >>> 0).toString(16).toUpperCase();
}

function bitsLsbFirst(value: number, count: number): number[] {
  const out: number[] = [];
  for (let i = 0; i < count; i++) out.push(Math.floor(value / 2 ** i) % 2);
  return out;
}

function necPart(n: number): number {
  return (n & 0xff) | ((~n & 0xff) << 8);
}

export function necRawData(address: number, command: number): number {
  return (necPart(address) | (necPart(command) << 16)) >>> 0;
}

export function necTimings(address: number, command: number): number[] {
  const t = [9000, 4500];
  for (const b of bitsLsbFirst(necRawData(address, command), 32)) t.push(560, b ? 1690 : 560);
  t.push(560);
  return t;
}

export const NEC_REPEAT: readonly number[] = [9000, 2250, 560];

export function sonyRawData(address: number, command: number): number {
  return (command & 0x7f) | ((address & 0x1f) << 7);
}

export function sonyTimings(address: number, command: number): number[] {
  const t = [2400, 600];
  for (const b of bitsLsbFirst(sonyRawData(address, command), 12)) t.push(b ? 1200 : 600, 600);
  t.pop();
  return t;
}

export function acTimings(): number[] {
  const t = [3500, 1750];
  for (const byte of AC_BYTES) for (const b of bitsLsbFirst(byte, 8)) t.push(430, b ? 1300 : 430);
  t.push(430);
  return t;
}

export function frameTimings(remote: Remote, button: RemoteButton): number[] {
  if (remote.protocol === 'NEC') return necTimings(remote.address, button.command);
  if (remote.protocol === 'Sony') return sonyTimings(remote.address, button.command);
  return acTimings();
}

export function durationUs(timings: readonly number[]): number {
  return timings.reduce((a, b) => a + b, 0);
}

export function rangeFactor(remoteKHz: number, receiverKHz: number): number {
  const d = Math.abs(remoteKHz - receiverKHz) / receiverKHz;
  if (d <= 0.01) return 1;
  if (d <= 0.06) return 0.5;
  return 0;
}

export function maxRangeM(remoteKHz: number, receiverKHz: number): number {
  return NOMINAL_RANGE_M * rangeFactor(remoteKHz, receiverKHz);
}

export type Reception = 'clean' | 'garbled' | 'none';

export function reception(remoteKHz: number, receiverKHz: number, distanceM: number): Reception {
  const range = maxRangeM(remoteKHz, receiverKHz);
  if (range === 0) return 'none';
  if (distanceM <= range) return 'clean';
  if (distanceM <= range * 1.25) return 'garbled';
  return 'none';
}

/** The remote's LED: off (LOW) to start, HIGH for each mark. */
export function remoteEdges(timings: readonly number[]): Edge[] {
  const edges: Edge[] = [];
  let t = 0;
  timings.forEach((d, i) => {
    edges.push({ t, level: i % 2 === 0 ? 'HIGH' : 'LOW' });
    t += d;
  });
  if (timings.length % 2 === 1) edges.push({ t, level: 'LOW' });
  return edges;
}

/** The receiver's OUT: HIGH at rest, LOW while a burst lasts. */
export function receiverOut(timings: readonly number[], r: Reception): Edge[] {
  if (r === 'none') return [];
  const edges: Edge[] = [];
  let t = 0;
  for (let i = 0; i < timings.length; i += 2) {
    const m = i / 2;
    const len = timings[i];
    if (r === 'garbled' && m === 0) {
      const mid = len / 2;
      edges.push({ t, level: 'LOW' }, { t: t + mid - 150, level: 'HIGH' }, { t: t + mid + 150, level: 'LOW' }, { t: t + len, level: 'HIGH' });
    } else if (!(r === 'garbled' && m >= 1 && m % 5 === 0)) {
      edges.push({ t, level: 'LOW' }, { t: t + len, level: 'HIGH' });
    }
    t += len + (timings[i + 1] ?? 0);
  }
  return edges;
}

/** SVG polyline points for a square wave, HIGH at the top. */
export function tracePoints(edges: readonly Edge[], startLevel: Level, totalUs: number, w: number, h: number): string {
  const y = (l: Level) => (l === 'HIGH' ? 0 : h);
  const x = (t: number) => Math.round((totalUs > 0 ? (t / totalUs) * w : 0) * 10) / 10;
  let level = startLevel;
  const pts: string[] = [`0,${y(level)}`];
  for (const e of edges) {
    pts.push(`${x(e.t)},${y(level)}`, `${x(e.t)},${y(e.level)}`);
    level = e.level;
  }
  pts.push(`${w},${y(level)}`);
  return pts.join(' ');
}

function fnv1a32(numbers: readonly number[]): number {
  let h = 0x811c9dc5;
  for (const n of numbers) {
    for (const ch of String(n)) {
      h ^= ch.charCodeAt(0);
      h = Math.imul(h, 0x01000193) >>> 0;
    }
    h ^= 0x2c;
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h >>> 0;
}

export function serialLines(remote: Remote, button: RemoteButton, r: Reception, held: boolean, timings: readonly number[]): string[] {
  if (r === 'none') return [];
  if (r === 'garbled') {
    const out = receiverOut(timings, 'garbled');
    const pieces = Math.floor(out.length / 2);
    return [`Protocol=UNKNOWN Hash=${hex(fnv1a32(out.map((e) => e.t)))} ${pieces} bits (incl. gap and start) received`];
  }
  const a = remote.address;
  const c = button.command;
  if (remote.protocol === 'NEC') {
    const line = `Protocol=NEC Address=${hex(a)} Command=${hex(c)} Raw-Data=${hex(necRawData(a, c))} 32 bits LSB first`;
    const rep = `Protocol=NEC Address=${hex(a)} Command=${hex(c)} Repeat`;
    return held ? [line, rep, rep] : [line];
  }
  if (remote.protocol === 'Sony') {
    const line = `Protocol=Sony Address=${hex(a)} Command=${hex(c)} Raw-Data=${hex(sonyRawData(a, c))} 12 bits LSB first`;
    return held ? [line, line + ' Repeat', line + ' Repeat'] : [line];
  }
  return ['Protocol=PulseDistance 112 bits LSB first'];
}

function isLedButton(remote: Remote, button: RemoteButton): boolean {
  return remote.protocol === 'NEC' && remote.address === 0 && button.command === 0x45;
}

/** Only a clean 1 on the kit remote toggles; its repeats never toggle again. */
export function nextLed(ledOn: boolean, remote: Remote, button: RemoteButton, r: Reception): boolean {
  return r === 'clean' && isLedButton(remote, button) ? !ledOn : ledOn;
}

export function irVerdict(remote: Remote, button: RemoteButton | null, receiverKHz: number, distanceM: number): { ok: boolean; text: string } {
  if (!button) return { ok: false, text: 'Press a button on the remote.' };
  const rk = remote.carrierKHz;
  const factor = rangeFactor(rk, receiverKHz);
  const range = maxRangeM(rk, receiverKHz);
  const d = String(distanceM);
  const r = reception(rk, receiverKHz, distanceM);
  if (r === 'none' && factor === 0)
    return {
      ok: false,
      text: `Nothing printed. The remote flashes at ${rk} kHz and this receiver listens at ${receiverKHz} kHz, so it never hears it. Use a ${rk} kHz receiver.`,
    };
  if (r === 'none') return { ok: false, text: `Nothing printed. At ${d} m the remote is out of range: this receiver hears it up to about ${range} m.` };
  if (r === 'garbled')
    return {
      ok: false,
      text: `UNKNOWN: at ${d} m only part of the frame got through, so no decoder matches it. Move closer` + (factor < 1 ? `, or use a ${rk} kHz receiver.` : '.'),
    };
  if (remote.protocol === 'PulseDistance')
    return { ok: true, text: 'Decoded as PulseDistance: an air conditioner’s remote sends its whole state, 112 bits, on every press, and IRremote has no name for it.' };
  if (factor < 1) return { ok: true, text: `Decoded, but only because it’s close: a ${rk} kHz remote reaches a ${receiverKHz} kHz receiver up to about ${range} m.` };
  return {
    ok: true,
    text:
      `Decoded: ${remote.protocol}, address ${hex(remote.address)}, command ${hex(button.command)}.` +
      (isLedButton(remote, button) ? ' That’s the button the sketch watches, so the LED toggles.' : ''),
  };
}

export const IR_LIB_DEPS = 'lib_deps =\n    arduino-irremote/IRremote@^4.7.1';

export const IR_SKETCH = `#include <Arduino.h>
#include <IRremote.hpp>

const int IR_PIN = 4;    // receiver OUT to GPIO 4, VCC to 3V3, GND to GND
const int LED_PIN = 8;   // the SuperMini's blue LED, lit when LOW
bool ledOn = false;

void setup() {
  Serial.begin(115200);
  pinMode(LED_PIN, OUTPUT);
  digitalWrite(LED_PIN, HIGH);                      // LED off
  IrReceiver.begin(IR_PIN, DISABLE_LED_FEEDBACK);
}

void loop() {
  if (IrReceiver.decode()) {
    IrReceiver.printIRResultShort(&Serial);
    IRData &d = IrReceiver.decodedIRData;
    bool repeat = d.flags & IRDATA_FLAGS_IS_REPEAT;   // a held button
    if (!repeat && d.protocol == NEC && d.address == 0x0 && d.command == 0x45) {
      ledOn = !ledOn;
      digitalWrite(LED_PIN, ledOn ? LOW : HIGH);
    }
    IrReceiver.resume();                              // ready for the next code
  }
}`;
