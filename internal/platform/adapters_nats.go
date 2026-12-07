// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_nats

package platform

import (
	"context"
	"fmt"
	"log/slog"

	natsstream "github.com/mycroblog/my/internal/adapter/stream/nats"
	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/platform/config"
)

// newNATSBus returns the stream.Bus of stream = nats, whose connections carry the process ID of
// this process in their names, and what releases it after the Relay closed.
func (a *App) newNATSBus(_ context.Context, cfg *config.Config, processID string) (stream.Bus, func() error, error) {
	b, err := natsstream.New(natsstream.Options{
		URL: cfg.StreamNATSURL, TLSCAFile: cfg.StreamNATSTLSCAFile, CredsFile: cfg.StreamNATSCredsFile,
		SubjectPrefix: cfg.StreamNATSSubjectPrefix, Name: "my " + processID,
		Reporter: a.ErrorReporter, Logger: a.Logger.With(slog.String("component", "stream")),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("stream = nats: %w", err)
	}
	return b, b.Close, nil
}
