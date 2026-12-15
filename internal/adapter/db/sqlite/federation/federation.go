// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/mycroblog/my/internal/adapter/db/sqlite"
	"github.com/mycroblog/my/internal/adapter/db/sqlite/federationgen"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/federation"
)

// Repository implements federation.Repository on SQLite.
type Repository struct {
	db *moduleDB
}

var _ appfederation.Repository = (*Repository)(nil)

// NewRepository returns the federation module's repository on d.
func NewRepository(d *sqlite.DB) *Repository {
	return &Repository{db: &moduleDB{d}}
}

// InsertOutboundActivity implements federation.Repository.
func (r *Repository) InsertOutboundActivity(ctx context.Context, tx uow.Tx, a federation.OutboundActivity) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	err = q.InsertOutboundActivity(ctx, federationgen.InsertOutboundActivityParams{
		ID: a.ID, ActivityUri: string(a.ActivityURI), Type: string(a.Type), ActorAccountID: a.ActorAccountID,
		ObjectType: string(a.ObjectKind), ObjectID: a.ObjectID, CreatedAt: sqlite.ToMillis(a.CreatedAt),
	})
	return sqlite.Wrap(err, "insert outbound activity")
}

// InsertOutboundDocument implements federation.Repository.
func (r *Repository) InsertOutboundDocument(ctx context.Context, tx uow.Tx, outboundActivityID string, document []byte, builtAt time.Time) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	n, err := q.InsertOutboundActivityDocument(ctx, federationgen.InsertOutboundActivityDocumentParams{
		OutboundActivityID: outboundActivityID, Document: document, BuiltAt: sqlite.ToMillis(builtAt),
	})
	return n == 1, sqlite.Wrap(err, "insert outbound activity document")
}

// InsertDelivery implements federation.Repository.
func (r *Repository) InsertDelivery(ctx context.Context, tx uow.Tx, d federation.Delivery) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	n, err := q.InsertDelivery(ctx, federationgen.InsertDeliveryParams{
		ID: d.ID, OutboundActivityID: d.OutboundActivityID, InboxUrl: string(d.InboxURL), Domain: d.Domain,
		CreatedAt: sqlite.ToMillis(d.CreatedAt),
	})
	return n == 1, sqlite.Wrap(err, "insert delivery")
}

// InsertDeliveries implements federation.Repository.
func (r *Repository) InsertDeliveries(ctx context.Context, tx uow.Tx, ds []federation.Delivery) (map[string]bool, error) {
	out := make(map[string]bool, len(ds))
	if len(ds) == 0 {
		return out, nil
	}
	q, err := r.db.queries(tx)
	if err != nil {
		return nil, err
	}
	type row struct {
		ID                 string `json:"id"`
		OutboundActivityID string `json:"outbound_activity_id"`
		InboxURL           string `json:"inbox_url"`
		Domain             string `json:"domain"`
		CreatedAt          int64  `json:"created_at"`
	}
	rows := make([]row, len(ds))
	for i, d := range ds {
		rows[i] = row{ID: d.ID, OutboundActivityID: d.OutboundActivityID, InboxURL: string(d.InboxURL), Domain: d.Domain, CreatedAt: sqlite.ToMillis(d.CreatedAt)}
	}
	list, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	inserted, err := q.InsertDeliveries(ctx, string(list))
	if err != nil {
		return nil, sqlite.Wrap(err, "insert deliveries")
	}
	for _, id := range inserted {
		out[id] = true
	}
	return out, nil
}

// UpsertInstanceHealth implements federation.Repository.
func (r *Repository) UpsertInstanceHealth(ctx context.Context, tx uow.Tx, h federation.InstanceHealth) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	err = q.UpsertInstanceHealth(ctx, federationgen.UpsertInstanceHealthParams{
		Domain: h.Domain, State: string(h.State), Since: sqlite.ToMillis(h.Since),
		FailureDays: int64(h.FailureDays), LastFailureDay: h.LastFailureDay,
	})
	return sqlite.Wrap(err, "upsert instance health")
}

// FindOutboundActivity implements federation.Repository.
func (r *Repository) FindOutboundActivity(ctx context.Context, id string) (federation.OutboundActivity, error) {
	row, err := r.db.reader().GetOutboundActivity(ctx, id)
	if err != nil {
		return federation.OutboundActivity{}, sqlite.NotFound(err, appfederation.ErrNotFound, "outbound activity "+id)
	}
	return outboundActivity(row), nil
}

