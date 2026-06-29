package run

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// conn wraps a WebSocket with a single writer goroutine so multiple producers
// (the read loop, the heat tick broadcaster, result delivery) can send
// concurrently without violating coder/websocket's one-writer rule.
type conn struct {
	ws        *websocket.Conn
	out       chan []byte
	done      chan struct{}
	closeOnce sync.Once
}

func newConn(ws *websocket.Conn) *conn {
	return &conn{
		ws:   ws,
		out:  make(chan []byte, 64),
		done: make(chan struct{}),
	}
}

// writeLoop drains queued messages to the socket until done or error.
func (c *conn) writeLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.done:
			return
		case b := <-c.out:
			wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := c.ws.Write(wctx, websocket.MessageText, b)
			cancel()
			if err != nil {
				c.close()
				return
			}
		}
	}
}

// send queues a message. Reliable messages (race, result) block briefly to avoid
// dropping; ephemeral ones (ticks) are dropped if the buffer is full.
func (c *conn) send(v any, reliable bool) {
	b, err := json.Marshal(v)
	if err != nil {
		log.Printf("run: marshal outbound message %T: %v", v, err)
		return
	}
	if reliable {
		select {
		case c.out <- b:
		case <-c.done:
		case <-time.After(5 * time.Second):
			log.Printf("run: dropped reliable message %T (writer backpressure/closed)", v)
		}
		return
	}
	select {
	case c.out <- b:
	default: // drop ephemeral tick under backpressure
	}
}

func (c *conn) close() {
	c.closeOnce.Do(func() { close(c.done) })
}
