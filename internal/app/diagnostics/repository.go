// SPDX-License-Identifier: AGPL-3.0-only

// Package diagnostics holds the use cases of the error groups (ADR-0103 §4 (2), §7): the
// Recorder that the ErrorReporter hands every report to, which groups the reports by their
// fingerprint in the database, the resolve, mute, and unmute of a group, the regression of a
// resolved group, and the daily prune of the hourly counts; and the UX measurements of the web
// client (ADR-0167 §3, ux.go). The adapters of Repository and UXRepository live in
// internal/adapter/db/*; their contract test suites are diagnosticstest.DiagnosticsRepositoryContract
// and diagnosticstest.UXRepositoryContract.
//
// The projector of the groups' states is registered before the subscribers of notification and
// webhook, so that they read a group's state in the transaction of its event. The counts and
// samples that cannot be written are dropped: they are a rough picture, and the metrics and the
// logs hold the exact numbers. Only the first report of a fingerprint and version is written
// again when it fails.
package diagnostics

import (
	"context"
	"errors"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/diagnostics"
)

// ErrNotFound reports an unknown error group.
var ErrNotFound = kernel.NotFound("diagnostics: not found")

// ErrInvalidActor reports an actor that cannot change a group's state: a user without an ID,
// another kind with one, or the system.
var ErrInvalidActor = errors.New("diagnostics: invalid actor")

// Group is an error group (error_groups): what its first occurrence told about the error.
type Group struct {
	ID          string
	Fingerprint string
	// Source is server or web, and Kind panic or error (kernel.ErrorSource, kernel.ErrorKind).
	Source string
	Kind   string
	// ErrorType is the last type of the chain, and Message the head of the scrubbed message
	// (diagnostics.MessageHead).
	ErrorType    string
	Message      string
	Where        string
	FirstVersion string
	// Unauthenticated is true when the first occurrence was a web report sent without a
	// session (kernel.ErrorEvent.Unauthenticated): the group notifies nobody until a report
	// with a session confirms it.
	Unauthenticated bool
	FirstSeenAt     time.Time
}

// Head is the current state of a group (error_group_states).
type Head struct {
	GroupID string
	State   diagnostics.State
	// ResolvedVersion is the version of the last occurrence when the group was resolved, ""
	// unless State is resolved.
	ResolvedVersion string
	// Since is when the state began.
	Since time.Time
}

// Muted reports whether the group is muted: it notifies nobody.
func (h Head) Muted() bool { return h.State == diagnostics.StateMuted }

// Current is a group with its state and the version of its last occurrence (its first version
// when no sample is recorded), read in the transaction of a change.
type Current struct {
	Group       Group
	Head        Head
	LastVersion string
}

// Actor is who changes a group's state: a user with UserID, or the CLI.
type Actor struct {
	Kind   diagnostics.ActorKind
	UserID string
}

// Event is a change of a group's state (error_group_events).
type Event struct {
	ID         string
	GroupID    string
	Kind       diagnostics.EventKind
	Actor      Actor
	Version    string
	OccurredAt time.Time
}

// Count is a number of occurrences of the group of Fingerprint in the hour Hour, the last of
// them at LastSeenAt with LastVersion: what one write adds to error_group_counts.
type Count struct {
	Fingerprint string
	Hour        time.Time
	Occurrences int64
	LastSeenAt  time.Time
	LastVersion string
}

// HourCount is the row of error_group_counts of one hour of a group.
type HourCount struct {
	Hour        time.Time
	Occurrences int64
	LastSeenAt  time.Time
	LastVersion string
}

// GroupHourCount is the occurrences of one hour of the group GroupID.
type GroupHourCount struct {
	GroupID     string
	Hour        time.Time
	Occurrences int64
}

// Sample is the latest occurrence of the group of Fingerprint (error_group_samples), scrubbed.
// RequestID and TraceID are "" for none.
type Sample struct {
	Fingerprint string
	ErrorType   string
	Message     string
	Stack       string
	RequestID   string
	TraceID     string
	Version     string
	Role        string
	OccurredAt  time.Time
}

