// SPDX-License-Identifier: AGPL-3.0-only

package native

import (
	"bytes"
	"testing"

	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/pkg/testkit"
)

// remuxAV runs the parser of data's container without the recovery of Processor.Remux, so that
// fuzzing finds panics.
func remuxAV(data []byte) (media.AVOutput, error) {
	limits := media.DefaultAVLimits()
	var buf bytes.Buffer
	var out media.AVOutput
	var err error
	switch media.SniffAV(data) {
	case media.FormatMP4:
		var f *mp4File
		if f, err = parseMP4(data, limits); err == nil {
			out, err = media.AVOutput{AVProbe: f.probe}, f.write(&buf, data)
		}
	case media.FormatWebM:
		var f *webmFile
		if f, err = parseWebM(data, limits); err == nil {
			out, err = media.AVOutput{AVProbe: f.probe}, f.write(&buf)
		}
	case media.FormatMP3:
		out, err = remuxMP3(data, limits, &buf)
	case media.FormatOgg:
		out, err = remuxOgg(data, limits, &buf)
	default:
		return media.AVOutput{}, media.ErrUnsupportedFormat
	}
	if err != nil {
		return media.AVOutput{}, err
	}
	out.Data = buf.Bytes()
	return out, nil
}

// FuzzRemux checks that no input panics a parser, that every failure is a rejection, and that
// a remuxed file parses again into the same probe.
func FuzzRemux(f *testing.F) {
	f.Add(testkit.MP4File(testkit.MP4Options{VideoCodec: "avc1", AudioCodec: "mp4a", Width: 64, Height: 48, Frames: 4, Seconds: 1, Cover: []byte("cover")}))
	f.Add(testkit.MP4File(testkit.MP4Options{AudioCodec: "mp4a", Seconds: 1, QuickTime: true}))
	f.Add(testkit.WebMFile(testkit.WebMOptions{VideoCodec: "V_VP9", AudioCodec: "A_OPUS", Width: 64, Height: 48, Frames: 4, Seconds: 1}))
	f.Add(testkit.WebMFile(testkit.WebMOptions{AudioCodec: "A_VORBIS", Frames: 4, Seconds: 1, NoDuration: true}))
	f.Add(testkit.MP3File(4, []byte("cover")))
	f.Add(testkit.OggOpusFile(0.5))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := remuxAV(data)
		if err != nil {
			if !media.Rejected(err) {
				t.Fatalf("remux failed with %v, not a rejection", err)
			}
			return
		}
		again, err := remuxAV(out.Data)
		if err != nil {
			t.Fatalf("the remuxed file does not parse: %v", err)
		}
		if again.AVProbe != out.AVProbe {
			t.Fatalf("the remuxed file parses into %+v, the source into %+v", again.AVProbe, out.AVProbe)
		}
	})
}
