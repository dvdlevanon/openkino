// A video's technical details in words, grouped for the title page and the
// player's info drawer, each with a short explanation for people learning
// what the numbers mean. Pure, tested with `node --test`.
import { languageName, sourceName } from './catalog.js';
import { clock } from './format.js';
import { t, has } from './i18n.js';

// [name, what it is]
const codecs = {
  av1: ['AV1', 'tech.codec.av1'],
  h264: ['H.264 (AVC)', 'tech.codec.h264'],
  hevc: ['H.265 (HEVC)', 'tech.codec.hevc'],
  vp9: ['VP9', 'tech.codec.vp9'],
  vp8: ['VP8', 'tech.codec.vp8'],
  mpeg4: ['MPEG-4 Part 2', 'tech.codec.mpeg4'],
  mpeg2video: ['MPEG-2', 'tech.codec.mpeg2video'],
  vc1: ['VC-1', 'tech.codec.vc1'],
  aac: ['AAC', 'tech.codec.aac'],
  ac3: ['Dolby Digital (AC-3)', 'tech.codec.ac3'],
  eac3: ['Dolby Digital Plus (E-AC-3)', 'tech.codec.eac3'],
  truehd: ['Dolby TrueHD', 'tech.codec.truehd'],
  dts: ['DTS', 'tech.codec.dts'],
  mp3: ['MP3', 'tech.codec.mp3'],
  mp2: ['MP2', 'tech.codec.mp2'],
  opus: ['Opus', 'tech.codec.opus'],
  vorbis: ['Vorbis', 'tech.codec.vorbis'],
  flac: ['FLAC', 'tech.codec.flac'],
  pcm_s16le: ['PCM', 'tech.codec.pcm_s16le'],
};
const containers = {
  mp4: ['MP4', 'tech.container.mp4'],
  matroska: ['Matroska (MKV)', 'tech.container.matroska'],
  avi: ['AVI', 'tech.container.avi'],
  mpegts: ['MPEG-TS', 'tech.container.mpegts'],
  mov: ['QuickTime (MOV)', 'tech.container.mov'],
};
const ranges = {
  sdr: ['SDR', 'tech.range.sdr'],
  hdr10: ['HDR10', 'tech.range.hdr10'],
  hlg: ['HLG', 'tech.range.hlg'],
};
const primaries = {
  bt709: ['BT.709', 'tech.primaries.bt709'],
  bt2020: ['BT.2020', 'tech.primaries.bt2020'],
  smpte170m: ['BT.601 (NTSC)', 'tech.primaries.smpte170m'],
  bt470bg: ['BT.601 (PAL)', 'tech.primaries.bt470bg'],
  'smpte432': ['Display P3', 'tech.primaries.smpte432'],
};
const transfers = {
  bt709: ['BT.709', 'tech.transfer.bt709'],
  smpte2084: ['PQ (SMPTE ST 2084)', 'tech.transfer.smpte2084'],
  'arib-std-b67': ['HLG', 'tech.transfer.arib-std-b67'],
  smpte170m: ['BT.601', 'tech.transfer.smpte170m'],
  iec61966_2_1: ['sRGB', 'tech.transfer.iec61966_2_1'],
  'bt2020-10': ['BT.2020 (10-bit)', 'tech.transfer.bt2020-10'],
};
const matrices = {
  bt709: ['BT.709', 'tech.matrix.bt709'],
  bt2020nc: ['BT.2020 (non-constant)', 'tech.matrix.bt2020nc'],
  smpte170m: ['BT.601', 'tech.matrix.smpte170m'],
  bt470bg: ['BT.601', 'tech.matrix.bt470bg'],
};
const colorRanges = {
  tv: ['Limited (16–235)', 'tech.color-range.tv'],
  pc: ['Full (0–255)', 'tech.color-range.pc'],
};
const layouts = {
  mono: ['Mono', 'tech.layout.mono'],
  stereo: ['Stereo', 'tech.layout.stereo'],
  '2.1': ['2.1', 'tech.layout.2.1'],
  '5.1': ['5.1', 'tech.layout.5.1'],
  '5.1(side)': ['5.1', 'tech.layout.5.1(side)'],
  '6.1': ['6.1', 'tech.layout.6.1'],
  '7.1': ['7.1', 'tech.layout.7.1'],
};
const chromas = ['4:2:0', '4:2:2', '4:4:4'];
const channelLayouts = { 1: 'mono', 2: 'stereo', 6: '5.1', 8: '7.1' };

// name is a value's name (some have one per language: tech.….name); hint
// is what it means, in the interface's language.
const name = (table, v) => (!table[v] ? v || '' : has(table[v][1] + '.name') ? t(table[v][1] + '.name') : table[v][0]);
const hint = (table, v) => (table[v] ? t(table[v][1]) : '');

// containerName is "Matroska (MKV)" for "matroska".
export const containerName = (c) => name(containers, c);

// codecName is "H.264 (AVC)" for "h264"; unknown codecs in capitals.
export function codecName(c) {
  return codecs[c] ? codecs[c][0] : c ? c.toUpperCase() : t('lang.unknown-short');
}

// bytes is "1.2 GB".
export function bytes(n) {
  if (!n) return '';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1000 && i < units.length - 1) {
    n /= 1000;
    i++;
  }
  return (i === 0 || n >= 100 ? Math.round(n) : n.toFixed(1)) + ' ' + units[i];
}

// bitrate is "1.9 Mb/s" or "640 kb/s".
export function bitrate(bps) {
  if (!bps) return '';
  return bps >= 1e6 ? (bps / 1e6).toFixed(1) + ' Mb/s' : Math.round(bps / 1000) + ' kb/s';
}

