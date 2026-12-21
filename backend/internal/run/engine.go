package run

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/osdc/type/internal/anticheat"
	"github.com/osdc/type/internal/audit"
	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/enrollment"
	"github.com/osdc/type/internal/id"
	"github.com/osdc/type/internal/prompt"
)

// Aggregator recomputes a player's leaderboard standing after a commit. Wired in
// Phase 8; nil is tolerated (no leaderboard update).
type Aggregator interface {
	Recompute(ctx context.Context, comp sqlc.Competition, enrollmentID, playerID, playerName string) error
}

// Engine drives per-run WebSocket sessions. It is mode-agnostic at the grading
// core; the individual (solo, async) flow lives here and the heat flow in the
// HeatManager, both sharing GradeRun.
type Engine struct {
	comps          *competition.Service
	enroll         *enrollment.Service
	prompts        *prompt.Service
	audit          *audit.Service
	aggregator     Aggregator
	heats          *HeatManager
	q              *sqlc.Queries
	allowedOrigins []string
}

const maxWSLifetime = 15 * time.Minute

// NewEngine constructs the run engine.
func NewEngine(comps *competition.Service, enroll *enrollment.Service, prompts *prompt.Service, aud *audit.Service, q *sqlc.Queries, agg Aggregator, allowedOrigins []string) *Engine {
	return &Engine{
		comps: comps, enroll: enroll, prompts: prompts, audit: aud,
		aggregator: agg, q: q, allowedOrigins: allowedOrigins,
		heats: NewHeatManager(comps, enroll, prompts, aud, q, agg),
	}
}

// session is the in-flight run state for one connection (single-threaded by the
// read loop).
type session struct {
	raceID         string // == attempt id
	enrollmentID   string
	comp           sqlc.Competition
	promptID       string
	promptText     string
	startMs        int64
	nextSeq        int64
	ks             []anticheat.Keystroke
	arrivals       []audit.Arrival
	envelopeOK     bool
	creditConsumed bool
	practice       bool
}

// Player is the minimal identity the engine needs.
type Player struct {
	ID   string
	Name string
}

