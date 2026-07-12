package run

import (
	"context"
	"log"
	"sort"
	"sync"
	"time"

	"github.com/osdc/type/internal/anticheat"
	"github.com/osdc/type/internal/audit"
	"github.com/osdc/type/internal/competition"
	"github.com/osdc/type/internal/db/sqlc"
	"github.com/osdc/type/internal/enrollment"
	"github.com/osdc/type/internal/id"
	"github.com/osdc/type/internal/prompt"
)

// Heat tuning (design spec §7a).
const (
	maxHeatSize  = 16
	minHeatSize  = 2
	lobbyTimeout = 5 * time.Second
	countdown    = 3 * time.Second
	tickInterval = 500 * time.Millisecond // 2 Hz live board
	maxRace      = 5 * time.Minute
)

// HeatManager runs rolling lobbies for heat-mode competitions. State is in-memory
// per node; tick fan-out is per-heat (never global), satisfying the O(players)
// requirement of §12. (Multi-node scale-out would move this state behind Redis
// pub/sub per §11; the per-heat broadcast boundary is the same.)
type HeatManager struct {
	comps      *competition.Service
	enroll     *enrollment.Service
	prompts    *prompt.Service
	audit      *audit.Service
	q          *sqlc.Queries
	aggregator Aggregator

	mu    sync.Mutex
	open  map[string]*heat // compID -> currently forming heat
	heats map[string]*heat // heatID -> heat
}

// NewHeatManager constructs the heat manager.
func NewHeatManager(comps *competition.Service, enroll *enrollment.Service, prompts *prompt.Service, aud *audit.Service, q *sqlc.Queries, agg Aggregator) *HeatManager {
	return &HeatManager{
		comps: comps, enroll: enroll, prompts: prompts, audit: aud, q: q, aggregator: agg,
		open: map[string]*heat{}, heats: map[string]*heat{},
	}
}

type heatMember struct {
	player         Player
	c              *conn
	heat           *heat
	attemptID      string
	enrollmentID   string
	nextSeq        int64
	ks             []anticheat.Keystroke
	arrivals       []audit.Arrival
	envelopeOK     bool
	progress       int     // correct chars so far (live)
	wpm            float64 // live wpm
	done           bool
	creditConsumed bool
}

type heat struct {
	id       string
	comp     sqlc.Competition
	mgr      *HeatManager
	mu       sync.Mutex
	members  []*heatMember
	status   string // lobby | countdown | active | closed
	prompt   string
	startsAt int64
	timer    *time.Timer
	closed   bool
}

// Join reserves a credit and places the player into an open heat, starting the
// heat on fill or after the lobby timeout. Returns the member handle.
func (m *HeatManager) Join(ctx context.Context, c *conn, player Player, comp sqlc.Competition, idempotencyKey string) (*heatMember, error) {
	if comp.Mode != competition.ModeHeat {
		return nil, errWrongMode
	}
	if idempotencyKey == "" {
		return nil, errNoIdempotencyKey
	}
	res, err := m.enroll.Reserve(ctx, comp, player.ID, idempotencyKey)
	if err != nil {
		return nil, err
	}

	mem := &heatMember{player: player, c: c, attemptID: res.Attempt.ID, enrollmentID: res.Enrollment.ID, envelopeOK: true}

	m.mu.Lock()
	h := m.open[comp.ID]
	if h == nil {
		h = &heat{id: id.New(id.Heat), comp: comp, mgr: m, status: "lobby"}
		m.open[comp.ID] = h
		m.heats[h.id] = h
	}
	mem.heat = h
	h.mu.Lock()
	h.members = append(h.members, mem)
	size := len(h.members)
	h.mu.Unlock()

	switch {
	case size >= maxHeatSize:
		delete(m.open, comp.ID)
		go h.start(context.Background())
	case size == minHeatSize:
		// First time we can run: arm the lobby timeout.
		h.timer = time.AfterFunc(lobbyTimeout, func() {
			m.mu.Lock()
			if m.open[comp.ID] == h {
				delete(m.open, comp.ID)
			}
			m.mu.Unlock()
			h.start(context.Background())
		})
	}
	m.mu.Unlock()

	m.broadcastLobby(h)
	return mem, nil
}

