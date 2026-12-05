import { describe, expect, it } from 'vitest';
import {
  AUDIO_IN,
  BOXES,
  DEVICES,
  SITUATIONS,
  SUBS_IN,
  TARGETS,
  VIDEO_IN,
  conflictName,
  convertPlan,
  directPlay,
  editOn,
  initialSync,
  mediaVerdict,
  setOnline,
  storageEstimate,
  summarize,
  yearsLabel,
  type SyncState,
} from './homelabMediaSync';

describe('plex and jellyfin', () => {
  it('at home both are free', () => {
    const v = mediaVerdict('tvHome', false, 'miniPc');
    expect(v.title).toBe('At home, both are free');
    expect(v.plex.free && v.jellyfin.free).toBe(true);
    expect(v.plex.tone).toBe('good');
    expect(v.jellyfin.tone).toBe('good');
  });

  it('away from home Plex needs a pass unless the server has Plex Pass', () => {
    const no = mediaVerdict('phoneAway', false, 'miniPc');
    const yes = mediaVerdict('phoneAway', true, 'miniPc');
    expect(no.plex.free).toBe(false);
    expect(no.plex.text).toContain('Remote Watch Pass');
    expect(yes.plex.free).toBe(true);
    expect(no.jellyfin.free && yes.jellyfin.free).toBe(true);
    expect(no.title).toBe('Away from home: Jellyfin over Tailscale is free');
    expect(yes.title).toBe('Away from home: both work');
  });

  it('family far away: the owner’s Plex Pass covers everyone', () => {
    expect(mediaVerdict('family', false, 'pi').plex.free).toBe(false);
    const yes = mediaVerdict('family', true, 'pi');
    expect(yes.plex).toMatchObject({ tone: 'good', free: true });
    expect(yes.title).toBe('Family far away: Plex is easiest');
    expect(yes.jellyfin.tone).toBe('meh');
  });

  it('no account: Plex is bad, Jellyfin good', () => {
    const v = mediaVerdict('noAccount', true, 'miniPc');
    expect(v.plex.tone).toBe('bad');
    expect(v.jellyfin.tone).toBe('good');
  });

  it('an old TV favours Plex', () => {
    const v = mediaVerdict('oldTv', false, 'miniPc');
    expect(v.plex.tone).toBe('good');
    expect(v.jellyfin.tone).toBe('meh');
  });

  it('a file the player can’t play: a Pi struggles in both', () => {
    for (const pass of [false, true]) {
      const v = mediaVerdict('cantPlay', pass, 'pi');
      expect(v.title).toBe('The server has to convert it, and a Pi can’t keep up');
      expect(v.plex.tone).toBe('bad');
      expect(v.jellyfin.tone).toBe('bad');
    }
  });

  it('on a mini PC hardware transcoding is free in Jellyfin and a Plex Pass feature in Plex', () => {
    const no = mediaVerdict('cantPlay', false, 'miniPc');
    const yes = mediaVerdict('cantPlay', true, 'miniPc');
    expect(no.plex.tone).toBe('meh');
    expect(yes.plex.tone).toBe('good');
    expect(no.jellyfin.tone).toBe('good');
    expect(no.title).toBe('The server has to convert it: hardware transcoding helps');
    expect(yes.title).toBe(no.title);
  });

  it('only cantPlay is not direct play', () => {
    for (const s of SITUATIONS) expect(directPlay(s.id)).toBe(s.id !== 'cantPlay');
  });

  it('every situation and option gives a title and two outcomes', () => {
    for (const s of SITUATIONS)
      for (const b of BOXES)
        for (const pass of [false, true]) {
          const v = mediaVerdict(s.id, pass, b.id);
          expect(v.title.length).toBeGreaterThan(0);
          expect(v.body.length).toBeGreaterThan(0);
          expect(v.plex.text.length).toBeGreaterThan(0);
          expect(v.jellyfin.text.length).toBeGreaterThan(0);
        }
  });
});

