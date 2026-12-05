import { describe, expect, it } from 'vitest';
import {
  ALL_ON,
  HOME_PUBLIC_IP,
  JOBS,
  NET_LINKS,
  OS_CHOICES,
  OVERLOAD_NOTE,
  SERVER_EVENTS,
  SERVER_SETTINGS,
  eventOutcome,
  howTo,
  linkResult,
  machinePlan,
  modeSummary,
  money,
  monthlyCost,
  parsePrice,
  type JobId,
} from './homelabBasics';

const ALL_JOBS = JOBS.map((j) => j.id) as JobId[];

describe('homelab machines', () => {
  it('monthly cost at $0.40: Pi $1.15, mini PC $2.88, laptop $3.46, Mac mini $1.73', () => {
    expect(money(monthlyCost(4, 0.4))).toBe('$1.15');
    expect(money(monthlyCost(10, 0.4))).toBe('$2.88');
    expect(money(monthlyCost(12, 0.4))).toBe('$3.46');
    expect(money(monthlyCost(6, 0.4))).toBe('$1.73');
    expect(machinePlan('pi', [], 0.4).kWhMonth).toBeCloseTo(2.88);
  });
  it('a Pi year at $0.40 is $13.82', () => {
    expect(money(machinePlan('pi', [], 0.4).costYear)).toBe('$13.82');
  });
  it('parsePrice falls back to 0.40 for empty, zero, negative, NaN and over 2', () => {
    for (const v of ['', '0', '-1', 'abc', '2.5', NaN, 0, null, undefined]) expect(parsePrice(v)).toBe(0.4);
    expect(parsePrice('0.20')).toBe(0.2);
    expect(parsePrice(1.5)).toBe(1.5);
  });
  it('files and Home Assistant on a Pi is a comfortable fit', () => {
    const p = machinePlan('pi', ['files', 'house'], 0.4);
    expect(p.title).toBe('A comfortable fit');
    expect(p.tone).toBe('good');
    expect(p.notes).toEqual([]);
  });
  it('video conversion on a Pi is not a good match', () => {
    const p = machinePlan('pi', ['transcode'], 0.4);
    expect(p.tone).toBe('bad');
    expect(p.title).toBe('Not a good match for this job');
  });
  it('photos on a Pi is tight with the indexing note', () => {
    const p = machinePlan('pi', ['photos'], 0.4);
    expect(p.title).toBe('Doable, but tight');
    expect(p.notes[0]).toContain('indexing is slow');
  });
  it('Home Assistant on a Mac mini is tight with the virtual machine note', () => {
    const p = machinePlan('macmini', ['house'], 0.4);
    expect(p.tone).toBe('meh');
    expect(p.notes[0]).toContain('virtual machine');
  });
  it('every job at once overloads a Pi with the split note; on a Mac mini it is load 9 of 10 with no split note (tight only for Home Assistant)', () => {
    const pi = machinePlan('pi', ALL_JOBS, 0.4);
    expect(pi.load).toBe(9);
    expect(pi.notes).toContain(OVERLOAD_NOTE);
    const mac = machinePlan('macmini', ALL_JOBS, 0.4);
    expect(mac.load).toBe(9);
    expect(mac.capacity).toBe(10);
    expect(mac.notes).not.toContain(OVERLOAD_NOTE);
    expect(mac.notes.length).toBe(1);
    expect(mac.title).toBe('Doable, but tight');
  });
  it('no jobs picked asks for one', () => {
    expect(machinePlan('laptop', [], 0.4).title).toBe('Pick a job or two');
  });
});

