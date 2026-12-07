// SPDX-License-Identifier: AGPL-3.0-only

package client_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"

	"github.com/mycroblog/my/internal/adapter/plugin/client"
	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	probev1 "github.com/mycroblog/my/internal/adapter/plugin/gen/my/plugin/probe/v1"
	"github.com/mycroblog/my/internal/adapter/plugin/gen/my/plugin/probe/v1/probev1connect"
	"github.com/mycroblog/my/internal/adapter/plugin/kind"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestACallIsASpan checks that each call of a plugin is a client span named after its procedure,
// under the span of its caller, with the plugin's kind alone; a failed call ends it with its
// Connect code (ADR-0055 §13, #3881).
func TestACallIsASpan(t *testing.T) {
	h, _ := fakeplugin.Connect(fakeplugin.Options{})
	down := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"code":"unavailable","message":"secret recipient alice@example.org"}`))
	})
	tr := testkit.NewTracer()
	ok := newConn(t, client.Options{Kind: probeKind(t), Destination: kind.Destination{Address: fakeplugin.ServeTCP(t, h)}, Tracer: tr})
	failing := newConn(t, client.Options{Kind: probeKind(t), Destination: kind.Destination{Address: fakeplugin.ServeTCP(t, down)}, Tracer: tr})

	ctx, caller := tr.Start(t.Context(), kernel.SpanSpec{Name: "caller", Kind: kernel.SpanInternal}, kernel.Attrs{})
	callerID := tr.LogIDs(ctx).SpanID
	echo := func(ctx context.Context, conn *client.Conn) error {
		_, err := probev1connect.NewProbeServiceClient(conn.RPC).Echo(ctx, &probev1.EchoRequest{})
		return err
	}
	if err := echo(ctx, ok); err != nil {
		t.Fatal(err)
	}
	if err := echo(ctx, failing); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("err = %v", err)
	}
	caller.End("")

	name := strings.TrimPrefix(probev1connect.ProbeServiceEchoProcedure, "/")
	spans := tr.Named(name)
	if len(spans) != 2 {
		t.Fatalf("spans named %s = %d, want 2: %+v", name, len(spans), tr.Spans())
	}
	for i, want := range []string{"", "unavailable"} {
		s := spans[i]
		if s.Kind != kernel.SpanClient || s.ParentID != callerID || !s.Ended || s.ErrorType != want ||
			len(s.Attrs) != 1 || s.Attrs[client.LabelKind] != kind.Probe {
			t.Errorf("span %d = %+v, want an ended client span under %s with my.plugin.kind = %s and error.type %q", i, s, callerID, kind.Probe, want)
		}
	}
	if err := tr.Err(); err != nil {
		t.Error(err)
	}
}
