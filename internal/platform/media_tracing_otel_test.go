// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_otel && !no_plugins

package platform_test

import (
	"bytes"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/media/native"
	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	"github.com/mycroblog/my/internal/adapter/telemetry/otel/otlptest"
	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/instance"
	domain "github.com/mycroblog/my/internal/domain/content"
	domaininstance "github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// spanTree indexes spans by their IDs, to follow their parents.
type spanTree map[string]otlptest.Span

func newSpanTree(spans []otlptest.Span) spanTree {
	t := spanTree{}
	for _, s := range spans {
		t[s.SpanID] = s
	}
	return t
}

// ancestor returns the closest ancestor of s for which match holds.
func (t spanTree) ancestor(s otlptest.Span, match func(otlptest.Span) bool) (otlptest.Span, bool) {
	for s.ParentSpanID != "" {
		p, ok := t[s.ParentSpanID]
		if !ok {
			return otlptest.Span{}, false
		}
		if match(p) {
			return p, true
		}
		s = p
	}
	return otlptest.Span{}, false
}

// checkDeclared reports the attributes of s outside declared; error.type is how a span's end
// carries its failure.
func checkDeclared(t *testing.T, s otlptest.Span, declared ...string) {
	t.Helper()
	for k := range s.Attrs {
		if k != "error.type" && !slices.Contains(declared, k) {
			t.Errorf("span %s has the attribute %s outside its spec", s.Name, k)
		}
	}
}

// TestMediaTraces checks that the traces of the media show their blob writes and reads and the
// call of the image plugin as spans, under the span of the work that called them, with the
// declared attributes alone (ADR-0055 §13, #3881): the media proxy, which keeps a copy of the
// remote file under remote_media_policy all and makes the small variant, and the processing of
// an upload, which the image plugin does. (The proxy's small variant calls no plugin: Preview
// runs on the built-in processor, internal/adapter/media/plugin.)
func TestMediaTraces(t *testing.T) {
	remote, _, _ := remoteServer(t)
	h, _ := fakeplugin.Connect(fakeplugin.Options{Media: native.New(native.Options{})})
	env, c := tracedConfig(t, map[string]string{
		"MY_PROFILE": "development", "MY_HTTP_ALLOW_PRIVATE_NETWORKS": "true", "MY_TRACES_FLUSH": "unit", "MY_QUEUE": "db",
		"MY_MEDIA_IMAGE": "plugin", "MY_PLUGIN_MEDIA_IMAGE_ADDRESS": fakeplugin.ServeUnix(t, h),
	})
	begin := time.Now()
	s := start(t, loadConfig(t, env), platform.ServeOptions{}, nil)
	if _, err := s.app.Instance.SetSetting(t.Context(), instance.SetSettingInput{Key: domaininstance.SettingRemoteMediaPolicy, Value: "all"}); err != nil {
		t.Fatal(err)
	}

	// The proxy: the first request fetches the file and keeps it after its answer (#3880), the
	// second reads the copy.
	full := recordRemote(t, s.app, remote.URL+"/a.png")
	id := strings.TrimPrefix(strings.Split(full, "/full?")[0], content.ProxyPathPrefix)
	u, err := url.Parse(s.app.MediaProxy.URL(id, content.ProxySmall))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if resp, _ := s.do(t, http.MethodGet, u.RequestURI(), nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d", u.RequestURI(), resp.StatusCode)
		}
		if err := s.app.MediaProxy.Flush(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	// An upload, which the job of its processing hands to the image plugin.
	m, err := s.app.Media.Upload(t.Context(), content.UploadInput{
		OwnerAccountID: "0192f0c1-0000-7000-8000-00000000a11c", Content: bytes.NewReader(testkit.FixtureJPEG(64, 48, 6)), DeclaredContentType: "image/jpeg",
	})
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	testkit.Eventually(t, 10*time.Second, func() bool {
		if m, err = s.app.Media.Media(t.Context(), m.File.ID); err != nil {
			t.Fatal(err)
		}
		return m.Result != nil
	})
	if m.Result.Outcome != domain.MediaReady {
		t.Fatalf("the upload's result = %s, want ready", m.Result.Outcome)
	}
	tree := newSpanTree(stopAndCollect(t, s, c, begin))

	proxyRequest := func(p otlptest.Span) bool { return p.Kind == "server" && p.Attrs["my.surface"] == "media" }
	job := func(p otlptest.Span) bool { return p.Kind == "consumer" }
	found := map[string]int{}
	for _, sp := range tree {
		switch sp.Name {
		case "blob.fs put", "blob.fs get":
			checkDeclared(t, sp, "my.adapter", "my.operation")
			if sp.Kind != "client" || sp.Attrs["my.adapter"] != "blob.fs" {
				t.Errorf("blob span = %+v", sp)
			}
			if _, ok := tree.ancestor(sp, proxyRequest); ok {
				found["proxy "+sp.Name]++
			}
			if _, ok := tree.ancestor(sp, job); ok {
				found["job "+sp.Name]++
			}
		case "my.plugin.media.v1.MediaService/Process":
			checkDeclared(t, sp, "my.plugin.kind")
			if sp.Kind != "client" || sp.Attrs["my.plugin.kind"] != "media_image" || sp.Attrs["error.type"] != "" {
				t.Errorf("plugin span = %+v, want a client span of media_image that succeeded", sp)
			}
			if _, ok := tree.ancestor(sp, job); !ok {
				t.Errorf("the plugin call %s (parent %q) is not under the span of a job", sp.SpanID, sp.ParentSpanID)
			}
			found["job plugin call"]++
		}
	}
	for _, want := range []string{"proxy blob.fs put", "proxy blob.fs get", "job blob.fs get", "job blob.fs put", "job plugin call"} {
		if found[want] == 0 {
			t.Errorf("no %s span: %v", want, found)
		}
	}
}
