import { test } from 'node:test';
import assert from 'node:assert/strict';
import { bytes, bitrate, resolution, codecName, techGroups } from './tech.js';

test('bytes, bitrate, resolution, codecName', () => {
  assert.equal(bytes(1242484550), '1.2 GB');
  assert.equal(bytes(512), '512 B');
  assert.equal(bytes(0), '');
  assert.equal(bitrate(1918245), '1.9 Mb/s');
  assert.equal(bitrate(640000), '640 kb/s');
  assert.equal(resolution(1920, 800), '1920 × 800 (1080p)');
  assert.equal(resolution(3840, 2160), '3840 × 2160 (4K)');
  assert.equal(resolution(720, 576), '720 × 576 (SD)');
  assert.equal(codecName('ac3'), 'Dolby Digital (AC-3)');
  assert.equal(codecName('weird'), 'WEIRD');
});

// group maps a group's rows to { label: [value, hint] }.
const groups = (video) =>
  Object.fromEntries(techGroups(video).map((g) => [g.name, Object.fromEntries(g.rows.map(([l, v, h]) => [l, [v, h]]))]));

test('techGroups: an SDR film waiting for its encode', () => {
  const g = groups({
    id: 'tt0816527', title_id: 'tt0816527', size_bytes: 1242484550, duration_ms: 5181754, width: 1280, height: 720, hdr: 'sdr',
    tech: {
      file: 'library/movies/x/video.mkv', container: 'matroska', codec: 'h264', bit_depth: 8, fps: 23.9734, bitrate_bps: 1918245, encoded: false,
      color: { profile: 'High', pix_fmt: 'yuv420p', chroma: '4:2:0', primaries: 'bt709', transfer: 'bt709', matrix: 'bt709', range: 'tv' },
    },
    audio: [
      { index: 0, language: 'en', codec: 'ac3', channels: 6, layout: '5.1(side)', sample_rate: 48000, bit_rate: 192000 },
      { index: 1, language: 'hi', codec: 'aac', channels: 2, label: 'Dub' },
    ],
    subtitles: [{ language: 'en', source: 'embedded', sync: [{}, {}] }],
  });
  assert.equal(g.File.State[0], 'Waiting for its AV1 encode');
  assert.equal(g.File.Container[0], 'Matroska (MKV)');
  assert.equal(g.File.Bitrate[0], '1.9 Mb/s');
  assert.equal(g.File['Original size'], undefined);
  assert.equal(g.Video.Codec[0], 'H.264 (AVC)');
  assert.equal(g.Video['Frame rate'][0], '23.973 fps');
  assert.match(g.Video['Frame rate'][1], /24 frames/);
  assert.equal(g.Colour['Dynamic range'][0], 'SDR');
  assert.equal(g.Colour['Bit depth'][0], '8-bit (256 levels per channel)');
  assert.match(g.Colour['Chroma subsampling'][1], /quarter/);
  assert.equal(g.Colour['Range'][0], 'Limited (16–235)');
  assert.equal(g.Colour.MaxCLL, undefined);
  assert.equal(g.Audio['Track 1 (plays first)'][0], 'English · Dolby Digital (AC-3) · 5.1 · 48 kHz · 192 kb/s');
  assert.match(g.Audio['Track 1 (plays first)'][1], /Browsers do not play it.*subwoofer.*48,000/);
  assert.equal(g.Audio['Track 2'][0], 'Hindi · AAC · Stereo · Dub');
  assert.equal(g.Subtitles.English[0], 'from the file · synced by hand (2 points)');
});

test('techGroups: HDR10 with its light levels', () => {
  const g = groups({
    id: 'v', title_id: 't', width: 3840, height: 2160, hdr: 'hdr10',
    tech: {
      codec: 'av1', bit_depth: 10, encoded: true,
      color: { primaries: 'bt2020', transfer: 'smpte2084', matrix: 'bt2020nc', mastering_max_nits: 1000, mastering_min_nits: 0.005, max_cll: 1213, max_fall: 416 },
    },
  });
  assert.equal(g.File.State[0], 'Encoded (AV1)');
  assert.equal(g.Colour['Dynamic range'][0], 'HDR10');
  assert.equal(g.Colour['Bit depth'][0], '10-bit (1,024 levels per channel)');
  assert.equal(g.Colour['Transfer curve'][0], 'PQ (SMPTE ST 2084)');
  assert.equal(g.Colour['Mastering display'][0], '0.005 nits to 1,000 nits');
  assert.equal(g.Colour.MaxCLL[0], '1,213 nits');

  // Nothing known: empty groups are left out.
  assert.deepEqual(techGroups({ id: 'v', title_id: 't', tech: { encoded: true } }).map((x) => x.name), ['File', 'IDs']);
});