// ListOutboundActivitiesOf implements federation.Repository.
func (r *Repository) ListOutboundActivitiesOf(ctx context.Context, kind federation.OutboundObjectKind, objectID string) ([]federation.OutboundActivity, error) {
	return outboundActivitiesOf(ctx, r.db.reader(), kind, objectID)
}

// ListOutboundActivitiesOfTx implements federation.Repository.
func (r *Repository) ListOutboundActivitiesOfTx(ctx context.Context, tx uow.Tx, kind federation.OutboundObjectKind, objectID string) ([]federation.OutboundActivity, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return nil, err
	}
	return outboundActivitiesOf(ctx, q, kind, objectID)
}

// outboundActivitiesOf returns the recorded activities about an object, read with q.
func outboundActivitiesOf(ctx context.Context, q *federationgen.Queries, kind federation.OutboundObjectKind, objectID string) ([]federation.OutboundActivity, error) {
	rows, err := q.ListOutboundActivitiesOfObject(ctx, federationgen.ListOutboundActivitiesOfObjectParams{
		ObjectType: string(kind), ObjectID: objectID,
	})
	if err != nil {
		return nil, sqlite.Wrap(err, "list outbound activities")
	}
	out := make([]federation.OutboundActivity, len(rows))
	for i, row := range rows {
		out[i] = outboundActivity(row)
	}
	return out, nil
}

func outboundActivity(row federationgen.OutboundActivity) federation.OutboundActivity {
	return federation.OutboundActivity{
		ID: row.ID, ActivityURI: federation.IRI(row.ActivityUri), Type: federation.ActivityType(row.Type),
		ActorAccountID: row.ActorAccountID, ObjectKind: federation.OutboundObjectKind(row.ObjectType),
		ObjectID: row.ObjectID, CreatedAt: sqlite.FromMillis(row.CreatedAt),
	}
}

// FindOutboundDocument implements federation.Repository.
func (r *Repository) FindOutboundDocument(ctx context.Context, outboundActivityID string) ([]byte, error) {
	doc, err := r.db.reader().GetOutboundActivityDocument(ctx, outboundActivityID)
	if err != nil {
		return nil, sqlite.NotFound(err, appfederation.ErrNotFound, "document of outbound activity "+outboundActivityID)
	}
	return doc, nil
}

// ListDeliveries implements federation.Repository.
func (r *Repository) ListDeliveries(ctx context.Context, outboundActivityID, after string, limit int) ([]federation.Delivery, error) {
	rows, err := r.db.reader().ListDeliveriesOfOutboundActivity(ctx, federationgen.ListDeliveriesOfOutboundActivityParams{
		OutboundActivityID: outboundActivityID, AfterID: after, BatchLimit: int64(limit),
	})
	if err != nil {
		return nil, sqlite.Wrap(err, "list deliveries")
	}
	out := make([]federation.Delivery, len(rows))
	for i, row := range rows {
		out[i] = federation.Delivery{
			ID: row.ID, OutboundActivityID: row.OutboundActivityID, InboxURL: federation.IRI(row.InboxUrl),
			Domain: row.Domain, CreatedAt: sqlite.FromMillis(row.CreatedAt),
		}
	}
	return out, nil
}

// InstanceState implements federation.Repository.
func (r *Repository) InstanceState(ctx context.Context, domain string) (federation.InstanceState, error) {
	row, err := r.db.reader().GetInstanceHealth(ctx, domain)
	if errors.Is(err, sql.ErrNoRows) {
		return federation.InstanceAvailable, nil
	}
	if err != nil {
		return "", sqlite.Wrap(err, "get instance health")
	}
	return federation.InstanceState(row.State), nil
}

// InstanceStatesOf implements appfederation.Repository.
func (r *Repository) InstanceStatesOf(ctx context.Context, domains []string) (map[string]federation.InstanceState, error) {
	out := make(map[string]federation.InstanceState, len(domains))
	if len(domains) == 0 {
		return out, nil
	}
	list, err := sqlite.JSONList(domains)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.reader().ListInstanceHealthOf(ctx, list)
	if err != nil {
		return nil, sqlite.Wrap(err, "list instance health")
	}
	for _, d := range domains {
		out[d] = federation.InstanceAvailable
	}
	for _, row := range rows {
		out[row.Domain] = federation.InstanceState(row.State)
	}
	return out, nil
}
