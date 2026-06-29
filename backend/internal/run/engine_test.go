package run

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/codelif/type/internal/anticheat"
	"github.com/codelif/type/internal/audit"
	"github.com/codelif/type/internal/competition"
	"github.com/codelif/type/internal/db/sqlc"
	"github.com/codelif/type/internal/enrollment"
	"github.com/codelif/type/internal/id"
	"github.com/codelif/type/internal/leaderboard"
	"github.com/codelif/type/internal/prompt"
)

type harness struct {
	engine *Engine
	q      *sqlc.Queries
	board  *leaderboard.Service
	server *httptest.Server
	player Player
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://type:type@localhost:5432/type?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres not reachable; skipping run engine test")
	}
	rurl := os.Getenv("REDIS_URL")
	if rurl == "" {
		rurl = "redis://localhost:6379/0"
	}
	opt, _ := redis.ParseURL(rurl)
	rdb := redis.NewClient(opt)
	if rdb.Ping(ctx).Err() != nil {
		t.Skip("redis not reachable; skipping run engine test")
	}

	q := sqlc.New(pool)
	board := leaderboard.NewService(pool, q, rdb)
	engine := NewEngine(
		competition.NewService(q),
		enrollment.NewService(pool, q, rdb),
		prompt.NewService(q),
		audit.NewService(q),
		q,
		board,         // real aggregator: verifies engine -> board on commit
		[]string{"*"}, // tests dial from an ephemeral origin
	)
	player := Player{ID: "", Name: "Racer"}

	h := &harness{engine: engine, q: q, board: board, player: player}
	h.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Per-connection player from query params (heat needs distinct players);
		// falls back to the harness default player for the individual tests.
		p := h.player
		if pid := r.URL.Query().Get("pid"); pid != "" {
			p = Player{ID: pid, Name: r.URL.Query().Get("name")}
		}
		engine.ServeWS(w, r, p)
	}))
	t.Cleanup(h.server.Close)
	return h
}

// openIndividual creates an OPEN individual competition with a short prompt for
// fast tests, plus a player, and returns the competition id and player id.
func (h *harness) openIndividual(t *testing.T, words int) (string, string) {
	t.Helper()
	ctx := context.Background()
	gh := time.Now().UnixNano()
	org, err := h.q.UpsertOrganizer(ctx, sqlc.UpsertOrganizerParams{ID: id.New(id.Organizer), GithubID: gh, Name: "O"})
	if err != nil {
		t.Fatal(err)
	}
	player, err := h.q.UpsertPlayer(ctx, sqlc.UpsertPlayerParams{ID: id.New(id.Player), GithubID: gh + 1, Login: fmt.Sprintf("p%d", gh+1), DisplayName: "Racer"})
	if err != nil {
		t.Fatal(err)
	}
	opens := time.Now().Add(-time.Hour)
	closes := time.Now().Add(time.Hour)
	comp, err := h.q.CreateCompetition(ctx, sqlc.CreateCompetitionParams{
		ID: id.New(id.Competition), OrganizerID: org.ID, Name: "C",
		Mode: competition.ModeIndividual, AttemptsN: 3, Scoring: competition.ScoringBest,
		MinAttemptsToQualify: 1, PromptLanguage: "english-1k", PromptLengthType: "words",
		PromptLengthValue: int32(words), AccuracyFloor: 0.9, AbandonRefundCap: 2,
		TimingType: competition.TimingWindow, OpensAt: &opens, ClosesAt: &closes,
		JoinCode: id.JoinCode(), Status: competition.StatusOpen, Visibility: competition.VisibilityUnlisted,
	})
	if err != nil {
		t.Fatal(err)
	}
	return comp.ID, player.ID
}

func (h *harness) dial(t *testing.T) *websocket.Conn {
	t.Helper()
	return h.dialAs(t, "")
}

