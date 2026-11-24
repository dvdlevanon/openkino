// A video's technical details in words, grouped for the title page and the
// player's info drawer, each with a short explanation for people learning
// what the numbers mean. Pure, tested with `node --test`.
import { languageName, sourceName } from './catalog.js';
import { clock } from './format.js';

// [name, what it is]
const codecs = {
  av1: ['AV1', 'Open and royalty-free (2018); about a third smaller than HEVC for the same quality. What openkino encodes to.'],
  h264: ['H.264 (AVC)', 'The most widely played video codec (2003). Plays everywhere, but needs about twice the size of AV1.'],
  hevc: ['H.265 (HEVC)', 'About half the size of H.264 for the same quality (2013); common for 4K and HDR. Not every browser plays it.'],
  vp9: ['VP9', "Google's open codec (2013), used by YouTube; about as efficient as HEVC."],
  vp8: ['VP8', 'An older open codec (2010).'],
  mpeg4: ['MPEG-4 Part 2', 'An old codec (DivX, Xvid era, ~2000). Browsers do not play it.'],
  mpeg2video: ['MPEG-2', 'The DVD codec (1995). Browsers do not play it.'],
  vc1: ['VC-1', "Microsoft's codec, found on some early Blu-rays."],
  aac: ['AAC', 'The standard audio codec of MP4: every browser plays it.'],
  ac3: ['Dolby Digital (AC-3)', 'The DVD and Blu-ray surround format. Browsers do not play it.'],
  eac3: ['Dolby Digital Plus (E-AC-3)', 'The streaming successor of AC-3; can carry Dolby Atmos. Most browsers do not play it.'],
  truehd: ['Dolby TrueHD', 'Lossless Blu-ray audio, often with Atmos. Browsers do not play it.'],
  dts: ['DTS', 'A Blu-ray surround format, rival of Dolby Digital. Browsers do not play it.'],
  mp3: ['MP3', 'The classic music codec; browsers play it.'],
  mp2: ['MP2', 'An old broadcast audio codec.'],
  opus: ['Opus', 'A modern open audio codec, very efficient at low bitrates.'],
  vorbis: ['Vorbis', 'An older open audio codec, the one before Opus.'],
  flac: ['FLAC', 'Lossless: the exact original sound, about half the size of uncompressed.'],
  pcm_s16le: ['PCM', 'Uncompressed audio: exact but large.'],
};
const containers = {
  mp4: ['MP4', 'The box the streams are packed in. MP4 plays in every browser.'],
  matroska: ['Matroska (MKV)', 'A flexible box that holds any codec and many tracks; not every browser opens it.'],
  avi: ['AVI', 'An old box from the 1990s.'],
  mpegts: ['MPEG-TS', 'The broadcast box, used by TV and Blu-ray (m2ts).'],
  mov: ['QuickTime (MOV)', "Apple's box, close kin of MP4."],
};
const ranges = {
  sdr: ['SDR', 'Standard dynamic range: graded for screens of about 100 nits. What most video is; looks right on any screen.'],
  hdr10: ['HDR10', 'High dynamic range: highlights up to 1,000 nits and more, and a wider range of colours. Needs an HDR screen to look as meant.'],
  hlg: ['HLG', 'Hybrid Log-Gamma: HDR made for TV broadcast. Unlike HDR10 it also looks fine on an SDR screen.'],
};
const primaries = {
  bt709: ['BT.709', 'The colours of HD video, about the same as sRGB on computers.'],
  bt2020: ['BT.2020', 'A much wider set of colours (deeper reds and greens), used with 4K and HDR.'],
  smpte170m: ['BT.601 (NTSC)', 'The colours of SD video in America and Japan.'],
  bt470bg: ['BT.601 (PAL)', 'The colours of SD video in Europe.'],
  'smpte432': ['Display P3', 'The cinema and Apple colours, between BT.709 and BT.2020.'],
};
const transfers = {
  bt709: ['BT.709', 'The usual SDR curve that turns stored values into brightness (a "gamma").'],
  smpte2084: ['PQ (SMPTE ST 2084)', 'The HDR10 curve: each value means an exact brightness, up to 10,000 nits.'],
  'arib-std-b67': ['HLG', 'The HLG curve: like SDR in the darks, extra room for bright highlights.'],
  smpte170m: ['BT.601', 'The SD video curve, close to BT.709.'],
  iec61966_2_1: ['sRGB', 'The computer-screen curve.'],
  'bt2020-10': ['BT.2020 (10-bit)', 'The SDR curve of BT.2020, same shape as BT.709.'],
};
const matrices = {
  bt709: ['BT.709', 'How red, green and blue are turned into brightness (Y) plus two colour differences (Cb, Cr) for HD.'],
  bt2020nc: ['BT.2020 (non-constant)', 'The same idea as BT.709, with weights for the wide BT.2020 colours.'],
  smpte170m: ['BT.601', 'The SD weights for brightness and colour difference.'],
  bt470bg: ['BT.601', 'The SD weights for brightness and colour difference.'],
};
const colorRanges = {
  tv: ['Limited (16–235)', 'Black is stored as 16 and white as 235 (8-bit), as TV has always done. The usual for video.'],
  pc: ['Full (0–255)', 'Black is 0 and white 255, as on computers. Rare in films; shown wrong if a player expects limited.'],
};
const chromas = {
  '4:2:0': 'Colour is stored at a quarter of the resolution (half width, half height): the eye sees detail in brightness far more than in colour. The usual for video.',
  '4:2:2': 'Colour at half the width: used in studios and cameras.',
  '4:4:4': 'Colour at full resolution: no detail thrown away; rare outside editing.',
};
const layouts = {
  mono: ['Mono', '1 channel: the same sound from every speaker.'],
  stereo: ['Stereo', '2 channels: left and right.'],
  '2.1': ['2.1', 'Left, right and a subwoofer (the .1).'],
  '5.1': ['5.1', '6 channels: front left, centre (mostly dialogue), front right, two surrounds, and the subwoofer (the .1, low effects only).'],
  '5.1(side)': ['5.1', '6 channels: front left, centre (mostly dialogue), front right, two side surrounds, and the subwoofer (the .1, low effects only).'],
  '6.1': ['6.1', '5.1 plus a back centre speaker.'],
  '7.1': ['7.1', '8 channels: 5.1 plus two rear surrounds, for big rooms.'],
};
const channelLayouts = { 1: 'mono', 2: 'stereo', 6: '5.1', 8: '7.1' };

