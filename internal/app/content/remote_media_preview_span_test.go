// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	domain "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/pkg/testkit"
)

// spanProcessor is a media.Processor whose Inspect reports probe, or fails with inspectErr, and
// whose Preview makes the preview of FakeMediaProcessor, or fails with previewErr.
type spanProcessor struct {
	testkit.FakeMediaProcessor
	probe      media.Probe
	inspectErr error
	previewErr error
}

func (p spanProcessor) Inspect(context.Context, []byte, media.Limits) (media.Probe, error) {
	if p.inspectErr != nil {
		return media.Probe{}, p.inspectErr
	}
	return p.probe, nil
}

func (p spanProcessor) Preview(ctx context.Context, data []byte, limits media.Limits, sizes media.Sizes, req media.Request) (media.Variant, error) {
	if p.previewErr != nil {
		return media.Variant{}, p.previewErr
	}
	return p.FakeMediaProcessor.Preview(ctx, data, limits, sizes, req)
}

// previewEnv is a media proxy that serves one remote PNG, which its remote declares as a GIF,
// with processor and tracer, and keeps no copy so that every small request makes a preview.
func previewEnv(t *testing.T, processor media.Processor, tracer kernel.Tracer) *content.MediaProxy {
	t.Helper()
	e := newProxyEnv(t)
	e.add(pngID, "https://remote.example/a.png", domain.MediaTypeImage, fakeResponse{
		header: http.Header{"Content-Type": {"image/gif"}}, body: pngData,
	})
	p, err := content.NewMediaProxy(content.ProxyDeps{
		Repository: e.repo, HTTP: e.http, Accounts: domains{ownerID: "remote.example"}, Policy: e.rej,
		Settings: func(context.Context) (content.ProxySettings, error) {
			return content.ProxySettings{Policy: content.RemoteMediaCacheNone, CacheTTL: time.Hour}, nil
		},
		Keys: [][]byte{bytes.Repeat([]byte("k"), 32)}, BaseURL: "https://social.example/",
		Processor: processor, Tracer: tracer,
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// requestSpan starts the span of the request on t's context, as the HTTP middleware does.
func requestSpan(t *testing.T, tracer *testkit.Tracer) (context.Context, testkit.RecordedSpan) {
	t.Helper()
	ctx, span := tracer.Start(t.Context(), kernel.SpanSpec{Name: "GET /media/proxy/{media_id}/{variant}", Kind: kernel.SpanServer}, kernel.Attrs{})
	t.Cleanup(func() { span.End("") })
	spans := tracer.Spans()
	return ctx, spans[len(spans)-1]
}

// openSmallCtx opens the small variant of id through proxy within ctx and reads it whole.
func openSmallCtx(ctx context.Context, t *testing.T, proxy *content.MediaProxy, id string) ([]byte, error) {
	t.Helper()
	u, err := url.Parse(proxy.URL(id, content.ProxySmall))
	if err != nil {
		t.Fatal(err)
	}
	m, err := proxy.Open(ctx, id, string(content.ProxySmall), u.Query().Get("sig"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = m.Body.Close() }()
	return io.ReadAll(m.Body)
}

// previewSpan returns the one preview span of tracer.
func previewSpan(t *testing.T, tracer *testkit.Tracer) testkit.RecordedSpan {
	t.Helper()
	if err := tracer.Err(); err != nil {
		t.Errorf("tracer: %v", err)
	}
	spans := tracer.Named(content.PreviewSpan.Name)
	if len(spans) != 1 {
		t.Fatalf("%d spans named %s, want 1; all spans: %+v", len(spans), content.PreviewSpan.Name, tracer.Spans())
	}
	return spans[0]
}

func TestMediaProxyPreviewRunsInASpanOfItsOwn(t *testing.T) {
	tracer := testkit.NewTracer()
	proxy := previewEnv(t, spanProcessor{probe: media.Probe{Format: media.FormatPNG, Width: 640, Height: 480, Frames: 1}}, tracer)
	ctx, parent := requestSpan(t, tracer)

	if _, err := openSmallCtx(ctx, t, proxy, pngID); err != nil {
		t.Fatalf("Open(small) = %v", err)
	}
	s := previewSpan(t, tracer)
	if s.Name != "my.media.preview" || s.Kind != kernel.SpanInternal {
		t.Errorf("span = %s, kind %v; want my.media.preview, internal", s.Name, s.Kind)
	}
	if s.ParentID != parent.SpanID || s.TraceID != parent.TraceID {
		t.Errorf("span parent = %s in trace %s, want the request's span %s in trace %s", s.ParentID, s.TraceID, parent.SpanID, parent.TraceID)
	}
	want := map[string]string{
		"my.media.bytes":  strconv.Itoa(len(pngData)),
		"my.media.width":  "640",
		"my.media.height": "480",
		// The type the content detects, not the remote's Content-Type (image/gif).
		"my.media.type": "image/png",
	}
	if fmt.Sprint(s.Attrs) != fmt.Sprint(want) {
		t.Errorf("attributes = %v, want %v", s.Attrs, want)
	}
	if !s.Ended || s.ErrorType != "" {
		t.Errorf("span ended %v with error type %q, want ended without one", s.Ended, s.ErrorType)
	}
}

func TestMediaProxyPreviewSpanWithoutDimensions(t *testing.T) {
	tracer := testkit.NewTracer()
	proxy := previewEnv(t, spanProcessor{inspectErr: fmt.Errorf("headers: %w", media.ErrDimensions)}, tracer)
	ctx, _ := requestSpan(t, tracer)

	_, _ = openSmallCtx(ctx, t, proxy, pngID)
	s := previewSpan(t, tracer)
	if got := s.Attrs["my.media.bytes"]; got != strconv.Itoa(len(pngData)) {
		t.Errorf("my.media.bytes = %q, want %d", got, len(pngData))
	}
	for _, k := range []string{"my.media.width", "my.media.height"} {
		if v, ok := s.Attrs[k]; ok {
			t.Errorf("%s = %q, want it absent when Inspect fails", k, v)
		}
	}
	if !s.Ended {
		t.Error("span not ended")
	}
}

// quietTracer is a testkit.Tracer whose spans say they do not record, while they keep what is
// set on them.
type quietTracer struct{ *testkit.Tracer }

func (q quietTracer) Start(ctx context.Context, spec kernel.SpanSpec, attrs kernel.Attrs) (context.Context, kernel.Span) {
	ctx, s := q.Tracer.Start(ctx, spec, attrs)
	return ctx, quietSpan{s}
}

type quietSpan struct{ kernel.Span }

func (quietSpan) Recording() bool { return false }

func TestMediaProxyPreviewSpanNotRecordingSetsOnlyTheSize(t *testing.T) {
	inner := testkit.NewTracer()
	proxy := previewEnv(t, spanProcessor{probe: media.Probe{Format: media.FormatPNG, Width: 640, Height: 480, Frames: 1}}, quietTracer{inner})

	if _, err := openSmallCtx(t.Context(), t, proxy, pngID); err != nil {
		t.Fatalf("Open(small) = %v", err)
	}
	s := previewSpan(t, inner)
	want := map[string]string{"my.media.bytes": strconv.Itoa(len(pngData))}
	if fmt.Sprint(s.Attrs) != fmt.Sprint(want) {
		t.Errorf("attributes of a span that does not record = %v, want %v", s.Attrs, want)
	}
}

func TestMediaProxyFailingPreviewEndsItsSpanWithAnErrorType(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"corrupt", fmt.Errorf("decode: %w", media.ErrCorrupt), "_OTHER"},
		{"rejected content", fmt.Errorf("sniff: %w", media.ErrUnsupportedFormat), "_OTHER"},
		{"too many pixels", fmt.Errorf("decode: %w", media.ErrDimensions), "_OTHER"},
		{"canceled", fmt.Errorf("decode: %w", context.Canceled), "canceled"},
		{"timeout", fmt.Errorf("decode: %w", context.DeadlineExceeded), "timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tracer := testkit.NewTracer()
			proxy := previewEnv(t, spanProcessor{probe: media.Probe{Format: media.FormatPNG, Width: 4, Height: 3, Frames: 1}, previewErr: tc.err}, tracer)
			ctx, _ := requestSpan(t, tracer)

			if _, err := openSmallCtx(ctx, t, proxy, pngID); err == nil {
				t.Fatal("Open(small) succeeded with a failing preview")
			}
			s := previewSpan(t, tracer)
			if !s.Ended || s.ErrorType != tc.want {
				t.Errorf("span ended %v with error type %q, want %q", s.Ended, s.ErrorType, tc.want)
			}
		})
	}
}

func TestMediaProxyPreviewWithoutATracer(t *testing.T) {
	proxy := previewEnv(t, stubPreview{}, nil)
	data, err := openSmallCtx(t.Context(), t, proxy, pngID)
	if err != nil {
		t.Fatalf("Open(small) without a tracer = %v", err)
	}
	want, err := stubPreview{}.Preview(t.Context(), pngData, media.Limits{}, media.Sizes{}, media.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, want.Data) {
		t.Errorf("small without a tracer = %q, want the preview %q", data, want.Data)
	}
}