// ServeWS upgrades the connection, starts its writer, and runs the read loop.
// A connection holds at most one active run at a time, in either mode.
func (e *Engine) ServeWS(w http.ResponseWriter, r *http.Request, player Player) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: e.allowedOrigins,
	})
	if err != nil {
		return
	}
	ws.SetReadLimit(maxWSMessageBytes)
	defer ws.Close(websocket.StatusInternalError, "closing")

	// The run lives as long as the socket, not the HTTP request. Deriving from
	// Background (with our own cancel on return) keeps a long run from being killed
	// by any request-scoped deadline.
	ctx, cancel := context.WithTimeout(context.Background(), maxWSLifetime)
	defer cancel()
	c := newConn(ws)
	go c.writeLoop(ctx)

	var sess *session    // individual run
	var hmem *heatMember // heat membership
	var hheat *heat

	cleanup := func() {
		if sess != nil {
			e.abandon(context.Background(), sess)
		}
		if hmem != nil {
			e.heats.leave(context.Background(), hmem, hheat)
		}
		c.close()
	}

	for {
		var msg ClientMessage
		if err := wsjson.Read(ctx, ws, &msg); err != nil {
			cleanup()
			return
		}

		switch msg.Type {
		case MsgJoin:
			if sess != nil || hmem != nil {
				c.send(ErrMessage{Type: MsgErr, Code: "ALREADY_IN_RUN"}, true)
				continue
			}
			if msg.PracticeType != "" {
				s, err := e.startPractice(ctx, msg)
				if err != nil {
					c.send(ErrMessage{Type: MsgErr, Code: "BAD_PRACTICE"}, true)
					continue
				}
				sess = s
				c.send(RaceMessage{
					Type: MsgRace, RaceID: s.raceID, Prompt: s.promptText,
					StartsAt: s.startMs, DurationMs: RaceDurationMs(s.comp), Mode: "practice",
				}, true)
				continue
			}
			if code := validateJoinMessage(msg); code != "" {
				c.send(ErrMessage{Type: MsgErr, Code: code}, true)
				continue
			}
			comp, err := e.resolveComp(ctx, msg)
			if err != nil {
				c.send(ErrMessage{Type: MsgErr, Code: errCode(err), Message: err.Error()}, true)
				continue
			}
			if comp.Mode == competition.ModeHeat {
				mem, err := e.heats.Join(ctx, c, player, comp, msg.IdempotencyKey)
				if err != nil {
					c.send(ErrMessage{Type: MsgErr, Code: errCode(err), Message: err.Error()}, true)
					continue
				}
				hmem = mem
				hheat = mem.heat
				continue
			}
			s, err := e.startIndividualResolved(ctx, player, comp, msg)
			if err != nil {
				c.send(ErrMessage{Type: MsgErr, Code: errCode(err), Message: err.Error()}, true)
				continue
			}
			sess = s
			c.send(RaceMessage{
				Type: MsgRace, RaceID: s.raceID, Prompt: s.promptText,
				StartsAt: s.startMs, DurationMs: RaceDurationMs(s.comp), Mode: s.comp.Mode,
			}, true)

		case MsgKeys:
			if code := validateKeysMessage(msg); code != "" {
				c.send(ErrMessage{Type: MsgErr, Code: code}, true)
				cleanup()
				return
			}
			if sess != nil {
				if msg.RaceID != sess.raceID {
					c.send(ErrMessage{Type: MsgErr, Code: "BAD_RACE"}, true)
					continue
				}
				if code := e.ingest(ctx, sess, msg); code != "" {
					c.send(ErrMessage{Type: MsgErr, Code: code}, true)
					cleanup()
					return
				}
			} else if hmem != nil {
				if msg.RaceID != hmem.attemptID {
					c.send(ErrMessage{Type: MsgErr, Code: "BAD_RACE"}, true)
					continue
				}
				if code := e.heats.ingest(ctx, hmem, hheat, msg); code != "" {
					c.send(ErrMessage{Type: MsgErr, Code: code}, true)
					cleanup()
					return
				}
			} else {
				c.send(ErrMessage{Type: MsgErr, Code: "NO_ACTIVE_RUN"}, true)
			}

		case MsgDone:
			if code := validateRaceMessage(msg); code != "" {
				c.send(ErrMessage{Type: MsgErr, Code: code}, true)
				continue
			}
			if sess != nil && msg.RaceID == sess.raceID {
				c.send(e.finish(ctx, player, sess), true)
				sess = nil
			} else if hmem != nil && msg.RaceID == hmem.attemptID {
				e.heats.finish(ctx, hmem, hheat)
				hmem, hheat = nil, nil
			} else {
				c.send(ErrMessage{Type: MsgErr, Code: "BAD_RACE"}, true)
			}

		case MsgAbandon:
			if code := validateRaceMessage(msg); code != "" {
				c.send(ErrMessage{Type: MsgErr, Code: code}, true)
				continue
			}
			if sess != nil && msg.RaceID == sess.raceID {
				e.abandon(ctx, sess)
				c.send(ResultMessage{Type: MsgResult, RaceID: sess.raceID, Verdict: "abandoned"}, true)
				sess = nil
			} else if hmem != nil && msg.RaceID == hmem.attemptID {
				e.heats.leave(ctx, hmem, hheat)
				hmem, hheat = nil, nil
			} else {
				c.send(ErrMessage{Type: MsgErr, Code: "BAD_RACE"}, true)
			}

		default:
			c.send(ErrMessage{Type: MsgErr, Code: "BAD_MESSAGE"}, true)
		}
	}
}

// startIndividualResolved reserves a credit, generates a fresh prompt, and starts
// a solo run for an already-resolved individual competition.
func (e *Engine) startIndividualResolved(ctx context.Context, player Player, comp sqlc.Competition, msg ClientMessage) (*session, error) {
	if comp.Mode != competition.ModeIndividual {
		return nil, errWrongMode
	}

	key := msg.IdempotencyKey
	if key == "" {
		return nil, errNoIdempotencyKey
	}

	res, err := e.enroll.Reserve(ctx, comp, player.ID, key)
	if err != nil {
		return nil, err
	}

	p, err := e.prompts.Generate(ctx, comp.PromptLanguage, comp.PromptLengthType, int(comp.PromptLengthValue))
	if err != nil {
		return nil, err
	}

	return &session{
		raceID:       res.Attempt.ID,
		enrollmentID: res.Enrollment.ID,
		comp:         comp,
		promptID:     p.ID,
		promptText:   p.Text,
		startMs:      nowMs(),
		envelopeOK:   true,
	}, nil
}