// resolution is "1280 × 720 (720p)", by width so a wide 1920 × 800 is 1080p.
export function resolution(w, h) {
  if (!w || !h) return '';
  const n = w >= 3800 ? '4K' : w >= 2500 ? '1440p' : w >= 1900 ? '1080p' : w >= 1260 ? '720p' : 'SD';
  return `${w} × ${h} (${n})`;
}

const nits = (n) => t('tech.nits', { n: n >= 10 ? Math.round(n).toLocaleString('en') : Number(n.toFixed(4)) });

// techGroups is the video's details as [{ id, name, rows: [[label, value, hint]] }],
// leaving out what is not known.
export function techGroups(video) {
  const x = video.tech || {};
  const c = x.color || {};
  const rows = (list) => list.filter(([, v]) => v !== '' && v != null);
  const state = x.encoded ? ['tech.state.encoded', 'tech.state.encoded.hint'] : ['tech.state.waiting', 'tech.state.waiting.hint'];
  const bits = x.bit_depth ? t('tech.bits', { n: x.bit_depth, levels: (2 ** x.bit_depth).toLocaleString('en') }) : '';
  const bitsHint = x.bit_depth >= 10 ? t('tech.bits.10') : x.bit_depth ? t('tech.bits.8') : '';
  const L = (k) => t('tech.label.' + k);
  const groups = [
    {
      id: 'file',
      rows: rows([
        [L('state'), t(state[0]), t(state[1])],
        [L('container'), name(containers, x.container), hint(containers, x.container)],
        [L('size'), bytes(video.size_bytes), ''],
        [L('length'), video.duration_ms ? clock(video.duration_ms) : '', ''],
        [L('bitrate'), bitrate(x.bitrate_bps), t('tech.hint.bitrate')],
        [L('path'), x.file || '', ''],
        [L('came-as'), x.source_name || '', t('tech.hint.came-as')],
        [L('original-size'), x.source_size && x.source_size !== video.size_bytes ? bytes(x.source_size) : '', ''],
      ]),
    },
    {
      id: 'video',
      rows: rows([
        [L('codec'), x.codec ? codecName(x.codec) : '', hint(codecs, x.codec)],
        [L('profile'), c.profile || '', t('tech.hint.profile')],
        [L('resolution'), resolution(video.width, video.height), t('tech.hint.resolution')],
        [L('frame-rate'), x.fps ? `${Number(x.fps.toFixed(3))} fps` : '',
          x.fps && Math.abs(x.fps - 23.976) < 0.01 ? t('tech.hint.film-rate') : t('tech.hint.frame-rate')],
      ]),
    },
    {
      id: 'colour',
      rows: rows([
        [L('dynamic-range'), name(ranges, video.hdr), hint(ranges, video.hdr)],
        [L('bit-depth'), bits, bitsHint],
        [L('chroma'), c.chroma || '', chromas.includes(c.chroma) ? t('tech.chroma.' + c.chroma) : ''],
        [L('primaries'), name(primaries, c.primaries), hint(primaries, c.primaries) || t('tech.hint.primaries')],
        [L('transfer'), name(transfers, c.transfer), hint(transfers, c.transfer) || t('tech.hint.transfer')],
        [L('matrix'), name(matrices, c.matrix), hint(matrices, c.matrix)],
        [L('range'), name(colorRanges, c.range), hint(colorRanges, c.range)],
        [L('pix-fmt'), c.pix_fmt || '', t('tech.hint.pix-fmt')],
        [L('mastering'), c.mastering_max_nits ? t('tech.range-nits', { from: nits(c.mastering_min_nits || 0), to: nits(c.mastering_max_nits) }) : '',
          t('tech.hint.mastering')],
        ['MaxCLL', c.max_cll ? nits(c.max_cll) : '', t('tech.hint.max-cll')],
        ['MaxFALL', c.max_fall ? nits(c.max_fall) : '', t('tech.hint.max-fall')],
        ['Dolby Vision', c.dolby_vision ? t('tech.dolby-vision', { n: c.dolby_vision }) : '', t('tech.hint.dolby-vision')],
      ]),
    },
    {
      id: 'audio',
      rows: (video.audio || []).map((a, i) => {
        const lay = layouts[a.layout] ? a.layout : channelLayouts[a.channels];
        const parts = [
          languageName(a.language),
          a.codec ? codecName(a.codec) : '',
          lay ? name(layouts, lay) : t('audio.channels', { n: a.channels }),
          a.sample_rate ? `${a.sample_rate / 1000} kHz` : '',
          a.bit_rate ? bitrate(a.bit_rate) : '',
          a.label,
        ];
        const hints = [
          hint(codecs, a.codec),
          lay ? hint(layouts, lay) : '',
          a.sample_rate === 48000 ? t('tech.hint.48k') : a.sample_rate === 44100 ? t('tech.hint.44k') : '',
        ];
        return [t(i === 0 ? 'tech.track-first' : 'tech.track', { n: i + 1 }), parts.filter(Boolean).join(' · '), hints.filter(Boolean).join(' ')];
      }),
    },
    {
      id: 'subtitles',
      rows: (video.subtitles || []).map((s) => [
        languageName(s.language),
        [sourceName(s.source), s.sync?.length ? t('tech.synced-points', { n: s.sync.length }) : ''].filter(Boolean).join(' · '),
        '',
      ]),
    },
    { id: 'ids', rows: rows([[t('tech.label.video'), video.id, ''], [t('tech.label.title'), video.title_id, '']]) },
  ];
  return groups.filter((g) => g.rows.length > 0).map((g) => ({ ...g, name: t('tech.group.' + g.id) }));
}
