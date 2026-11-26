#!/usr/bin/env bash
# Generates tiny media fixtures with ffmpeg's test sources.
#
#   testdata/gen-media.sh <out-dir>
#
# Every clip is 2 seconds at 320x180 so the whole set takes a few seconds to
# build. Output is not committed: tests call internal/testkit/media, which runs
# this script once and regenerates when the script changes.
#
# To add a fixture: add a function below and call it from main. Keep it tiny,
# and describe what it is for in one comment line.
set -euo pipefail

out=${1:?usage: gen-media.sh <out-dir>}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
subs="$here/subs"
mkdir -p "$out"

export SVT_LOG=1 # SVT-AV1: errors only
ff() { ffmpeg -nostdin -hide_banner -loglevel error -y "$@"; }

# Shared inputs: a moving test pattern and two tones.
video_src=(-f lavfi -i "testsrc2=size=320x180:rate=24:duration=2")
tone_a=(-f lavfi -i "sine=frequency=440:sample_rate=48000:duration=2,aformat=channel_layouts=stereo")
tone_b=(-f lavfi -i "sine=frequency=660:sample_rate=48000:duration=2,aformat=channel_layouts=stereo")

# H.264 + AAC stereo in MKV: the common case, needs a full encode.
h264_aac_mkv() {
	ff "${video_src[@]}" "${tone_a[@]}" -map 0 -map 1 \
		-c:v libx264 -preset ultrafast -pix_fmt yuv420p -c:a aac -b:a 64k \
		-metadata:s:a:0 language=eng "$out/h264_aac.mkv"
}

# AV1 10-bit + AAC in MP4 with faststart: already compliant.
av1_aac_mp4() {
	ff "${video_src[@]}" "${tone_a[@]}" -map 0 -map 1 \
		-c:v libsvtav1 -preset 12 -crf 50 -pix_fmt yuv420p10le -c:a aac -b:a 64k \
		-metadata:s:a:0 language=eng -movflags +faststart "$out/av1_aac.mp4"
}

# AV1 + AAC in MP4 without faststart: needs only a remux.
av1_aac_nofaststart_mp4() {
	ff "${video_src[@]}" "${tone_a[@]}" -map 0 -map 1 \
		-c:v libsvtav1 -preset 12 -crf 50 -pix_fmt yuv420p10le -c:a aac -b:a 64k \
		-metadata:s:a:0 language=eng "$out/av1_aac_nofaststart.mp4"
}

# AV1 + Opus in MKV: video is fine, audio must become AAC.
av1_opus_mkv() {
	ff "${video_src[@]}" "${tone_a[@]}" -map 0 -map 1 \
		-c:v libsvtav1 -preset 12 -crf 50 -pix_fmt yuv420p10le -c:a libopus -b:a 64k \
		"$out/av1_opus.mkv"
}

# Two audio tracks: English AAC 5.1 and Hebrew AC-3 stereo, with titles.
multi_audio_mkv() {
	ff "${video_src[@]}" "${tone_a[@]}" "${tone_b[@]}" -map 0 -map 1 -map 2 \
		-c:v libx264 -preset ultrafast -pix_fmt yuv420p \
		-c:a:0 aac -b:a:0 192k -ac:a:0 6 -channel_layout:a:0 5.1 -c:a:1 ac3 -b:a:1 96k -ac:a:1 2 \
		-metadata:s:a:0 language=eng -metadata:s:a:0 title="English 5.1" \
		-metadata:s:a:1 language=heb -metadata:s:a:1 title="Hebrew dub" \
		"$out/multi_audio.mkv"
}

# H.264 with AC-3 audio browsers cannot play, the original language second:
# Hindi stereo, then English 5.1. Needs a stopgap until its encode.
h264_ac3_mkv() {
	ff "${video_src[@]}" "${tone_a[@]}" "${tone_b[@]}" -map 0 -map 1 -map 2 \
		-c:v libx264 -preset ultrafast -pix_fmt yuv420p \
		-c:a ac3 -b:a:0 96k -ac:a:0 2 -b:a:1 192k -ac:a:1 6 -channel_layout:a:1 5.1 \
		-metadata:s:a:0 language=hin -metadata:s:a:1 language=eng -metadata:s:a:1 title="English 5.1" \
		"$out/h264_ac3.mkv"
}

