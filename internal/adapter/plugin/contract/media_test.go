// SPDX-License-Identifier: AGPL-3.0-only

package contract_test

import (
	"context"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/adapter/media/native"
	"github.com/mycroblog/my/internal/adapter/plugin/client"
	"github.com/mycroblog/my/internal/adapter/plugin/contract"
	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	"github.com/mycroblog/my/internal/adapter/plugin/kind"
	"github.com/mycroblog/my/internal/app/media"
)

func runMedia(t *testing.T, o fakeplugin.Options) map[string]contract.Result {
	t.Helper()
	out := map[string]contract.Result{}
	for _, k := range []string{kind.MediaImage, kind.MediaVideo, kind.MediaAudio} {
		for name, r := range runMediaKind(t, k, o) {
			out[name] = r
		}
	}
	return out
}

func runMediaKind(t *testing.T, name string, o fakeplugin.Options) map[string]contract.Result {
	t.Helper()
	k, _ := kind.ByName(name)
	h, _ := fakeplugin.Connect(o)
	conn, err := client.New(client.Options{Kind: k, Destination: kind.Destination{Address: fakeplugin.ServeTCP(t, h)}, KeepDetail: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	out := map[string]contract.Result{}
	contract.Run(t.Context(), k, contract.Env{Conn: conn, Protocol: k.Protocol}, func(r contract.Result) { out[r.Case] = r })
	return out
}

var mediaCaseNames = []string{"process_photo", "process_emoji", "process_animation", "remux_video", "remux_audio"}

func TestMediaCases(t *testing.T) {
	results := runMedia(t, fakeplugin.Options{Media: native.New(native.Options{})})
	for _, name := range append([]string{"reachable", "describe", "placeholder"}, mediaCaseNames...) {
		if r := results[name]; r.Outcome != contract.Pass {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// A plugin's placeholder that the server would refuse fails the case, and a plugin without Placeholder passes it.
func TestMediaPlaceholderCase(t *testing.T) {
	results := runMediaKind(t, kind.MediaImage, fakeplugin.Options{Media: flat{native.New(native.Options{})}})
	if r := results["placeholder"]; r.Outcome != contract.Fail || !strings.Contains(r.Detail, "not those of the image") {
		t.Errorf("placeholder of other dimensions: %+v", r)
	}
	results = runMediaKind(t, kind.MediaImage, fakeplugin.Options{Media: native.New(native.Options{}), MediaNoPlaceholder: true})
	if r := results["placeholder"]; r.Outcome != contract.Pass {
		t.Errorf("placeholder of a plugin without it: %+v", r)
	}
}

// flat is a plugin's processor whose placeholder is of other dimensions than the image's.
type flat struct {
	*native.Processor
}

func (f flat) Placeholder(ctx context.Context, data []byte, limits media.Limits, sizes media.Sizes, req media.Request) (media.Placeholder, error) {
	out, err := f.Processor.Placeholder(ctx, data, limits, sizes, req)
	out.Width++
	return out, err
}

// keeping is a plugin's processor that hands back the upload as its large output, with its metadata: the server's checks
// accept it, and the cases do not.
type keeping struct {
	*native.Processor
}

func (k keeping) Process(ctx context.Context, data []byte, limits media.Limits, sizes media.Sizes, req media.Request) (media.Output, error) {
	out, err := k.Processor.Process(ctx, data, limits, sizes, req)
	if err != nil || media.Sniff(data) != media.FormatJPEG {
		return out, err
	}
	probe, err := k.Inspect(ctx, data, limits)
	if err != nil {
		return out, err
	}
	out.Still.Large = media.Variant{Data: data, ContentType: "image/jpeg", Width: probe.Width, Height: probe.Height}
	return out, nil
}

func (k keeping) Remux(ctx context.Context, data []byte, limits media.AVLimits) (media.AVOutput, error) {
	probe, err := k.InspectAV(ctx, data, limits)
	return media.AVOutput{AVProbe: probe, Data: data}, err
}

func TestMediaCasesFindTheLocation(t *testing.T) {
	results := runMedia(t, fakeplugin.Options{Media: keeping{native.New(native.Options{})}})
	for name, want := range map[string]string{
		"process_photo": "MY-PLUGIN-TEST-LOCATION",
		"remux_video":   "the location of the video came back",
		"remux_audio":   "the tags of the file came back",
	} {
		if r := results[name]; r.Outcome != contract.Fail || !strings.Contains(r.Detail, want) {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// A plugin that breaks the rules of the output fails the case with the reason the server would refuse it.
func TestMediaCasesReportAnOutputTheServerRefuses(t *testing.T) {
	results := runMedia(t, fakeplugin.Options{Media: native.New(native.Options{}), MediaUnderstate: true})
	for _, name := range mediaCaseNames {
		if r := results[name]; r.Outcome != contract.Fail || !strings.Contains(r.Detail, "longer than its declared") {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// keepingTags is a plugin's processor that removes the location of a video but hands back its title in a free box.
type keepingTags struct {
	*native.Processor
}

func (k keepingTags) Remux(ctx context.Context, data []byte, limits media.AVLimits) (media.AVOutput, error) {
	out, err := k.Processor.Remux(ctx, data, limits)
	if err != nil {
		return out, err
	}
	title := []byte("MY-PLUGIN-TEST-LOCATION-35.6812N-139.7671E")
	out.Data = append(binary.BigEndian.AppendUint32(out.Data, uint32(8+len(title))), "free"...) //nolint:gosec // a few dozen bytes
	out.Data = append(out.Data, title...)
	return out, nil
}

func TestMediaVideoCaseFindsTheTags(t *testing.T) {
	results := runMediaKind(t, kind.MediaVideo, fakeplugin.Options{Media: keepingTags{native.New(native.Options{})}})
	if r := results["remux_video"]; r.Outcome != contract.Fail || !strings.Contains(r.Detail, "the tags of the video came back") {
		t.Errorf("remux_video: %+v", r)
	}
}
