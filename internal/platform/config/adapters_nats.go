// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_nats

package config

import natsstream "github.com/mycroblog/my/internal/adapter/stream/nats"

func checkNATSURL(v string) error { return natsstream.CheckURL(v) }

func checkNATSSubjectPrefix(v string) error { return natsstream.CheckSubjectPrefix(v) }