const name = (table, v) => (table[v] ? table[v][0] : v || '');
const hint = (table, v) => (table[v] ? table[v][1] : '');

// codecName is "H.264 (AVC)" for "h264"; unknown codecs in capitals.
export function codecName(c) {
  return codecs[c] ? codecs[c][0] : c ? c.toUpperCase() : 'Unknown';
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

const nits = (n) => (n >= 10 ? Math.round(n).toLocaleString('en') : Number(n.toFixed(4))) + ' nits';

// techGroups is the video's details as [{ name, rows: [[label, value, hint]] }],
// leaving out what is not known.
export function techGroups(video) {
  const t = video.tech || {};
  const c = t.color || {};
  const rows = (list) => list.filter(([, v]) => v !== '' && v != null);
  const state = t.encoded
    ? ['Encoded (AV1)', 'Meets the media spec: AV1 video, AAC audio, in an MP4.']
    : ['Waiting for its AV1 encode', 'Plays the file as it came until encode.sh encodes it; the Encode queue sets the order.'];
  const bits = t.bit_depth
    ? `${t.bit_depth}-bit (${(2 ** t.bit_depth).toLocaleString('en')} levels per channel)`
    : '';
  const bitsHint = t.bit_depth >= 10
    ? 'Smooth gradients in skies and shadows, with no visible steps (banding). HDR needs at least 10 bits.'
    : t.bit_depth
      ? 'Enough for SDR; gentle gradients like skies can show steps (banding).'
      : '';
  const groups = [
    {
      name: 'File',
      rows: rows([
        ['State', state[0], state[1]],
        ['Container', name(containers, t.container), hint(containers, t.container)],
        ['Size', bytes(video.size_bytes), ''],
        ['Length', video.duration_ms ? clock(video.duration_ms) : '', ''],
        ['Bitrate', bitrate(t.bitrate_bps), 'Bits per second of video and audio together, on average: more is usually better quality, for the same codec.'],
        ['Path', t.file || '', ''],
        ['Came as', t.source_name || '', 'The file name it arrived with: release names often say the source (BluRay, WEB-DL) and the group that made it.'],
        ['Original size', t.source_size && t.source_size !== video.size_bytes ? bytes(t.source_size) : '', ''],
      ]),
    },
    {
      name: 'Video',
      rows: rows([
        ['Codec', t.codec ? codecName(t.codec) : '', hint(codecs, t.codec)],
        ['Profile', c.profile || '', 'The set of codec features the encoder used; players must support it.'],
        ['Resolution', resolution(video.width, video.height), 'Pixels across × down. Films are often wider than 16:9, so 1080p can be 1920 × 800.'],
        ['Frame rate', t.fps ? `${Number(t.fps.toFixed(3))} fps` : '', t.fps && Math.abs(t.fps - 23.976) < 0.01 ? 'Film is shot at 24 frames a second; 23.976 is the TV-friendly version of it.' : 'Pictures per second.'],
      ]),
    },
    {
      name: 'Colour',
      rows: rows([
        ['Dynamic range', name(ranges, video.hdr), hint(ranges, video.hdr)],
        ['Bit depth', bits, bitsHint],
        ['Chroma subsampling', c.chroma || '', chromas[c.chroma] || ''],
        ['Colour primaries', name(primaries, c.primaries), hint(primaries, c.primaries) || 'Which red, green and blue the colours are made of.'],
        ['Transfer curve', name(transfers, c.transfer), hint(transfers, c.transfer) || 'How stored values turn into brightness.'],
        ['Matrix', name(matrices, c.matrix), hint(matrices, c.matrix)],
        ['Range', name(colorRanges, c.range), hint(colorRanges, c.range)],
        ['Pixel format', c.pix_fmt || '', 'ffmpeg\'s name for all of the above at once: "yuv" is brightness + colour difference, "420" the subsampling, "10le" 10 bits.'],
        ['Mastering display', c.mastering_max_nits ? `${nits(c.mastering_min_nits || 0)} to ${nits(c.mastering_max_nits)}` : '',
          'The black and peak white of the screen the film was colour-graded on. A nit is one candela per square metre; a phone screen reaches about 1,000.'],
        ['MaxCLL', c.max_cll ? nits(c.max_cll) : '', 'Maximum content light level: the brightest single pixel in the whole film.'],
        ['MaxFALL', c.max_fall ? nits(c.max_fall) : '', 'Maximum frame-average light level: the brightest frame, on average over its pixels.'],
        ['Dolby Vision', c.dolby_vision ? `profile ${c.dolby_vision} in the source` : '',
          'Dynamic HDR metadata, scene by scene. openkino keeps the HDR10 base and drops the Dolby Vision layer.'],
      ]),
    },
    {
      name: 'Audio',
      rows: (video.audio || []).map((a, i) => {
        const lay = layouts[a.layout] ? a.layout : channelLayouts[a.channels];
        const parts = [
          languageName(a.language),
          a.codec ? codecName(a.codec) : '',
          lay ? name(layouts, lay) : `${a.channels} channels`,
          a.sample_rate ? `${a.sample_rate / 1000} kHz` : '',
          a.bit_rate ? bitrate(a.bit_rate) : '',
          a.label,
        ];
        const hints = [
          hint(codecs, a.codec),
          lay ? hint(layouts, lay) : '',
          a.sample_rate === 48000 ? '48 kHz: 48,000 samples a second, the standard for film.' : a.sample_rate === 44100 ? '44.1 kHz: the CD rate.' : '',
        ];
        return [`Track ${i + 1}${i === 0 ? ' (plays first)' : ''}`, parts.filter(Boolean).join(' · '), hints.filter(Boolean).join(' ')];
      }),
    },
    {
      name: 'Subtitles',
      rows: (video.subtitles || []).map((s) => [
        languageName(s.language),
        [sourceName(s.source), s.sync?.length ? `synced by hand (${s.sync.length} point${s.sync.length === 1 ? '' : 's'})` : '']
          .filter(Boolean)
          .join(' · '),
        '',
      ]),
    },
    { name: 'IDs', rows: rows([['Video', video.id, ''], ['Title', video.title_id, '']]) },
  ];
  return groups.filter((g) => g.rows.length > 0);
}