// dialAs dials the WS endpoint optionally identifying as a specific player.
func (h *harness) dialAs(t *testing.T, pid string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(h.server.URL, "http") + "/ws"
	if pid != "" {
		url += "?pid=" + pid + "&name=" + pid
	}
	c, _, err := websocket.Dial(context.Background(), url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return c
}

// openHeatComp creates an OPEN heat-mode competition and returns its id.
func (h *harness) openHeatComp(t *testing.T, words int) string {
	t.Helper()
	ctx := context.Background()
	gh := time.Now().UnixNano()
	org, err := h.q.UpsertOrganizer(ctx, sqlc.UpsertOrganizerParams{ID: id.New(id.Organizer), GithubID: gh, Name: "O"})
	if err != nil {
		t.Fatal(err)
	}
	opens := time.Now().Add(-time.Hour)
	closes := time.Now().Add(time.Hour)
	comp, err := h.q.CreateCompetition(ctx, sqlc.CreateCompetitionParams{
		ID: id.New(id.Competition), OrganizerID: org.ID, Name: "Heat",
		Mode: competition.ModeHeat, AttemptsN: 3, Scoring: competition.ScoringBest,
		MinAttemptsToQualify: 1, PromptLanguage: "english-1k", PromptLengthType: "words",
		PromptLengthValue: int32(words), AccuracyFloor: 0.9, AbandonRefundCap: 2,
		TimingType: competition.TimingWindow, OpensAt: &opens, ClosesAt: &closes,
		JoinCode: id.JoinCode(), Status: competition.StatusOpen, Visibility: competition.VisibilityUnlisted,
	})
	if err != nil {
		t.Fatal(err)
	}
	return comp.ID
}

// createPlayer inserts a player and returns its id.
func (h *harness) createPlayer(t *testing.T, name string) string {
	t.Helper()
	gh := time.Now().UnixNano() + int64(len(name)*7+1)
	p, err := h.q.UpsertPlayer(context.Background(), sqlc.UpsertPlayerParams{
		ID: id.New(id.Player), GithubID: gh, Login: fmt.Sprintf("%s%d", name, gh), DisplayName: name,
	})
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

// readUntil reads messages, ignoring lobby/tick, until one of wantTypes arrives.
func readUntil(t *testing.T, c *websocket.Conn, wantTypes ...string) map[string]any {
	t.Helper()
	want := map[string]bool{}
	for _, w := range wantTypes {
		want[w] = true
	}
	for {
		var m map[string]any
		if err := wsjson.Read(context.Background(), c, &m); err != nil {
			t.Fatalf("read: %v", err)
		}
		if want[m["type"].(string)] {
			return m
		}
	}
}

// join sends a join and returns the race message.
func join(t *testing.T, c *websocket.Conn, compID, key string) RaceMessage {
	t.Helper()
	ctx := context.Background()
	if err := wsjson.Write(ctx, c, ClientMessage{Type: MsgJoin, CompetitionID: compID, IdempotencyKey: key}); err != nil {
		t.Fatalf("write join: %v", err)
	}
	var race RaceMessage
	if err := wsjson.Read(ctx, c, &race); err != nil {
		t.Fatalf("read race: %v", err)
	}
	if race.Type != MsgRace || race.Prompt == "" {
		t.Fatalf("bad race message: %+v", race)
	}
	return race
}

func readResult(t *testing.T, c *websocket.Conn) ResultMessage {
	t.Helper()
	var res ResultMessage
	if err := wsjson.Read(context.Background(), c, &res); err != nil {
		t.Fatalf("read result: %v", err)
	}
	return res
}

func TestIndividualRunAccepted(t *testing.T) {
	h := newHarness(t)
	compID, playerID := h.openIndividual(t, 8)
	h.player.ID = playerID
	c := h.dial(t)
	defer c.Close(websocket.StatusNormalClosure, "")
	ctx := context.Background()

	race := join(t, c, compID, "run-1")

	// Type the prompt correctly, paced in real time so the arrival envelope is
	// satisfied. Varied sleeps keep the inter-key CV human (not robotic).
	start := time.Now()
	sleeps := []time.Duration{60, 110, 75, 95, 85}
	for i, r := range race.Prompt {
		time.Sleep(sleeps[i%len(sleeps)] * time.Millisecond)
		k := anticheat.Keystroke{K: string(r), T: time.Since(start).Milliseconds()}
		if err := wsjson.Write(ctx, c, ClientMessage{Type: MsgKeys, RaceID: race.RaceID, Seq: int64(i), Keys: []anticheat.Keystroke{k}}); err != nil {
			t.Fatalf("write keys: %v", err)
		}
	}
	if err := wsjson.Write(ctx, c, ClientMessage{Type: MsgDone, RaceID: race.RaceID}); err != nil {
		t.Fatalf("write done: %v", err)
	}

	res := readResult(t, c)
	if res.Verdict != anticheat.VerdictAccepted {
		t.Fatalf("verdict = %s (reasons %v), want accepted", res.Verdict, res.Reasons)
	}
	if res.Score <= 0 {
		t.Fatalf("score = %v, want > 0", res.Score)
	}
	if res.Accuracy < 0.99 {
		t.Fatalf("accuracy = %v, want ~1.0", res.Accuracy)
	}
	if res.CreditsLeft != 2 {
		t.Fatalf("creditsLeft = %d, want 2", res.CreditsLeft)
	}

	// Audit stream must have been persisted.
	if _, err := h.q.GetRunAudit(ctx, race.RaceID); err != nil {
		t.Fatalf("audit not stored: %v", err)
	}

	// The commit must have updated the leaderboard via the aggregator hook.
	board, err := h.board.List(ctx, compID, 10)
	if err != nil {
		t.Fatalf("leaderboard: %v", err)
	}
	if len(board) != 1 || board[0].PlayerID != playerID {
		t.Fatalf("leaderboard = %+v, want one entry for %s", board, playerID)
	}
	if board[0].Score != res.Score {
		t.Fatalf("board score = %v, want %v", board[0].Score, res.Score)
	}
}

func TestIndividualRunRejectedTooFast(t *testing.T) {
	h := newHarness(t)
	compID, playerID := h.openIndividual(t, 8)
	h.player.ID = playerID
	c := h.dial(t)
	defer c.Close(websocket.StatusNormalClosure, "")
	ctx := context.Background()

	race := join(t, c, compID, "run-fast")
	// 10ms/char, delivered immediately: clientMaxT stays small (envelope OK) but
	// the duration floor (>=50ms/char) rejects it.
	ks := make([]anticheat.Keystroke, 0)
	var tms int64
	for _, r := range race.Prompt {
		tms += 10
		ks = append(ks, anticheat.Keystroke{K: string(r), T: tms})
	}
	_ = wsjson.Write(ctx, c, ClientMessage{Type: MsgKeys, RaceID: race.RaceID, Seq: 0, Keys: ks})
	_ = wsjson.Write(ctx, c, ClientMessage{Type: MsgDone, RaceID: race.RaceID})

	res := readResult(t, c)
	if res.Verdict != anticheat.VerdictRejected {
		t.Fatalf("verdict = %s, want rejected", res.Verdict)
	}
	if res.Score != 0 {
		t.Fatalf("score = %v, want 0", res.Score)
	}
	// Rejected run still burns the credit.
	if res.CreditsLeft != 2 {
		t.Fatalf("creditsLeft = %d, want 2 (rejected burns credit)", res.CreditsLeft)
	}
}

func TestIndividualRunEnvelopeViolation(t *testing.T) {
	h := newHarness(t)
	compID, playerID := h.openIndividual(t, 8)
	h.player.ID = playerID
	c := h.dial(t)
	defer c.Close(websocket.StatusNormalClosure, "")
	ctx := context.Background()

	race := join(t, c, compID, "run-env")
	// A human-looking 90ms/char timeline delivered instantly: clientMaxT grows to
	// seconds while server-elapsed is ~0, exceeding the envelope -> rejected.
	ks := make([]anticheat.Keystroke, 0)
	var tms int64
	for _, r := range race.Prompt {
		tms += 90
		ks = append(ks, anticheat.Keystroke{K: string(r), T: tms})
	}
	_ = wsjson.Write(ctx, c, ClientMessage{Type: MsgKeys, RaceID: race.RaceID, Seq: 0, Keys: ks})
	_ = wsjson.Write(ctx, c, ClientMessage{Type: MsgDone, RaceID: race.RaceID})

	res := readResult(t, c)
	if res.Verdict != anticheat.VerdictRejected {
		t.Fatalf("verdict = %s, want rejected (envelope)", res.Verdict)
	}
	found := false
	for _, r := range res.Reasons {
		if r == "envelope_violation" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected envelope_violation, got reasons %v", res.Reasons)
	}
}

// playHeat dials as pid, joins the heat, waits for the synchronized start, types
// the prompt correctly (paced so the arrival envelope holds), and returns the
// result message.
func playHeat(t *testing.T, h *harness, compID, pid string, out chan<- map[string]any) {
	t.Helper()
	ctx := context.Background()
	c := h.dialAs(t, pid)
	defer c.Close(websocket.StatusNormalClosure, "")

	if err := wsjson.Write(ctx, c, ClientMessage{Type: MsgJoin, CompetitionID: compID, IdempotencyKey: "heat-" + pid}); err != nil {
		t.Errorf("join: %v", err)
		out <- nil
		return
	}
	race := readUntil(t, c, MsgRace)
	prompt := race["prompt"].(string)
	startsAt := int64(race["startsAt"].(float64))

	// Wait out the countdown, then type relative to the shared start.
	if d := startsAt - time.Now().UnixMilli(); d > 0 {
		time.Sleep(time.Duration(d) * time.Millisecond)
	}
	sleeps := []time.Duration{55, 120, 70, 100, 80}
	for i, r := range prompt {
		time.Sleep(sleeps[i%len(sleeps)] * time.Millisecond)
		k := anticheat.Keystroke{K: string(r), T: time.Now().UnixMilli() - startsAt}
		_ = wsjson.Write(ctx, c, ClientMessage{Type: MsgKeys, RaceID: race["raceId"].(string), Seq: int64(i), Keys: []anticheat.Keystroke{k}})
	}
	_ = wsjson.Write(ctx, c, ClientMessage{Type: MsgDone, RaceID: race["raceId"].(string)})
	out <- readUntil(t, c, MsgResult)
}

func TestHeatTwoPlayers(t *testing.T) {
	h := newHarness(t)
	compID := h.openHeatComp(t, 6)
	p1 := h.createPlayer(t, "heatA")
	p2 := h.createPlayer(t, "heatB")

	out := make(chan map[string]any, 2)
	go playHeat(t, h, compID, p1, out)
	go playHeat(t, h, compID, p2, out)

	for i := 0; i < 2; i++ {
		res := <-out
		if res == nil {
			t.Fatal("player failed to produce a result")
		}
		if v := res["verdict"].(string); v != anticheat.VerdictAccepted {
			t.Fatalf("heat verdict = %s (reasons %v), want accepted", v, res["reasons"])
		}
	}

	// Both runs should appear on the competition leaderboard.
	board, err := h.board.List(context.Background(), compID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(board) != 2 {
		t.Fatalf("heat leaderboard size = %d, want 2", len(board))
	}
}