describe('always-on server', () => {
  it('all settings on: every event ends well', () => {
    for (const os of OS_CHOICES) for (const ev of SERVER_EVENTS) expect(eventOutcome(os.id, ALL_ON, ev.id).ok).toBe(true);
  });
  it('sleep off: a night leaves it asleep', () => {
    const o = eventOutcome('linux', { ...ALL_ON, nosleep: false }, 'night');
    expect(o.server).toBe('asleep');
    expect(o.title).toBe('Asleep, so nothing answers');
  });
  it('autostart off: a power cut leaves it off on Linux and Mac', () => {
    for (const os of ['linux', 'mac'] as const) {
      const o = eventOutcome(os, { ...ALL_ON, autostart: false }, 'power');
      expect(o.server).toBe('off');
      expect(o.title).toBe('Still off when the power came back');
    }
  });
  it('a Pi comes back after a power cut even with the box unchecked', () => {
    const o = eventOutcome('pi', { ...ALL_ON, autostart: false }, 'power');
    expect(o.title).toBe('Back on by itself');
    expect(o.story).toContain('starts whenever power arrives');
  });
  it('no reservation: the router restart moves it to .73', () => {
    expect(eventOutcome('mac', { ...ALL_ON, reservation: false }, 'router').address).toBe('192.168.1.73');
  });
  it('updates off: a month away leaves 23 waiting', () => {
    expect(eventOutcome('linux', { ...ALL_ON, updates: false }, 'away').pending).toBe(23);
  });
  it('ssh off: fixing it needs a screen and keyboard', () => {
    expect(eventOutcome('pi', { ...ALL_ON, ssh: false }, 'fix').title).toBe('Carry a screen and keyboard to it');
  });
  it('howTo nosleep on Linux names the systemctl mask command and HandleLidSwitch', () => {
    const t = howTo('linux', 'nosleep').join('\n');
    expect(t).toContain('systemctl mask sleep.target');
    expect(t).toContain('HandleLidSwitch=ignore');
  });
  it('howTo autostart on Mac names Start up automatically after a power failure', () => {
    expect(howTo('mac', 'autostart').join('\n')).toContain('Start up automatically after a power failure');
  });
  it('every setting has howTo lines for every OS', () => {
    for (const os of OS_CHOICES) for (const s of SERVER_SETTINGS) expect(howTo(os.id, s.id).length).toBeGreaterThan(0);
  });
});

describe('tailnet', () => {
  it('nothing set up: no link works and no port is open', () => {
    for (const l of NET_LINKS) expect(linkResult('none', l.id).works).toBe(false);
    expect(modeSummary('none').openPorts).toEqual([]);
  });
  it('port forwarding: films and SSH work, Home Assistant does not', () => {
    expect(linkResult('forward', 'phone-media').works).toBe(true);
    expect(linkResult('forward', 'laptop-ssh').works).toBe(true);
    expect(linkResult('forward', 'phone-house').works).toBe(false);
    expect(linkResult('forward', 'phone-media').address).toBe('http://203.0.113.7:8096');
  });
  it('port forwarding exposes both forwarded ports to a stranger', () => {
    for (const id of ['stranger-media', 'stranger-ssh'] as const) {
      const r = linkResult('forward', id);
      expect(r.works && r.exposed).toBe(true);
    }
    expect(modeSummary('forward').openPorts).toEqual([8096, 22]);
  });
  it('tailscale: every one of your links works by MagicDNS name', () => {
    expect(linkResult('tailscale', 'phone-media').address).toBe('http://server:8096');
    expect(linkResult('tailscale', 'phone-house').address).toBe('http://pi:8123');
    expect(linkResult('tailscale', 'laptop-ssh').address).toBe('ssh you@pi');
    for (const l of NET_LINKS.filter((x) => x.yours)) expect(linkResult('tailscale', l.id).works).toBe(true);
  });
  it('tailscale: strangers reach nothing and no port is open', () => {
    for (const l of NET_LINKS.filter((x) => !x.yours)) {
      const r = linkResult('tailscale', l.id);
      expect(r.works || r.exposed).toBe(false);
    }
    expect(modeSummary('tailscale').openPorts).toEqual([]);
  });
  it('public address is in the 203.0.113.0/24 documentation range', () => {
    expect(HOME_PUBLIC_IP.startsWith('203.0.113.')).toBe(true);
  });
});
