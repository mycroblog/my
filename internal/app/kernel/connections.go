// SPDX-License-Identifier: AGPL-3.0-only

package kernel

import "context"

type sharedConnectionsKey struct{}

// WithSharedConnections returns a context whose work shares a part of the database's pool with all
// other such work of the process, and waits for its turn when that part is in use. It is for work
// that one event starts many times over at the same moment, such as the open streams handling a
// signal, so that requests and jobs find a free connection meanwhile.
func WithSharedConnections(ctx context.Context) context.Context {
	return context.WithValue(ctx, sharedConnectionsKey{}, true)
}

// SharesConnections reports whether ctx is one of WithSharedConnections.
func SharesConnections(ctx context.Context) bool {
	shares, _ := ctx.Value(sharedConnectionsKey{}).(bool)
	return shares
}