describe('converting a .mkv (#0766)', () => {
  const OUT = '-movflags +faststart "Arrival (2016).mp4"';

  it('H.264 with AAC is a remux: both copied, ffmpeg not HandBrake', () => {
    const c = convertPlan('h264', 'aac', 'none', 'h264');
    expect(c).toMatchObject({ kind: 'remux', tone: 'good', title: 'Remux: seconds, nothing lost', subtitles: null });
    expect(c.ffmpeg).toBe(`ffmpeg -i "Arrival (2016).mkv" -map 0:v:0 -map 0:a:0 -c:v copy -c:a copy ${OUT}`);
    expect(c.handbrake).toBe('HandBrake always re-encodes the video, so use ffmpeg for this one.');
    expect(c.before).toContain('already plays almost everywhere');
  });

  it('H.264 with AC-3, DTS or TrueHD copies the video and converts the audio to AAC stereo', () => {
    for (const a of ['ac3', 'dts', 'truehd'] as const) {
      const c = convertPlan('h264', a, 'none', 'h264');
      expect(c.kind).toBe('audio');
      expect(c.title).toBe('Copy the video, convert the audio');
      expect(c.ffmpeg).toContain('-c:v copy -c:a aac -ac 2 -b:a 192k');
      expect(c.before).toContain('Chrome and Firefox can’t play the audio');
    }
    expect(convertPlan('h264', 'dts', 'none', 'h264').body).toContain('DTS becomes AAC stereo');
  });

  it('HEVC is re-encoded for H.264 and copied for HEVC', () => {
    const toH264 = convertPlan('hevc', 'aac', 'none', 'h264');
    expect(toH264).toMatchObject({ kind: 'reencode', tone: 'meh', title: 'Re-encode to H.264: slow, but only once' });
    expect(toH264.ffmpeg).toContain('-c:v libx264 -crf 22 -preset medium -pix_fmt yuv420p -c:a copy');
    expect(toH264.handbrake).toContain('Fast 1080p30');
    expect(toH264.before).toContain('many web browsers can’t play HEVC');
    const keep = convertPlan('hevc', 'aac', 'none', 'hevc');
    expect(keep.kind).toBe('remux');
    expect(keep.ffmpeg).toContain('-c:v copy -tag:v hvc1 -c:a copy');
    expect(convertPlan('h264', 'aac', 'none', 'h264').ffmpeg).not.toContain('hvc1');
  });

  it('H.264 stays H.264 even when the target is HEVC', () => {
    const c = convertPlan('h264', 'aac', 'none', 'hevc');
    expect(c.kind).toBe('remux');
    expect(c.body).toContain('It is already H.264, which plays everywhere, so keep it');
  });

  it('DivX or Xvid is always re-encoded; HEVC uses libx265, the hvc1 tag and the 4K HEVC preset', () => {
    const c = convertPlan('older', 'ac3', 'none', 'hevc');
    expect(c.kind).toBe('reencode');
    expect(c.title).toBe('Re-encode to HEVC: slow, but only once');
    expect(c.ffmpeg).toBe(
      `ffmpeg -i "Arrival (2016).mkv" -map 0:v:0 -map 0:a:0 -c:v libx265 -crf 22 -preset medium -tag:v hvc1 -c:a aac -ac 2 -b:a 192k ${OUT}`,
    );
    expect(c.handbrake).toContain('Fast 2160p60 4K HEVC');
    expect(c.before).toContain('no web browser plays DivX or Xvid');
    expect(convertPlan('older', 'aac', 'none', 'h264').kind).toBe('reencode');
  });

  it('PGS subtitles are burned in, which forces a re-encode even for H.264', () => {
    const c = convertPlan('h264', 'aac', 'pgs', 'h264');
    expect(c.kind).toBe('reencode');
    expect(c.ffmpeg).toContain('-filter_complex "[0:v:0][0:s:0]overlay[v]" -map "[v]" -map 0:a:0 -c:v libx264');
    expect(c.ffmpeg).not.toContain('-c:v copy');
    expect(c.handbrake).toContain('turn on Burn In');
    expect(c.body).toContain('Burned-in subtitles can’t be turned off');
    expect(c.before).toContain('burns them into the video');
  });

  it('SRT subtitles are saved beside the film', () => {
    const c = convertPlan('h264', 'aac', 'srt', 'h264');
    expect(c.kind).toBe('remux');
    expect(c.subtitles).toBe('ffmpeg -i "Arrival (2016).mkv" -map 0:s:0 "Arrival (2016).en.srt"');
    expect(c.ffmpeg).not.toContain('0:s');
  });

  it('every combination gives a title, a reason and a fast-start .mp4', () => {
    for (const v of VIDEO_IN)
      for (const a of AUDIO_IN)
        for (const s of SUBS_IN)
          for (const t of TARGETS) {
            const c = convertPlan(v.id, a.id, s.id, t.id);
            expect(c.title.length).toBeGreaterThan(0);
            expect(c.body.length).toBeGreaterThan(0);
            expect(c.before.startsWith('As it is: ')).toBe(true);
            expect(c.ffmpeg.endsWith(OUT)).toBe(true);
            expect(c.tone).toBe(c.kind === 'reencode' ? 'meh' : 'good');
            expect(c.subtitles === null).toBe(s.id !== 'srt');
            if (c.kind === 'reencode') expect(c.handbrake).toContain('General preset');
          }
  });

  it('only a burn-in or a video the target can’t keep re-encodes', () => {
    for (const v of VIDEO_IN)
      for (const t of TARGETS) {
        const reencode = convertPlan(v.id, 'aac', 'none', t.id).kind === 'reencode';
        expect(reencode).toBe(v.id === 'older' || (v.id === 'hevc' && t.id === 'h264'));
        expect(convertPlan(v.id, 'aac', 'pgs', t.id).kind).toBe('reencode');
      }
  });
});

