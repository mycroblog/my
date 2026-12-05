// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"net/http"

	"github.com/mycroblog/my/internal/domain/instance"
)

// The client API of a closed server (FR-809, ADR-0088 §2): the users sign in (outside the client
// API) and take their data away, and nothing else runs. guard asks closureRefuses about every
// operation, the streaming endpoint included, so that no handler checks the closure itself.

// ProblemTypeServiceClosed is the problem type of an operation that a closed server refuses
// (403).
const ProblemTypeServiceClosed = "/api/v1/problems/service-closed"

// ProblemTypeServiceClosing is the problem type of a registration or a supporter subscription
// that the announcement of the service closure stops (409).
const ProblemTypeServiceClosing = "/api/v1/problems/service-closing"

// serviceClosingProblem is the 409 service-closing.
func (s *Server) serviceClosingProblem(ctx context.Context) problem {
	l := s.Localizer(ctx)
	return s.problem(ctx, http.StatusConflict, ProblemTypeServiceClosing, l.ServerErrorsServiceClosing(), l.ServerErrorsServiceClosingDetail())
}

// closureOperations are the operations, by operationId, that the users need to take their data
// away from a closed server (instance.ClosureOwnData): their own account and its settings to
// read, the exports, their sessions, the instance, and the errors of the web client they use for it; and the administrators' operations that
// follow the closure's deliveries (its state and the queue, whose dead jobs they may retry,
// ADR-0088 §3). Every other operation is instance.ClosureClientAPI, and the streaming endpoints
// instance.ClosureStream.
var closureOperations = map[string]bool{
	"verifyAccountCredentials": true, "getPreferences": true, "getPasswordStatus": true,
	"getTwoFactor": true, "listPasskeys": true,
	"listDataExports": true, "requestDataExport": true, "downloadDataExport": true, "exportCsv": true,
	"listAuthorizedApps": true, "revokeAuthorizedApp": true,
	"listSessions": true, "revokeSession": true, "revokeOtherSessions": true,
	"getInstance": true, "getServerHealth": true, "getInstanceDocument": true, "reportClientError": true,
	"getAdminServiceClosure": true, "getAdminServiceClosureCheck": true, "closeService": true,
	"getAdminQueue": true, "listAdminJobs": true, "listAdminJobAttempts": true, "retryAdminJob": true,
}

// closureOperation returns the operation of the service closure that operationID is.
func closureOperation(operationID string) instance.ClosureOperation {
	switch {
	case operationID == "streamEvents", operationID == "streamTimeline", operationID == "streamVoiceRoom":
		return instance.ClosureStream
	case closureOperations[operationID]:
		return instance.ClosureOwnData
	}
	return instance.ClosureClientAPI
}

// closureRefuses answers the 403 service-closed and reports true when the state of the service
// closure, read per request, does not run operationID. It keeps what it read for the request's
// handler (requestClosure).
func (s *Server) closureRefuses(w http.ResponseWriter, r *http.Request, operationID string) bool {
	if s.o.Closures == nil {
		return false
	}
	c, err := s.o.Closures.Closure(r.Context())
	if err != nil {
		s.responseError(w, r, err)
		return true
	}
	if read, ok := r.Context().Value(closureReadKey{}).(*closureRead); ok {
		read.closure, read.done = c, true
	}
	if instance.ClosureAllows(c.CurrentState(), closureOperation(operationID)) {
		return false
	}
	l := s.localizer(r)
	s.writeProblem(w, r, http.StatusForbidden, ProblemTypeServiceClosed, l.ServerErrorsServiceClosed(), l.ServerErrorsServiceClosedDetail())
	return true
}

// closureReadKey holds, in the context of a request that guard serves, the *closureRead that
// closureRefuses fills.
type closureReadKey struct{}

// closureRead is the service closure that closureRefuses read for a request.
type closureRead struct {
	closure instance.Closure
	done    bool
}

// withClosureRead returns ctx with an empty closureRead, which closureRefuses fills before the
// handler runs.
func withClosureRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, closureReadKey{}, &closureRead{})
}

// requestClosure returns the service closure of the request that ctx belongs to: the one that
// guard read for it when there is one, so that a handler does not read it again.
func (s *Server) requestClosure(ctx context.Context) (instance.Closure, error) {
	if read, ok := ctx.Value(closureReadKey{}).(*closureRead); ok && read.done {
		return read.closure, nil
	}
	return s.o.Closures.Closure(ctx)
}
