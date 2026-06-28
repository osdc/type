package prompt

import (
	"context"
	"math/rand/v2"

	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/id"
	"github.com/codelif/type/internal/wordlists"
)

// Service generates prompts and persists them as prompts rows so attempts and
// heats can reference an immutable, audit-able text.
type Service struct {
	q *sqlc.Queries
}

// NewService constructs the prompt service.
func NewService(q *sqlc.Queries) *Service {
	return &Service{q: q}
}

// Generate samples a fresh prompt for the given language/length and persists it,
// returning the stored row. Used per-run (individual) and per-heat.
func (s *Service) Generate(ctx context.Context, language, lengthType string, lengthValue int) (sqlc.Prompt, error) {
	words, err := wordlists.Words(language)
	if err != nil {
		return sqlc.Prompt{}, err
	}
	g := build(words, lengthType, lengthValue, newRand())
	return s.q.CreatePrompt(ctx, sqlc.CreatePromptParams{
		ID:        id.New(id.Prompt),
		Text:      g.Text,
		Language:  language,
		WordCount: int32(g.WordCount),
	})
}

// newRand returns a freshly seeded PRNG. math/rand/v2's top-level source is
// already randomly seeded; we create an explicit generator for clarity.
func newRand() *rand.Rand {
	return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
}