// start generates the heat prompt, persists the heat, schedules the synchronized
// countdown, and begins the live tick loop.
func (h *heat) start(ctx context.Context) {
	h.mu.Lock()
	if h.status != "lobby" {
		h.mu.Unlock()
		return
	}
	if h.timer != nil {
		h.timer.Stop()
	}
	h.status = "countdown"
	members := append([]*heatMember(nil), h.members...)
	h.mu.Unlock()

	p, err := h.mgr.prompts.Generate(ctx, h.comp.PromptLanguage, h.comp.PromptLengthType, int(h.comp.PromptLengthValue))
	if err != nil {
		log.Printf("heat %s: prompt: %v", h.id, err)
		h.closeAll(ctx, "PROMPT_FAILED")
		return
	}
	if _, err := h.mgr.q.CreateHeat(ctx, sqlc.CreateHeatParams{
		ID: h.id, CompetitionID: h.comp.ID, PromptID: p.ID, Status: "countdown",
	}); err != nil {
		log.Printf("heat %s: persist: %v", h.id, err)
	}

	startsAt := time.Now().Add(countdown).UnixMilli()
	h.mu.Lock()
	h.prompt = p.Text
	h.startsAt = startsAt
	h.mu.Unlock()

	pid := p.ID
	for _, mem := range members {
		_ = h.mgr.q.SetAttemptHeat(ctx, sqlc.SetAttemptHeatParams{ID: mem.attemptID, HeatID: &h.id})
		_ = h.mgr.q.SetAttemptPrompt(ctx, sqlc.SetAttemptPromptParams{ID: mem.attemptID, PromptID: &pid})
		mem.c.send(RaceMessage{
			Type: MsgRace, RaceID: mem.attemptID, Prompt: p.Text,
			StartsAt: startsAt, DurationMs: RaceDurationMs(h.comp), Mode: h.comp.Mode,
		}, true)
	}

	// In time mode the clock ends the race, so cap the heat's lifetime to the
	// configured duration (plus a small grace for the final batch flush) rather
	// than the generic max-race ceiling.
	closeAfter := maxRace
	if d := RaceDurationMs(h.comp); d > 0 {
		closeAfter += time.Duration(d)*time.Millisecond + 3*time.Second
	}

	// Activate at startsAt, then run the tick loop.
	time.AfterFunc(countdown, func() {
		h.mu.Lock()
		if h.status == "countdown" {
			h.status = "active"
		}
		h.mu.Unlock()
		_ = h.mgr.q.StartHeat(ctx, h.id)
		go h.tickLoop(ctx)
		time.AfterFunc(closeAfter, func() { h.closeAll(ctx, "") })
	})
}

// tickLoop broadcasts the live board at 2 Hz until the heat closes.
func (h *heat) tickLoop(ctx context.Context) {
	t := time.NewTicker(tickInterval)
	defer t.Stop()
	for range t.C {
		h.mu.Lock()
		if h.closed || h.status != "active" {
			h.mu.Unlock()
			return
		}
		board := h.boardLocked()
		members := append([]*heatMember(nil), h.members...)
		h.mu.Unlock()

		msg := TickMessage{Type: MsgTick, Board: board}
		for _, mem := range members {
			mem.c.send(msg, false) // ephemeral: dropped under backpressure
		}
	}
}

// boardLocked builds the ranked live board. Caller holds h.mu.
func (h *heat) boardLocked() []BoardEntry {
	ms := append([]*heatMember(nil), h.members...)
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].progress > ms[j].progress })
	board := make([]BoardEntry, len(ms))
	for i, mem := range ms {
		board[i] = BoardEntry{PlayerID: mem.player.ID, Name: mem.player.Name, Pos: i + 1, WPM: mem.wpm}
	}
	return board
}

// ingest records a keystroke batch and updates the member's live progress.
func (m *HeatManager) ingest(ctx context.Context, mem *heatMember, h *heat, msg ClientMessage) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if mem.done || h.startsAt == 0 {
		return ""
	}
	if msg.Seq != mem.nextSeq {
		return "BAD_SEQUENCE"
	}
	if len(mem.arrivals) >= maxBatchesPerRun || len(mem.ks)+len(msg.Keys) > maxKeysPerRun {
		return "RUN_TOO_LARGE"
	}
	if !mem.creditConsumed {
		if err := m.enroll.ConsumeCredit(ctx, mem.enrollmentID); err != nil {
			return "CONSUME_CREDIT_FAILED"
		}
		mem.creditConsumed = true
	}
	mem.nextSeq++
	var clientMaxT int64
	for _, k := range msg.Keys {
		if k.T > clientMaxT {
			clientMaxT = k.T
		}
	}
	serverElapsed := time.Now().UnixMilli() - h.startsAt
	ok := anticheat.EnvelopeOK(anticheat.Batch{ClientMaxT: clientMaxT, ServerElapsedMs: serverElapsed})
	if !ok {
		mem.envelopeOK = false
	}
	mem.arrivals = append(mem.arrivals, audit.Arrival{Seq: msg.Seq, ClientMaxT: clientMaxT, ServerElapsedMs: serverElapsed, OK: ok})
	mem.ks = append(mem.ks, msg.Keys...)

	g := anticheat.Grade(h.prompt, mem.ks)
	mem.progress = g.Correct
	if duration := activeDuration(mem.ks); duration > 0 {
		mem.wpm = round1((float64(g.Correct) / 5.0) / (float64(duration) / 60000.0))
	}
	return ""
}

