package prompt

import (
	"context"
	"math/rand/v2"

	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/id"
	"github.com/osdc/type/internal/wordlists"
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
	g, err := Sample(language, lengthType, lengthValue)
	if err != nil {
		return sqlc.Prompt{}, err
	}
	return s.q.CreatePrompt(ctx, sqlc.CreatePromptParams{
		ID:        id.New(id.Prompt),
		Text:      g.Text,
		Language:  language,
		WordCount: int32(g.WordCount),
	})
}

// Sample generates a prompt without persisting it, for unscored practice runs.
func Sample(language, lengthType string, lengthValue int) (Generated, error) {
	words, err := wordlists.Words(language)
	if err != nil {
		return Generated{}, err
	}
	return build(words, lengthType, lengthValue, newRand()), nil
}

// newRand returns a freshly seeded PRNG. math/rand/v2's top-level source is
// already randomly seeded; we create an explicit generator for clarity.
func newRand() *rand.Rand {
	return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
}