// ingest appends a keystroke batch and records the arrival envelope.
func (e *Engine) ingest(ctx context.Context, s *session, msg ClientMessage) string {
	if msg.Seq != s.nextSeq {
		return "BAD_SEQUENCE"
	}
	if len(s.arrivals) >= maxBatchesPerRun || len(s.ks)+len(msg.Keys) > maxKeysPerRun {
		return "RUN_TOO_LARGE"
	}
	if !s.practice && !s.creditConsumed {
		if err := e.enroll.ConsumeCredit(ctx, s.enrollmentID); err != nil {
			return "CONSUME_CREDIT_FAILED"
		}
		s.creditConsumed = true
	}
	s.nextSeq++
	var clientMaxT int64
	for _, k := range msg.Keys {
		if k.T > clientMaxT {
			clientMaxT = k.T
		}
	}
	serverElapsed := nowMs() - s.startMs
	ok := anticheat.EnvelopeOK(anticheat.Batch{ClientMaxT: clientMaxT, ServerElapsedMs: serverElapsed})
	if !ok {
		s.envelopeOK = false
	}
	s.arrivals = append(s.arrivals, audit.Arrival{
		Seq: msg.Seq, ClientMaxT: clientMaxT, ServerElapsedMs: serverElapsed, OK: ok,
	})
	s.ks = append(s.ks, msg.Keys...)
	return ""
}

// finish grades, commits, stores the audit stream, and returns the result.
func (e *Engine) finish(_ context.Context, player Player, s *session) ResultMessage {
	g := GradeRun(s.promptText, s.ks, s.envelopeOK, s.comp.AccuracyFloor, RaceDurationMs(s.comp))
	if s.practice {
		return e.finishPractice(player, s, g)
	}

	if !s.creditConsumed {
		if err := e.enroll.ConsumeCredit(context.Background(), s.enrollmentID); err != nil {
			log.Printf("run: consume credit %s: %v", s.raceID, err)
		}
	}

	// Persist on a detached, bounded context so a client disconnect immediately after
	// "done" cannot abort the commit (which would burn the credit but lose the grade).
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	promptID := s.promptID
	verdict := g.Verdict
	attempt, err := e.enroll.Commit(ctx, s.raceID, enrollment.CommitData{
		PromptID:       &promptID,
		WPM:            &g.WPM,
		Accuracy:       &g.Accuracy,
		Score:          &g.Score,
		Verdict:        &verdict,
		AnticheatScore: &g.AnticheatScore,
	})
	if err != nil {
		log.Printf("run: commit %s: %v", s.raceID, err)
		return ErrResult(s.raceID, "COMMIT_FAILED")
	}

	if err := e.audit.Store(ctx, s.raceID, s.ks, s.arrivals); err != nil {
		log.Printf("run: audit store %s: %v", s.raceID, err)
	}

	// Update the leaderboard standing (best-effort).
	if e.aggregator != nil {
		if err := e.aggregator.Recompute(ctx, s.comp, attempt.EnrollmentID, player.ID, player.Name); err != nil {
			log.Printf("run: aggregate %s: %v", s.raceID, err)
		}
	}

	creditsLeft := 0
	if en, err := e.enroll.Enroll(ctx, s.comp, player.ID); err == nil {
		creditsLeft = int(en.CreditsTotal - en.CreditsUsed - en.CreditsReserved)
	}

	return ResultMessage{
		Type: MsgResult, RaceID: s.raceID,
		WPM: g.WPM, Accuracy: g.Accuracy, Score: g.Score,
		Verdict: g.Verdict, Reasons: g.Reasons, CreditsLeft: creditsLeft,
	}
}