// Summary is a group as the admin list shows it: its state, its last occurrence (the sample's,
// else the first), and its occurrences in the last day and week.
type Summary struct {
	Group       Group
	Head        Head
	LastSeenAt  time.Time
	LastVersion string
	CountDay    int64
	CountWeek   int64
	// DayCounts is the occurrences of each of the 7 days of the week of the window, oldest
	// first, each day 24 of its hours: the last is CountDay and their sum CountWeek. Summaries
	// fills it; Summary and SummaryTx leave it nil.
	DayCounts []int64
}

// Window is the hours whose occurrences a Summary counts: CountDay those of the hours that start
// at or after SinceDay, and CountWeek at or after SinceWeek.
type Window struct {
	SinceDay  time.Time
	SinceWeek time.Time
}

// SummaryQuery selects a page of the summaries, the most recently seen first.
type SummaryQuery struct {
	// State and Source keep the groups of that state and source; "" keeps every one.
	State  diagnostics.State
	Source string
	// BeforeSeen and BeforeID are the last summary of the previous page: the page has the
	// summaries after it. BeforeID "" starts at the first.
	BeforeSeen time.Time
	BeforeID   string
	Window     Window
	Limit      int
}

// Repository is the persistence port of the diagnostics module.
type Repository interface {
	// InsertGroup inserts g and reports whether it did: a group of the same fingerprint that
	// exists already, or that a concurrent transaction inserts, writes nothing.
	InsertGroup(ctx context.Context, tx uow.Tx, g Group) (bool, error)
	// CurrentByFingerprint and CurrentForUpdate return a group with its state in tx, locking the
	// state on the databases that lock rows; they fail with ErrNotFound for an unknown group.
	CurrentByFingerprint(ctx context.Context, tx uow.Tx, fingerprint string) (Current, error)
	CurrentForUpdate(ctx context.Context, tx uow.Tx, groupID string) (Current, error)
	InsertEvent(ctx context.Context, tx uow.Tx, e Event) error
	// InsertConfirmation records the first occurrence with a session of an unauthenticated
	// group and reports whether it did: a group confirmed already writes nothing.
	InsertConfirmation(ctx context.Context, tx uow.Tx, groupID string, at time.Time) (bool, error)
	// UpsertHead sets the state of a group (the projector of the module's events).
	UpsertHead(ctx context.Context, tx uow.Tx, h Head) error

	// AddCount adds c to its group's count of its hour in one statement outside any
	// transaction, so that concurrent writers each add theirs; a fingerprint without a group
	// writes nothing.
	AddCount(ctx context.Context, c Count) error
	// PutSample makes s the sample of its group in one statement outside any transaction, unless
	// the sample there occurred later; a fingerprint without a group writes nothing.
	PutSample(ctx context.Context, s Sample) error
	// DeleteCountsBefore deletes the hourly counts of the hours that start before before, in one
	// statement outside any transaction, and returns how many it deleted.
	DeleteCountsBefore(ctx context.Context, before time.Time) (int64, error)

	// FindGroup returns a group with its state; it fails with ErrNotFound for an unknown group.
	FindGroup(ctx context.Context, id string) (Group, Head, error)
	// ListSummaries returns a page of the summaries of q, at most q.Limit of them.
	ListSummaries(ctx context.Context, q SummaryQuery) ([]Summary, error)
	// FindSummary returns the summary of a group, read in tx (nil reads outside any
	// transaction); it fails with ErrNotFound for an unknown group.
	FindSummary(ctx context.Context, tx uow.Tx, id string, w Window) (Summary, error)
	// FindSample returns the sample of a group; it fails with ErrNotFound when there is none.
	FindSample(ctx context.Context, groupID string) (Sample, error)
	// HourCounts returns the hourly counts of a group, oldest first.
	HourCounts(ctx context.Context, groupID string) ([]HourCount, error)
	// CountsSince returns the hourly counts of the groups of groupIDs of the hours that start at
	// or after since, in no particular order.
	CountsSince(ctx context.Context, groupIDs []string, since time.Time) ([]GroupHourCount, error)
	// Events returns the events of a group, oldest first.
	Events(ctx context.Context, groupID string) ([]Event, error)
	// CountGroups counts the groups in state.
	CountGroups(ctx context.Context, state diagnostics.State) (int64, error)

	// RebuildHeads empties error_group_states and derives it from the groups and the newest
	// event of each.
	RebuildHeads(ctx context.Context, tx uow.Tx) error
}
