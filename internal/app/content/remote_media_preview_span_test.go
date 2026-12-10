// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	domain "github.com/mycroblog/my/internal/domain/content"
)

// spanProcessor is a media.Processor whose Inspect reports probe, or fails with inspectErr, and
// whose Preview makes the preview of stubPreview, or fails with previewErr.
type spanProcessor struct {
	stubPreview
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
	return p.stubPreview.Preview(ctx, data, limits, sizes, req)
}

// recordedSpan is one span that a spanTracer started.
type recordedSpan struct {
	Name                      string
	Kind                      kernel.SpanKind
	Attrs                     map[string]string
	TraceID, SpanID, ParentID string
	Ended                     bool
	ErrorType                 string
	spec                      kernel.SpanSpec
}

// spanTracer is a kernel.Tracer that keeps every span it starts, as the child of the span in
// the context. Its spans record unless quiet, and keep what is set on them either way; an
// attribute the spec did not declare, or a span ended twice, is an error of Err.
type spanTracer struct {
	quiet bool
	mu    sync.Mutex
	spans []*recordedSpan
	errs  []error
}

type spanKey struct{}

func (t *spanTracer) Start(ctx context.Context, spec kernel.SpanSpec, attrs kernel.Attrs) (context.Context, kernel.Span) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := &recordedSpan{Name: spec.Name, Kind: spec.Kind, Attrs: map[string]string{}, SpanID: strconv.Itoa(len(t.spans) + 1), spec: spec}
	if parent, ok := ctx.Value(spanKey{}).(*recordedSpan); ok {
		s.TraceID, s.ParentID = parent.TraceID, parent.SpanID
	} else {
		s.TraceID = "trace-" + s.SpanID
	}
	for _, a := range attrs.All() {
		t.set(s, a)
	}
	t.spans = append(t.spans, s)
	return context.WithValue(ctx, spanKey{}, s), spanOf{t: t, s: s}
}

// set sets a on s; t.mu is held.
func (t *spanTracer) set(s *recordedSpan, a kernel.Attr) {
	if err := s.spec.CheckAttr(a); err != nil {
		t.errs = append(t.errs, err)
	}
	s.Attrs[a.Key] = a.Str()
}

func (*spanTracer) Inject(context.Context) string                          { return "" }
func (*spanTracer) Continue(ctx context.Context, _ string) context.Context { return ctx }
func (*spanTracer) Linked(ctx context.Context, _ string) context.Context   { return ctx }
func (*spanTracer) LogIDs(context.Context) kernel.TraceParent              { return kernel.TraceParent{} }

// named returns copies of the spans named name, and the errors seen so far.
func (t *spanTracer) named(name string) ([]recordedSpan, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []recordedSpan
	for _, s := range t.spans {
		if s.Name == name {
			c := *s
			c.Attrs = make(map[string]string, len(s.Attrs))
			for k, v := range s.Attrs {
				c.Attrs[k] = v
			}
			out = append(out, c)
		}
	}
	return out, errors.Join(t.errs...)
}

type spanOf struct {
	t *spanTracer
	s *recordedSpan
}

func (f spanOf) Set(a kernel.Attr) {
	f.t.mu.Lock()
	defer f.t.mu.Unlock()
	f.t.set(f.s, a)
}

func (f spanOf) SetName(name string) {
	f.t.mu.Lock()
	defer f.t.mu.Unlock()
	f.s.Name = name
}

func (f spanOf) Recording() bool { return !f.t.quiet }

func (f spanOf) End(errorType string) {
	f.t.mu.Lock()
	defer f.t.mu.Unlock()
	if f.s.Ended {
		f.t.errs = append(f.t.errs, fmt.Errorf("span %s ended twice", f.s.Name))
		return
	}
	f.s.Ended, f.s.ErrorType = true, errorType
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
func requestSpan(t *testing.T, tracer *spanTracer) (context.Context, recordedSpan) {
	t.Helper()
	spec := kernel.SpanSpec{Name: "GET /media/proxy/{media_id}/{variant}", Kind: kernel.SpanServer}
	ctx, span := tracer.Start(t.Context(), spec, kernel.Attrs{})
	t.Cleanup(func() { span.End("") })
	spans, _ := tracer.named(spec.Name)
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
func previewSpan(t *testing.T, tracer *spanTracer) recordedSpan {
	t.Helper()
	spans, err := tracer.named(content.PreviewSpan.Name)
	if err != nil {
		t.Errorf("tracer: %v", err)
	}
	if len(spans) != 1 {
		t.Fatalf("%d spans named %s, want 1", len(spans), content.PreviewSpan.Name)
	}
	return spans[0]
}

func TestMediaProxyPreviewRunsInASpanOfItsOwn(t *testing.T) {
	tracer := &spanTracer{}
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
	tracer := &spanTracer{}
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

func TestMediaProxyPreviewSpanNotRecordingSetsOnlyTheSize(t *testing.T) {
	tracer := &spanTracer{quiet: true}
	proxy := previewEnv(t, spanProcessor{probe: media.Probe{Format: media.FormatPNG, Width: 640, Height: 480, Frames: 1}}, tracer)

	if _, err := openSmallCtx(t.Context(), t, proxy, pngID); err != nil {
		t.Fatalf("Open(small) = %v", err)
	}
	s := previewSpan(t, tracer)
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
			tracer := &spanTracer{}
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