describe('immich storage estimate', () => {
  function check(
    i: [number, number, number, number],
    gbPerYear: number,
    startGb: number,
    usableGb: number,
    years: number | null,
    title: string,
  ) {
    const e = storageEstimate({ photosPerMonth: i[0], videosPerMonth: i[1], startGb: i[2], diskTb: i[3] });
    expect(e.gbPerYear).toBeCloseTo(gbPerYear, 2);
    expect(e.startGb).toBeCloseTo(startGb, 2);
    expect(e.usableGb).toBeCloseTo(usableGb, 2);
    if (years === null) expect(e.years).toBeNull();
    else expect(e.years).toBeCloseTo(years, 2);
    expect(e.title).toBe(title);
    return e;
  }

  it('the default household fills a 1 TB disk in about 12 years', () => {
    check([600, 20, 100, 1], 60.72, 115, 900, 12.928, 'Room for years');
  });
  it('a busy household fills 1 TB in about 5 years', () => {
    check([1500, 40, 100, 1], 138, 115, 900, 5.688, 'Room for years');
  });
  it('a 4 TB disk lasts about 25 years', () => {
    check([1500, 40, 100, 4], 138, 115, 3600, 25.254, 'Room for years');
  });
  it('heavy video on 500 GB fills within two years', () => {
    expect(check([2000, 100, 0, 0.5], 248.4, 0, 450, 1.812, 'Fills within two years').tone).toBe('bad');
  });
  it('nothing new never fills', () => {
    check([0, 0, 100, 1], 0, 115, 900, null, 'Never fills: nothing new is added');
  });
  it('a library bigger than the disk is already full', () => {
    const e = check([600, 20, 900, 1], 60.72, 1035, 900, 0, 'Already full');
    expect(e.full).toBe(true);
  });

  it('byYear has 11 points from the start size', () => {
    const e = storageEstimate({ photosPerMonth: 600, videosPerMonth: 20, startGb: 100, diskTb: 1 });
    expect(e.byYear).toHaveLength(11);
    expect(e.byYear[0]).toBeCloseTo(115, 2);
    expect(e.byYear[10]).toBeCloseTo(115 + 607.2, 2);
  });

  it('yearsLabel words', () => {
    expect(yearsLabel(null, false)).toBe('never');
    expect(yearsLabel(0.5, false)).toBe('under a year');
    expect(yearsLabel(12.9, false)).toBe('about 12 years');
    expect(yearsLabel(0, true)).toBe('already full');
  });
});

