import { describe, expect, it } from 'vitest';
import { REED_SKETCH, contact, door, magnetState, mountAdvice, pinLevel } from './sensorsReed';

describe('reed switch (#0774)', () => {
  it('the magnet holds up to 12 mm, flickers to 16, then lets go', () => {
    expect(magnetState(12)).toBe('held');
    expect(magnetState(13)).toBe('edge');
    expect(magnetState(16)).toBe('edge');
    expect(magnetState(17)).toBe('released');
    expect(magnetState(0)).toBe('held');
  });

  it('normally open closes near the magnet, normally closed opens', () => {
    expect(contact('no', 'held')).toBe('closed');
    expect(contact('nc', 'held')).toBe('open');
    expect(contact('no', 'released')).toBe('open');
    expect(contact('nc', 'released')).toBe('closed');
    expect(contact('nc', 'edge')).toBe('flickering');
  });

  it('INPUT_PULLUP: closed reads LOW, open or cut reads HIGH', () => {
    expect(pinLevel('closed', false)).toBe('LOW');
    expect(pinLevel('open', false)).toBe('HIGH');
    expect(pinLevel('closed', true)).toBe('HIGH');
    expect(pinLevel('flickering', false)).toBe('LOW and HIGH');
  });

  it('a normally open switch reads LOW when the door is shut', () => {
    const d = door('no', 5, 0, false);
    expect(d.pin).toBe('LOW');
    expect(d.says).toBe('shut');
    expect(d.message).toBe('The door is shut.');
    expect(door('no', 5, 20, false).says).toBe('open');
  });

  it('a normally closed switch reads HIGH when shut', () => {
    expect(door('nc', 5, 0, false).pin).toBe('HIGH');
    expect(door('nc', 5, 0, false).says).toBe('shut');
    expect(door('nc', 5, 20, false).pin).toBe('LOW');
    expect(door('nc', 5, 20, false).says).toBe('open');
  });

  it('a door open a little still reads shut while the magnet reaches', () => {
    const d = door('no', 5, 5, false);
    expect(d.says).toBe('shut');
    expect(d.message).toContain('open 5 mm');
  });

  it('near the edge the reading flickers', () => {
    const d = door('no', 5, 10, false);
    expect(d.says).toBe('unsure');
    expect(d.message).toContain('Mount the magnet closer');
  });

  it('a cut wire looks open with normally open, shut with normally closed', () => {
    expect(door('no', 5, 0, true).says).toBe('open');
    expect(door('no', 5, 0, true).message).toContain('so you notice');
    expect(door('nc', 5, 0, true).says).toBe('shut');
    expect(door('nc', 5, 0, true).message).toContain('never know');
  });

  it('mount advice', () => {
    expect(mountAdvice(6).level).toBe('good');
    expect(mountAdvice(10).level).toBe('tight');
    expect(mountAdvice(14).level).toBe('far');
  });

  it('the sketch uses INPUT_PULLUP on GPIO 10', () => {
    for (const s of ['INPUT_PULLUP', 'REED_PIN = 10', '"Door shut"']) expect(REED_SKETCH).toContain(s);
    expect(REED_SKETCH).not.toContain(String.fromCharCode(92));
  });
});
