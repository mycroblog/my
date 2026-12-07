// SPDX-License-Identifier: AGPL-3.0-only

//go:build no_nats

package config

func init() { exclude("no_nats", "stream", "nats") }

// checkNATSURL accepts every value: no adapter of this build reads stream_nats_url.
func checkNATSURL(string) error { return nil }

// checkNATSSubjectPrefix accepts every value: no adapter of this build reads
// stream_nats_subject_prefix.
func checkNATSSubjectPrefix(string) error { return nil }
