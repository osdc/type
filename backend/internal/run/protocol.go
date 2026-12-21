package run

import (
	"encoding/json"
	"unicode"
	"unicode/utf8"

	"github.com/osdc/type/internal/anticheat"
)

const (
	maxWSMessageBytes = 64 << 10
	maxEntityIDLen    = 80
	maxJoinCodeLen    = 32
	maxIdempotencyLen = 128
	maxKeysPerBatch   = 64
	maxKeysPerRun     = 12000
	maxBatchesPerRun  = maxKeysPerRun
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
	PracticeType   string `json:"practiceType,omitempty"`
	PracticeValue  int    `json:"practiceValue,omitempty"`

	// keys / done / abandon
	RaceID string                `json:"raceId,omitempty"`
	Seq    int64                 `json:"seq,omitempty"`
	Keys   []anticheat.Keystroke `json:"ks,omitempty"`
}

func validateJoinMessage(msg ClientMessage) string {
	if msg.IdempotencyKey == "" {
		return "NO_IDEMPOTENCY_KEY"
	}
	if len(msg.IdempotencyKey) > maxIdempotencyLen {
		return "BAD_MESSAGE"
	}
	hasID := msg.CompetitionID != ""
	hasCode := msg.JoinCode != ""
	if hasID == hasCode {
		return "NO_COMPETITION"
	}
	if len(msg.CompetitionID) > maxEntityIDLen || len(msg.JoinCode) > maxJoinCodeLen {
		return "BAD_MESSAGE"
	}
	return ""
}

func validateRaceMessage(msg ClientMessage) string {
	if msg.RaceID == "" || len(msg.RaceID) > maxEntityIDLen {
		return "BAD_RACE"
	}
	return ""
}

func validateKeysMessage(msg ClientMessage) string {
	if code := validateRaceMessage(msg); code != "" {
		return code
	}
	if len(msg.Keys) == 0 || len(msg.Keys) > maxKeysPerBatch {
		return "BAD_KEYS"
	}
	for _, k := range msg.Keys {
		if !validKey(k.K) {
			return "BAD_KEYS"
		}
	}
	return ""
}

func validKey(k string) bool {
	if k == "\b" || k == anticheat.SkipWordKey {
		return true
	}
	if !utf8.ValidString(k) || utf8.RuneCountInString(k) != 1 {
		return false
	}
	r, _ := utf8.DecodeRuneInString(k)
	return !unicode.IsControl(r) && !unicode.Is(unicode.Co, r)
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