// abandon releases a reserved run on disconnect or explicit abandon.
func (e *Engine) abandon(ctx context.Context, s *session) {
	if s.practice {
		return
	}
	if err := e.enroll.Release(ctx, s.raceID, !s.creditConsumed); err != nil {
		log.Printf("run: release %s: %v", s.raceID, err)
	}
}

// startPractice begins an unscored, creditless run on a preset length. The
// session carries a synthetic competition so grading and timing stay shared.
func (e *Engine) startPractice(ctx context.Context, msg ClientMessage) (*session, error) {
	if !prompt.ValidPractice(msg.PracticeType, msg.PracticeValue) {
		return nil, errBadPractice
	}
	p, err := e.prompts.Generate(ctx, practiceLanguage, msg.PracticeType, msg.PracticeValue)
	if err != nil {
		return nil, err
	}
	return &session{
		raceID:     id.New(id.PracticeRun),
		comp:       sqlc.Competition{PromptLengthType: msg.PracticeType, PromptLengthValue: int32(msg.PracticeValue)},
		promptID:   p.ID,
		promptText: p.Text,
		startMs:    nowMs(),
		envelopeOK: true,
		practice:   true,
	}, nil
}

// finishPractice saves a graded practice run to the player's history.
func (e *Engine) finishPractice(player Player, s *session, g GradeOutput) ResultMessage {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if len(s.ks) > 0 {
		if _, err := e.q.CreatePracticeRun(ctx, sqlc.CreatePracticeRunParams{
			ID: s.raceID, PlayerID: player.ID, PromptID: s.promptID,
			LengthType: s.comp.PromptLengthType, LengthValue: s.comp.PromptLengthValue,
			Wpm: g.WPM, Accuracy: g.Accuracy, Verdict: g.Verdict,
		}); err != nil {
			log.Printf("run: practice save %s: %v", s.raceID, err)
			return ErrResult(s.raceID, "SAVE_FAILED")
		}
	}
	return ResultMessage{
		Type: MsgResult, RaceID: s.raceID, WPM: g.WPM, Accuracy: g.Accuracy,
		Score: g.WPM, Verdict: g.Verdict, Reasons: g.Reasons,
	}
}

// resolveComp loads the competition by id or join code.
func (e *Engine) resolveComp(ctx context.Context, msg ClientMessage) (sqlc.Competition, error) {
	switch {
	case msg.CompetitionID != "":
		return e.comps.Get(ctx, msg.CompetitionID)
	case msg.JoinCode != "":
		return e.comps.GetByJoinCode(ctx, msg.JoinCode)
	default:
		return sqlc.Competition{}, errNoComp
	}
}

// --- helpers & errors ---

var (
	errNoComp           = errors.New("competition id or join code required")
	errWrongMode        = errors.New("competition is not individual mode")
	errNoIdempotencyKey = errors.New("idempotencyKey required")
	errBadPractice      = errors.New("unsupported practice length")
)

const practiceLanguage = "english"

func nowMs() int64 { return time.Now().UnixMilli() }

func RaceDurationMs(comp sqlc.Competition) int64 {
	if comp.PromptLengthType == competition.LengthTime {
		return int64(comp.PromptLengthValue) * 1000
	}
	return 0
}

// ErrResult builds a result message representing a server-side failure.
func ErrResult(raceID, code string) ResultMessage {
	return ResultMessage{Type: MsgResult, RaceID: raceID, Verdict: "error", Reasons: []string{code}}
}

// errCode maps domain errors to wire codes.
func errCode(err error) string {
	switch {
	case errors.Is(err, enrollment.ErrNoCredits):
		return "NO_CREDITS"
	case errors.Is(err, enrollment.ErrCompetitionClosed):
		return "COMPETITION_CLOSED"
	case errors.Is(err, competition.ErrNotFound):
		return "NOT_FOUND"
	case errors.Is(err, errWrongMode):
		return "WRONG_MODE"
	case errors.Is(err, errNoIdempotencyKey):
		return "NO_IDEMPOTENCY_KEY"
	case errors.Is(err, errNoComp):
		return "NO_COMPETITION"
	default:
		return "INTERNAL"
	}
}
