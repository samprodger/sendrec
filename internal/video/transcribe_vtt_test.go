package video

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFormatVTTTimestamp(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{0, "00:00:00.000"},
		{1.5, "00:00:01.500"},
		{61.25, "00:01:01.250"},
		{3725.125, "01:02:05.125"},
		{-5, "00:00:00.000"},
		{59.9999, "00:01:00.000"},
		{3599.9999, "01:00:00.000"},
		{59.9994, "00:00:59.999"},
	}
	for _, tc := range tests {
		got := formatVTTTimestamp(tc.in)
		if got != tc.want {
			t.Errorf("formatVTTTimestamp(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSegmentsToVTT(t *testing.T) {
	segments := []TranscriptSegment{
		{Start: 0, End: 1.5, Text: "Hello world"},
		{Start: 1.5, End: 3.2, Text: "How are you"},
	}
	got := segmentsToVTT(segments)
	want := "WEBVTT\n\n00:00:00.000 --> 00:00:01.500\nHello world\n\n00:00:01.500 --> 00:00:03.200\nHow are you\n\n"
	if got != want {
		t.Errorf("segmentsToVTT mismatch:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestSegmentsToVTT_WithSpeaker(t *testing.T) {
	got := segmentsToVTT([]TranscriptSegment{
		{Start: 0, End: 1.5, Text: "Hello world", Speaker: "Alice"},
		{Start: 1.5, End: 3, Text: "No speaker here"},
	})
	want := "WEBVTT\n\n" +
		"00:00:00.000 --> 00:00:01.500\n<v Alice>Hello world\n\n" +
		"00:00:01.500 --> 00:00:03.000\nNo speaker here\n\n"
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

// A provider can return one segment covering a whole paragraph. The VTT must
// still carry short cues: at most two lines of 42 characters and 7 seconds.
func TestSegmentsToVTT_SplitsLongSegments(t *testing.T) {
	text := strings.Repeat("the quick brown fox jumps over the lazy dog ", 8)
	segments := []TranscriptSegment{
		{Start: 10, End: 40, Text: strings.TrimSpace(text), Speaker: "Alice"},
	}

	got := segmentsToVTT(segments)

	cues := strings.Split(strings.TrimSpace(strings.TrimPrefix(got, "WEBVTT")), "\n\n")
	if len(cues) < 5 {
		t.Fatalf("want a 30s segment split into at least 5 cues, got %d:\n%s", len(cues), got)
	}
	var words []string
	prevEnd := 10.0
	for i, cue := range cues {
		lines := strings.Split(cue, "\n")
		start, end, ok := parseTimingLine(lines[0])
		if !ok {
			t.Fatalf("cue %d has no timing line: %q", i, cue)
		}
		if end-start > 7.0 {
			t.Errorf("cue %d lasts %.3fs, want at most 7s: %q", i, end-start, cue)
		}
		if start != prevEnd {
			t.Errorf("cue %d starts at %.3f, want %.3f", i, start, prevEnd)
		}
		prevEnd = end
		textLines := lines[1:]
		if len(textLines) > 2 {
			t.Errorf("cue %d has %d lines, want at most 2: %q", i, len(textLines), cue)
		}
		if !strings.HasPrefix(textLines[0], "<v Alice>") {
			t.Errorf("cue %d lost its speaker: %q", i, cue)
		}
		for j, line := range textLines {
			line = strings.TrimPrefix(line, "<v Alice>")
			if n := utf8.RuneCountInString(line); n > 42 {
				t.Errorf("cue %d line %d has %d characters, want at most 42: %q", i, j, n, line)
			}
			words = append(words, strings.Fields(line)...)
		}
	}
	if prevEnd != 40 {
		t.Errorf("last cue ends at %.3f, want 40", prevEnd)
	}
	if strings.Join(words, " ") != strings.TrimSpace(text) {
		t.Errorf("splitting changed the text:\n%s", got)
	}
}

func TestSegmentsToVTT_SplitsLongSegmentWithoutTimings(t *testing.T) {
	// Providers that return only a bare transcript give a segment at 0 to 0.
	text := strings.TrimSpace(strings.Repeat("no timings were given for this text ", 6))
	got := segmentsToVTT([]TranscriptSegment{{Text: text}})
	if n := strings.Count(got, " --> "); n < 3 {
		t.Errorf("want the text split into at least 3 cues, got %d:\n%s", n, got)
	}
}