# Embedded text subtitles: English (tagged) and Hebrew (untagged).
embedded_subs_mkv() {
	ff "${video_src[@]}" "${tone_a[@]}" -i "$subs/en.utf8.srt" -i "$subs/he.utf8.srt" \
		-map 0 -map 1 -map 2 -map 3 \
		-c:v libx264 -preset ultrafast -pix_fmt yuv420p -c:a aac -b:a 64k -c:s srt \
		-metadata:s:s:0 language=eng "$out/embedded_subs.mkv"
}

# HEVC 10-bit with HDR10 signalling and mastering metadata: HDR must stay HDR.
hevc_hdr10_mkv() {
	ff "${video_src[@]}" "${tone_a[@]}" -map 0 -map 1 \
		-c:v libx265 -preset ultrafast -pix_fmt yuv420p10le \
		-x265-params "log-level=error:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc:master-display=G(13250,34500)B(7500,3000)R(34000,16000)WP(15635,16450)L(10000000,1):max-cll=1000,400:hdr10=1" \
		-c:a aac -b:a 64k "$out/hevc_hdr10.mkv"
}

# HEVC 10-bit with HLG signalling: HLG must stay HLG.
hevc_hlg_mkv() {
	ff "${video_src[@]}" "${tone_a[@]}" -map 0 -map 1 \
		-c:v libx265 -preset ultrafast -pix_fmt yuv420p10le \
		-x265-params "log-level=error:colorprim=bt2020:transfer=arib-std-b67:colormatrix=bt2020nc" \
		-c:a aac -b:a 64k "$out/hevc_hlg.mkv"
}

# A file cut in half: probe must report it, not crash.
truncated_mkv() {
	local full="$out/h264_aac.mkv"
	head -c "$(($(stat -c %s "$full") / 2))" "$full" >"$out/truncated.mkv"
}

# An hour of a tiny still picture: a length to check against a title's
# runtime, in a few kilobytes.
hour_mkv() {
	ff -f lavfi -i color=c=black:s=16x16:r=1 -t 3600 -c:v libx264 -preset ultrafast -pix_fmt yuv420p "$out/hour.mkv"
}

# Two chapters, for the fixtures below (ffmpeg's metadata format).
chapters_meta() {
	printf ';FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=1000\ntitle=Opening\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=1000\nEND=2000\ntitle=The End\n' >"$out/chapters.txt"
}

# AV1 + Opus in MKV with chapters: a remux at ingest, which must not turn
# the chapters into a stream.
av1_opus_chapters_mkv() {
	ff "${video_src[@]}" "${tone_a[@]}" -i "$out/chapters.txt" -map 0 -map 1 -map_chapters 2 \
		-c:v libsvtav1 -preset 12 -crf 50 -pix_fmt yuv420p10le -c:a libopus -b:a 64k \
		"$out/av1_opus_chapters.mkv"
}

# H.264 + AAC in MP4 with chapters, which an MP4 keeps as a text track: a
# full encode later, as for a film placed as it came.
h264_chapters_mp4() {
	ff "${video_src[@]}" "${tone_a[@]}" -i "$out/chapters.txt" -map 0 -map 1 -map_chapters 2 \
		-c:v libx264 -preset ultrafast -pix_fmt yuv420p -c:a aac -b:a 64k \
		-metadata:s:a:0 language=eng -movflags +faststart "$out/h264_chapters.mp4"
}

# Not a video at all.
not_video() {
	printf 'this is not a video\n' >"$out/not_video.mkv"
}

main() {
	h264_aac_mkv
	av1_aac_mp4
	av1_aac_nofaststart_mp4
	av1_opus_mkv
	multi_audio_mkv
	h264_ac3_mkv
	embedded_subs_mkv
	hevc_hdr10_mkv
	hevc_hlg_mkv
	truncated_mkv
	hour_mkv
	chapters_meta
	av1_opus_chapters_mkv
	h264_chapters_mp4
	rm "$out/chapters.txt"
	not_video
}

main
