package router

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"emperror.dev/errors"
	"github.com/gin-gonic/gin"
	ws "github.com/gorilla/websocket"
	"github.com/protoxon/sls/daemon/api/router/middleware"
	"github.com/protoxon/sls/daemon/api/router/websocket"
	"github.com/protoxon/sls/daemon/server"
	"golang.org/x/time/rate"
)

const websocketSlotLimit = 30

// websocketAuthTimeout closes a socket that never sends a valid console token.
// The session slot is taken only after that token is accepted.
var websocketAuthTimeout = 10 * time.Second

// maxWebsocketMessageSize is the maximum decompressed size of an inbound
// websocket message.
const maxWebsocketMessageSize int64 = 32_768

var (
	errTooManyWebsockets        = errors.New("too many open websocket connections")
	errWebsocketMessageTooLarge = errors.New("websocket message exceeds size limit")
)

var expectedCloseCodes = []int{
	ws.CloseGoingAway,
	ws.CloseAbnormalClosure,
	ws.CloseNormalClosure,
	ws.CloseNoStatusReceived,
	ws.CloseServiceRestart,
}

func readWebsocketMessage(conn *ws.Conn, limit int64) (int, []byte, error) {
	t, r, err := conn.NextReader()
	if err != nil {
		return 0, nil, err
	}
	p, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return 0, nil, err
	}
	if int64(len(p)) > limit {
		return 0, nil, errWebsocketMessageTooLarge
	}
	return t, p, nil
}

// getServerWebsocket upgrades a connection. Listeners start after the client
// sends a valid auth frame. The route is not behind the node bearer token.
func getServerWebsocket(c *gin.Context) {
	s := middleware.ExtractServer(c)

	// Authenticated sessions are capped per server. The count does not include
	// sockets that have not presented a valid console token yet.
	if s.Websockets().Len() >= websocketSlotLimit {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "Too many open websocket connections.",
		})

		return
	}

	c.Header("Content-Security-Policy", "default-src 'self'")
	c.Header("X-Frame-Options", "DENY")

	// Create a context that can be canceled when the user disconnects from this
	// socket that will also cancel listeners running in separate threads. If the
	// connection itself is terminated listeners using this context will also be
	// closed.
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()

	handler, err := websocket.GetHandler(s, c.Writer, c.Request, c)
	if err != nil {
		middleware.CaptureAndAbort(c, err)
		return
	}

	// Reserve a session slot only after the console token is accepted, so an
	// unauthenticated connection cannot fill the per-server limit.
	//
	// Messages are handled in their own goroutines which can outlive this function, so
	// a connection that authenticates after it has closed is not tracked.
	var (
		trackMu     sync.Mutex
		closed      bool
		reserved    atomic.Bool
		reserveOnce sync.Once
		reserveErr  error
	)
	authTimer := time.AfterFunc(websocketAuthTimeout, cancel)
	defer authTimer.Stop()
	handler.SetReserve(func() error {
		trackMu.Lock()
		defer trackMu.Unlock()
		if closed || !authTimer.Stop() {
			return context.Canceled
		}
		reserveOnce.Do(func() {
			if !s.Websockets().TryPush(handler.Uuid(), &cancel, websocketSlotLimit) {
				reserveErr = errTooManyWebsockets
				return
			}
			reserved.Store(true)
		})
		return reserveErr
	})
	handler.Logger().Debug("opening connection to server websocket")
	defer func() {
		trackMu.Lock()
		closed = true
		trackMu.Unlock()
		if reserved.Load() {
			s.Websockets().Remove(handler.Uuid())
		}
	}()

	go func() {
		select {
		// When the main context is canceled (through disconnect, server deletion, or server
		// suspension) close the connection itself.
		case <-ctx.Done():
			handler.Logger().Debug("closing connection to server websocket")
			if err := handler.Connection.Close(); err != nil {
				handler.Logger().WithError(err).Error("failed to close websocket connection")
			}
		}
	}()

	go func() {
		select {
		case <-ctx.Done():
			return
		// If the server is deleted we need to send a close message to the connected client
		// so that they disconnect since there will be no more events sent along. Listen for
		// the request context being closed to break this loop, otherwise this routine will
		// be left hanging in the background.
		case <-s.Context().Done():
			cancel()
		}
	}()

	// Due to how websockets are handled we need to connect to the socket
	// and _then_ abort it if the server is suspended. You cannot capture
	// the HTTP response in the websocket client, thus we connect and then
	// immediately close with failure.
	if s.IsSuspended() {
		_ = handler.SendClose(4409, "server is suspended")

		return
	}

	// There is a separate rate limiter that applies to individual message types
	// within the actual websocket logic handler. _This_ rate limiter just exists
	// to avoid enormous floods of data through the socket since we need to parse
	// JSON each time. This rate limit realistically should never be hit since this
	// would require sending 50+ messages a second over the websocket (no more than
	// 10 per 200ms).
	var throttled bool
	rl := rate.NewLimiter(rate.Every(time.Millisecond*200), 10)

	for {
		t, p, err := readWebsocketMessage(handler.Connection, maxWebsocketMessageSize)
		if err != nil {
			if errors.Is(err, errWebsocketMessageTooLarge) {
				_ = handler.SendClose(ws.CloseMessageTooBig, "message too large")
				break
			}
			if ws.IsUnexpectedCloseError(err, expectedCloseCodes...) {
				handler.Logger().WithField("error", err).Warn("error handling websocket message for server")
			}
			break
		}

		if !rl.Allow() {
			if !throttled {
				throttled = true
				_ = handler.SendThrottled("global")
			}
			continue
		}

		throttled = false

		// Drop non-text frames.
		if t != ws.TextMessage {
			continue
		}

		// Discard and JSON parse errors into the void and don't continue processing this
		// specific socket request. If we did a break here the client would get disconnected
		// from the socket, which is NOT what we want to do.
		var j websocket.Message
		if err := json.Unmarshal(p, &j); err != nil {
			continue
		}

		go func(msg websocket.Message) {
			// Close this connection if handling the message panics.
			defer func() {
				if r := recover(); r != nil {
					handler.Logger().WithField("panic", r).Error("recovered from panic while handling websocket message")
					cancel()
				}
			}()
			if err := handler.HandleInbound(ctx, msg); err != nil {
				if errors.Is(err, server.ErrSuspended) {
					cancel()
				} else {
					_ = handler.SendErrorJson(msg, err)
				}
			}
		}(j)
	}
}
