// SPDX-License-Identifier: AGPL-3.0-only

//go:build no_nats

package platform

import (
	"context"

	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/platform/config"
)

// newNATSBus reports that the build tag no_nats left the NATS adapter out.
func (a *App) newNATSBus(context.Context, *config.Config, string) (stream.Bus, func() error, error) {
	return nil, nil, config.ExcludedError("stream", "nats", "no_nats")
}
