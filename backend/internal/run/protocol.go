package run

import (
	"encoding/json"

	"github.com/codelif/type/internal/anticheat"
)

// Client -> server message types.
const (
	MsgJoin    = "join"    // request a run (individual) or enter matchmaking (heat)
	MsgKeys    = "keys"    // a batch of keystrokes
	MsgDone    = "done"    // the run is complete
	MsgAbandon = "abandon" // voluntary abandon
)

// Server -> client message types.
const (
	MsgRace   = "race"   // run is starting: prompt + startsAt
	MsgTick   = "tick"   // live board update (heat)
	MsgResult = "result" // graded outcome
	MsgErr    = "err"    // error
	MsgLobby  = "lobby"  // heat lobby status (waiting for players)
)

// ClientMessage is the tagged envelope for inbound messages. Fields are unioned
// across types; only those relevant to Type are populated.
type ClientMessage struct {
	Type string `json:"type"`

	// join
	CompetitionID  string `json:"competitionId,omitempty"`
	JoinCode       string `json:"joinCode,omitempty"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`

	// keys / done / abandon
	RaceID string                `json:"raceId,omitempty"`
	Seq    int64                 `json:"seq,omitempty"`
	Keys   []anticheat.Keystroke `json:"ks,omitempty"`
}

// RaceMessage tells the client to start typing.
type RaceMessage struct {
	Type       string `json:"type"`
	RaceID     string `json:"raceId"`
	Prompt     string `json:"prompt"`
	StartsAt   int64  `json:"startsAt"`   // server unix ms when the clock starts
	DurationMs int64  `json:"durationMs"` // 0 for fixed-words mode
	Mode       string `json:"mode"`
}

// ResultMessage is the graded outcome sent to the player.
type ResultMessage struct {
	Type        string   `json:"type"`
	RaceID      string   `json:"raceId"`
	WPM         float64  `json:"wpm"`
	Accuracy    float64  `json:"acc"`
	Score       float64  `json:"score"`
	Verdict     string   `json:"verdict"`
	Reasons     []string `json:"reasons,omitempty"`
	Refunded    *bool    `json:"refunded,omitempty"`
	CreditsLeft int      `json:"creditsLeft"`
}

// ErrMessage carries an error code.
type ErrMessage struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

// LobbyMessage reports heat matchmaking status.
type LobbyMessage struct {
	Type     string `json:"type"`
	HeatID   string `json:"heatId"`
	Players  int    `json:"players"`
	Size     int    `json:"size"`
	StartsAt int64  `json:"startsAt,omitempty"`
}

// TickMessage is a live heat board update.
type TickMessage struct {
	Type  string       `json:"type"`
	Board []BoardEntry `json:"board"`
}

// BoardEntry is one row of a live heat board.
type BoardEntry struct {
	PlayerID string  `json:"playerId"`
	Name     string  `json:"name"`
	Pos      int     `json:"pos"`
	WPM      float64 `json:"wpm"`
}

// encode marshals a server message to JSON.
func encode(v any) ([]byte, error) { return json.Marshal(v) }