// finish grades, commits and reports a single member's run.
func (m *HeatManager) finish(_ context.Context, mem *heatMember, h *heat) {
	h.mu.Lock()
	if mem.done {
		h.mu.Unlock()
		return
	}
	mem.done = true
	promptText := h.prompt
	envelopeOK := mem.envelopeOK
	ks := append([]anticheat.Keystroke(nil), mem.ks...)
	arrivals := append([]audit.Arrival(nil), mem.arrivals...)
	allDone := h.allDoneLocked()
	h.mu.Unlock()

	if !mem.creditConsumed {
		if err := m.enroll.ConsumeCredit(context.Background(), mem.enrollmentID); err != nil {
			log.Printf("heat %s: consume credit %s: %v", h.id, mem.attemptID, err)
		}
	}

	// Persist on a detached, bounded context so a player disconnect (or an expired
	// request context) can't abort the commit and lose the grade.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	g := GradeRun(promptText, ks, envelopeOK, h.comp.AccuracyFloor, RaceDurationMs(h.comp))
	heatID := h.id
	verdict := g.Verdict
	attempt, err := m.enroll.Commit(ctx, mem.attemptID, enrollment.CommitData{
		HeatID: &heatID, WPM: &g.WPM, Accuracy: &g.Accuracy, Score: &g.Score,
		Verdict: &verdict, AnticheatScore: &g.AnticheatScore,
	})
	if err != nil {
		log.Printf("heat %s: commit %s: %v", h.id, mem.attemptID, err)
		mem.c.send(ErrResult(mem.attemptID, "COMMIT_FAILED"), true)
		return
	}
	if err := m.audit.Store(ctx, mem.attemptID, ks, arrivals); err != nil {
		log.Printf("heat %s: audit %s: %v", h.id, mem.attemptID, err)
	}
	if m.aggregator != nil {
		if err := m.aggregator.Recompute(ctx, h.comp, attempt.EnrollmentID, mem.player.ID, mem.player.Name); err != nil {
			log.Printf("heat %s: aggregate: %v", h.id, err)
		}
	}

	creditsLeft := 0
	if en, err := m.enroll.Enroll(ctx, h.comp, mem.player.ID); err == nil {
		creditsLeft = int(en.CreditsTotal - en.CreditsUsed - en.CreditsReserved)
	}
	mem.c.send(ResultMessage{
		Type: MsgResult, RaceID: mem.attemptID, WPM: g.WPM, Accuracy: g.Accuracy,
		Score: g.Score, Verdict: g.Verdict, Reasons: g.Reasons, CreditsLeft: creditsLeft,
	}, true)

	if allDone {
		h.closeAll(ctx, "")
	}
}

// leave handles a disconnect or voluntary abandon before finishing.
func (m *HeatManager) leave(ctx context.Context, mem *heatMember, h *heat) {
	h.mu.Lock()
	if mem.done {
		h.mu.Unlock()
		return
	}
	mem.done = true // prevent double handling
	h.mu.Unlock()
	if err := m.enroll.Release(ctx, mem.attemptID, !mem.creditConsumed); err != nil {
		log.Printf("heat %s: release %s: %v", h.id, mem.attemptID, err)
	}
}

func (h *heat) allDoneLocked() bool {
	for _, mem := range h.members {
		if !mem.done {
			return false
		}
	}
	return true
}

// closeAll closes the heat, releasing any members who never finished.
func (h *heat) closeAll(ctx context.Context, errCode string) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	h.status = "closed"
	pending := make([]*heatMember, 0)
	for _, mem := range h.members {
		if !mem.done {
			mem.done = true
			pending = append(pending, mem)
		}
	}
	h.mu.Unlock()

	_ = h.mgr.q.SetHeatStatus(ctx, sqlc.SetHeatStatusParams{ID: h.id, Status: "closed"})
	h.mgr.mu.Lock()
	if h.mgr.open[h.comp.ID] == h {
		delete(h.mgr.open, h.comp.ID)
	}
	delete(h.mgr.heats, h.id)
	h.mgr.mu.Unlock()

	for _, mem := range pending {
		if err := h.mgr.enroll.Release(ctx, mem.attemptID, len(mem.ks) == 0); err != nil {
			log.Printf("heat %s: close-release: %v", h.id, err)
		}
		if errCode != "" {
			mem.c.send(ErrMessage{Type: MsgErr, Code: errCode}, true)
		}
	}
}

// broadcastLobby tells all current members the lobby size.
func (m *HeatManager) broadcastLobby(h *heat) {
	h.mu.Lock()
	members := append([]*heatMember(nil), h.members...)
	msg := LobbyMessage{Type: MsgLobby, HeatID: h.id, Players: len(members), Size: maxHeatSize}
	h.mu.Unlock()
	for _, mem := range members {
		mem.c.send(msg, true)
	}
}

func round1(x float64) float64 { return float64(int(x*10+0.5)) / 10 }
