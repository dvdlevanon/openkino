package api

import (
	"testing"

	"github.com/dvdlevanon/openkino/internal/ingest"
	"github.com/dvdlevanon/openkino/internal/store/catalog"
)

func TestPlays(t *testing.T) {
	aac := []catalog.AudioTrack{{Codec: "aac"}}
	tests := []struct {
		name string
		v    catalog.Video
		want bool
	}{
		{"encoded", catalog.Video{Container: "mp4", Codec: "av1", AudioTracks: aac}, true},
		{"h264 in mkv", catalog.Video{Container: "matroska", Codec: "h264", AudioTracks: aac}, true},
		{"hevc", catalog.Video{Container: "mp4", Codec: "hevc", AudioTracks: aac}, false},
		{"avi", catalog.Video{Container: "avi", Codec: "h264", AudioTracks: aac}, false},
		{"mpeg4", catalog.Video{Container: "mp4", Codec: "mpeg4", AudioTracks: aac}, false},
		{"ac3 first", catalog.Video{Container: "mp4", Codec: "h264", AudioTracks: []catalog.AudioTrack{{Codec: "ac3"}, {Codec: "aac"}}}, false},
		{"aac first", catalog.Video{Container: "mp4", Codec: "h264", AudioTracks: []catalog.AudioTrack{{Codec: "aac"}, {Codec: "dts"}}}, true},
		{"silent", catalog.Video{Container: "mp4", Codec: "h264"}, true},
		{"not probed", catalog.Video{}, true},
	}
	for _, tt := range tests {
		if got := ingest.Plays(&tt.v); got != tt.want {
			t.Errorf("%s: plays = %v, want %v", tt.name, got, tt.want)
		}
	}
	series := &catalog.Title{Videos: []catalog.Video{{Codec: "hevc"}, {Codec: "h264"}}}
	if !playable(series) {
		t.Error("a series with one playable episode is not playable")
	}
}