describe('syncthing sync model', () => {
  const ids = (s: SyncState) => [s.devices.laptop.file.id, s.devices.pc.file.id, s.devices.box.file.id];

  it('starts in sync', () => {
    const s = initialSync();
    expect(summarize(s).title).toBe('All in sync');
    expect(ids(s)).toEqual([0, 0, 0]);
  });

  it('an edit reaches every online device', () => {
    expect(ids(editOn(initialSync(), 'laptop'))).toEqual([1, 1, 1]);
  });

  it('the always-on box carries an edit between devices that are never on together', () => {
    let s = setOnline(initialSync(), 'pc', false);
    s = editOn(s, 'laptop');
    s = setOnline(s, 'laptop', false);
    s = setOnline(s, 'pc', true);
    expect(s.devices.pc.file.id).toBe(1);
    expect(summarize(s).title).toBe('All in sync');
  });

  it('without the box the Windows PC stays behind', () => {
    let s = setOnline(initialSync(), 'box', false);
    s = setOnline(s, 'pc', false);
    s = editOn(s, 'laptop');
    s = setOnline(s, 'laptop', false);
    s = setOnline(s, 'pc', true);
    expect(s.devices.pc.file.id).toBe(0);
    const sum = summarize(s);
    expect(sum.title).toBe('Not in sync yet');
    expect(sum.behind).toEqual(['pc', 'box']);
  });

  it('edits on two devices apart make one conflict file everywhere, newer edit wins', () => {
    let s = setOnline(initialSync(), 'pc', false);
    s = editOn(s, 'laptop');
    s = editOn(s, 'pc');
    s = setOnline(s, 'pc', true);
    expect(ids(s)).toEqual([2, 2, 2]);
    for (const d of ['laptop', 'pc', 'box'] as const)
      expect(s.devices[d].conflicts).toEqual(['notes.sync-conflict-20261203-100100-K3RQ7ZT.txt']);
    expect(summarize(s).title).toBe('Conflict: both edits kept');
  });

  it('an offline edit the others never saw is a coming conflict, not an older copy', () => {
    let s = setOnline(initialSync(), 'laptop', false);
    s = editOn(s, 'laptop');
    s = editOn(s, 'pc');
    const sum = summarize(s);
    expect(sum.title).toBe('A conflict is coming');
    expect(sum.behind).toEqual(['laptop']);
    s = setOnline(s, 'laptop', true);
    expect(summarize(s).title).toBe('Conflict: both edits kept');
  });

  it('two edits on one device are not a conflict', () => {
    let s = setOnline(initialSync(), 'pc', false);
    s = editOn(s, 'pc');
    s = editOn(s, 'pc');
    s = setOnline(s, 'pc', true);
    expect(ids(s)).toEqual([2, 2, 2]);
    expect(s.devices.laptop.conflicts).toEqual([]);
    expect(summarize(s).title).toBe('All in sync');
  });

  it('conflictName formats the time from the clock', () => {
    expect(conflictName({ id: 5, by: 'pc', at: 3, history: [0, 5] })).toBe('notes.sync-conflict-20261203-100300-P2WX4LM.txt');
    expect(conflictName({ id: 5, by: 'box', at: 75, history: [0, 5] })).toBe('notes.sync-conflict-20261203-111500-H7BN5QA.txt');
  });

  it('functions do not mutate their input', () => {
    const s = setOnline(initialSync(), 'pc', false);
    const before = structuredClone(s);
    editOn(s, 'laptop');
    setOnline(s, 'pc', true);
    expect(s).toEqual(before);
  });
  it('the devices are a Mac, a Windows PC and a Raspberry Pi (#0768)', () => {
    expect(DEVICES.map((d) => d.label)).toEqual(['Mac', 'Windows PC', 'Raspberry Pi']);
    expect(editOn(initialSync(), 'laptop').last).toBe('Mac edited notes.txt and it synced to the Windows PC and the Raspberry Pi.');
  });
});
