import { describe, expect, it } from 'vitest';
import {
  HA_AUTOMATION,
  PRESETS,
  SCRUTINY_DOCKER,
  SCRUTINY_NOTIFY,
  START_NVME,
  START_SATA,
  WEBHOOK_ID,
  assess,
  nvmeWarningBits,
  smartctlLines,
  type NvmeReadings,
  type SataReadings,
} from './homelabDrives';

const sata = (o: Partial<SataReadings>): SataReadings => ({ ...START_SATA, ...o });
const nvme = (o: Partial<NvmeReadings>): NvmeReadings => ({ ...START_NVME, ...o });

describe('drive health (#0769)', () => {
  it('a clean SATA drive is healthy, with no phone alert', () => {
    const a = assess('sata', START_SATA, START_NVME);
    expect(a.verdict).toBe('healthy');
    expect(a.title).toBe('Healthy');
    expect(a.alert).toBeNull();
    expect(a.reasons).toEqual(['5, 197 and 198 are all 0: no bad sectors so far.']);
  });

  it('a few remapped sectors that stay put are worth watching', () => {
    const a = assess('sata', sata({ reallocated: 8 }), START_NVME);
    expect(a.verdict).toBe('watch');
    expect(a.title).toBe('Watch it');
    expect(a.alert).toBeNull();
    expect(a.reasons[0]).toContain('5 Reallocated_Sector_Ct is 8');
  });

  it('a remapped count that rises means replace; a rise from 0 means nothing', () => {
    expect(assess('sata', sata({ reallocated: 8, rising: true }), START_NVME).verdict).toBe('replace');
    expect(assess('sata', sata({ rising: true }), START_NVME).verdict).toBe('healthy');
  });

  it('any pending or uncorrectable sector means replace, and the phone is told', () => {
    const p = assess('sata', sata({ pending: 3 }), START_NVME);
    expect(p.verdict).toBe('replace');
    expect(p.title).toBe('Replace it now');
    expect(p.reasons).toEqual(['197 Current_Pending_Sector is 3: sectors the drive could not read and is waiting to remap.']);
    expect(p.alert).toContain('Check your latest backup');
    expect(p.phone.startsWith('Your phone: Drive health warning')).toBe(true);
    expect(assess('sata', sata({ uncorrectable: 1 }), START_NVME).verdict).toBe('replace');
  });

  it('100 or more remapped sectors means replace, 99 only watch', () => {
    expect(assess('sata', sata({ reallocated: 100 }), START_NVME).verdict).toBe('replace');
    expect(assess('sata', sata({ reallocated: 99 }), START_NVME).verdict).toBe('watch');
  });

  it('a new NVMe SSD is healthy', () => {
    const a = assess('nvme', START_SATA, START_NVME);
    expect(a.verdict).toBe('healthy');
    expect(a.reasons).toEqual(['No warning and no errors, 100% spare and 3% worn.']);
  });

  it('NVMe wear from 80% is watch, and past 100% is still watch, not failed', () => {
    expect(assess('nvme', START_SATA, nvme({ percentUsed: 79 })).verdict).toBe('healthy');
    expect(assess('nvme', START_SATA, nvme({ percentUsed: 80 })).verdict).toBe('watch');
    const worn = assess('nvme', START_SATA, nvme({ percentUsed: 120 }));
    expect(worn.verdict).toBe('watch');
    expect(worn.reasons[0]).toContain('past its rated wear');
  });

  it('NVMe spare below its threshold, media errors or a critical warning mean replace', () => {
    expect(assess('nvme', START_SATA, nvme({ availableSpare: 9 })).verdict).toBe('replace');
    expect(assess('nvme', START_SATA, nvme({ mediaErrors: 1 })).verdict).toBe('replace');
    expect(assess('nvme', START_SATA, nvme({ criticalWarning: true })).verdict).toBe('replace');
  });

  it('spare from the threshold up to 19% is watch', () => {
    expect(assess('nvme', START_SATA, nvme({ availableSpare: 10 })).verdict).toBe('watch');
    expect(assess('nvme', START_SATA, nvme({ availableSpare: 19 })).verdict).toBe('watch');
    expect(assess('nvme', START_SATA, nvme({ availableSpare: 20 })).verdict).toBe('healthy');
  });

  it('a USB case that hides SMART and an SD card cannot tell, and never alert', () => {
    for (const k of ['usb', 'sd'] as const) {
      const a = assess(k, sata({ pending: 5 }), nvme({ mediaErrors: 5 }));
      expect(a.verdict).toBe('unknown');
      expect(a.title).toBe('Can’t tell');
      expect(a.alert).toBeNull();
    }
    expect(assess('usb', START_SATA, START_NVME).reasons[0]).toContain('smartctl -d sat');
  });

  it('smartctl lines: SATA says PASSED even when failing, with the three raw values', () => {
    const l = smartctlLines('sata', sata({ reallocated: 8, pending: 4 }), START_NVME);
    expect(l[0]).toBe('SMART overall-health self-assessment test result: PASSED');
    expect(l[2]).toBe('  5 Reallocated_Sector_Ct   8');
    expect(l[3]).toBe('197 Current_Pending_Sector  4');
    expect(l[4]).toBe('198 Offline_Uncorrectable   0');
  });

  it('smartctl lines: NVMe FAILED! and the warning bits follow the readings', () => {
    expect(smartctlLines('nvme', START_SATA, START_NVME)[0]).toBe('SMART overall-health self-assessment test result: PASSED');
    expect(nvmeWarningBits(nvme({ availableSpare: 5 }))).toBe(0x01);
    expect(nvmeWarningBits(nvme({ criticalWarning: true }))).toBe(0x04);
    const l = smartctlLines('nvme', START_SATA, nvme({ availableSpare: 5, criticalWarning: true, percentUsed: 85 }));
    expect(l[0]).toBe('SMART overall-health self-assessment test result: FAILED!');
    expect(l[1]).toBe('Critical Warning:                   0x05');
    expect(l[4]).toBe('Percentage Used:                    85%');
  });

  it('every example lands on its named verdict for both kinds', () => {
    for (const p of PRESETS) {
      expect(assess('sata', p.sata, START_NVME).verdict, p.label).toBe(p.verdict);
      expect(assess('nvme', START_SATA, p.nvme).verdict, p.label).toBe(p.verdict);
    }
  });

  it('Scrutiny posts JSON to the same webhook the automation listens on', () => {
    expect(SCRUTINY_NOTIFY).toContain(`/api/webhook/${WEBHOOK_ID}?template=json`);
    expect(HA_AUTOMATION).toContain(`webhook_id: ${WEBHOOK_ID}`);
    expect(HA_AUTOMATION).toContain('notify.mobile_app_');
    expect(HA_AUTOMATION).toContain('trigger.json.message');
    expect(SCRUTINY_DOCKER).toContain('ghcr.io/analogj/scrutiny:latest-omnibus');
    expect(SCRUTINY_DOCKER).toContain('-p 8080:8080');
    expect(SCRUTINY_DOCKER).toContain('--cap-add SYS_RAWIO');
    expect(SCRUTINY_DOCKER).toContain('SYS_ADMIN');
    expect(SCRUTINY_DOCKER).toContain(' \\\n  --name scrutiny');
  });
});
