// Package audit persists the raw keystroke stream and arrival envelopes for every
// committed run, gzip-compressed. This is the trust anchor: any contested
// placement can be replayed by a human (design spec §9, §10).
package audit

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"

	"github.com/codelif/type/internal/anticheat"
	"github.com/codelif/type/internal/db/sqlc"
)

// Arrival records the server-measured envelope for one received batch.
type Arrival struct {
	Seq             int64 `json:"seq"`
	ClientMaxT      int64 `json:"clientMaxT"`
	ServerElapsedMs int64 `json:"serverElapsedMs"`
	OK              bool  `json:"ok"`
}

// Service stores and retrieves run audit blobs.
type Service struct {
	q *sqlc.Queries
}

// NewService constructs the audit service.
func NewService(q *sqlc.Queries) *Service {
	return &Service{q: q}
}

// Store compresses and persists a run's keystrokes and arrivals.
func (s *Service) Store(ctx context.Context, attemptID string, keystrokes []anticheat.Keystroke, arrivals []Arrival) error {
	ks, err := gzipJSON(keystrokes)
	if err != nil {
		return err
	}
	ar, err := gzipJSON(arrivals)
	if err != nil {
		return err
	}
	return s.q.CreateRunAudit(ctx, sqlc.CreateRunAuditParams{
		AttemptID:      attemptID,
		KeystrokesBlob: ks,
		ArrivalsBlob:   ar,
	})
}

// Replay loads and decompresses a run's stored stream for human review.
func (s *Service) Replay(ctx context.Context, attemptID string) ([]anticheat.Keystroke, []Arrival, error) {
	row, err := s.q.GetRunAudit(ctx, attemptID)
	if err != nil {
		return nil, nil, err
	}
	var ks []anticheat.Keystroke
	if err := gunzipJSON(row.KeystrokesBlob, &ks); err != nil {
		return nil, nil, err
	}
	var ar []Arrival
	if err := gunzipJSON(row.ArrivalsBlob, &ar); err != nil {
		return nil, nil, err
	}
	return ks, ar, nil
}

func gzipJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gunzipJSON(blob []byte, v any) error {
	zr, err := gzip.NewReader(bytes.NewReader(blob))
	if err != nil {
		return err
	}
	defer zr.Close()
	raw, err := io.ReadAll(zr)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}
