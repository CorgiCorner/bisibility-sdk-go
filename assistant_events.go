package bisibility

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// The server sends a heartbeat about every 10 seconds.
	assistantStreamSilence       = 30 * time.Second
	assistantStreamMaxReconnects = 5
)

var errAssistantStreamSilent = errors.New("assistant event stream is silent")

// AssistantRunEventType names what an event reports.
type AssistantRunEventType string

const (
	AssistantRunEventStarted     AssistantRunEventType = "run.started"
	AssistantRunEventTextDelta   AssistantRunEventType = "text.delta"
	AssistantRunEventToolUpdated AssistantRunEventType = "tool.updated"
	AssistantRunEventRunUpdated  AssistantRunEventType = "run.updated"
	AssistantRunEventError       AssistantRunEventType = "error"
	// AssistantRunEventFinished is the last event of a stream. With run status
	// awaiting_approval the run continues after DecideAssistantToolCall.
	AssistantRunEventFinished AssistantRunEventType = "run.finished"

	assistantRunEventHeartbeat AssistantRunEventType = "heartbeat"
)

// AssistantRunEvent is one stored event of a run. Type tells which fields are set.
type AssistantRunEvent struct {
	Seq  int                   `json:"seq"`
	Type AssistantRunEventType `json:"type"`
	// Run is set for run.started, run.updated and run.finished.
	Run *AssistantRunState `json:"run,omitempty"`
	// ConversationID and AssistantMessageID are set for run.started. UserMessage may be nil
	// there.
	ConversationID     *string           `json:"conversation_id,omitempty"`
	AssistantMessageID *string           `json:"assistant_message_id,omitempty"`
	UserMessage        *AssistantMessage `json:"user_message,omitempty"`
	// MessageID is set for text.delta and tool.updated.
	MessageID *string `json:"message_id,omitempty"`
	// Delta is set for text.delta and continues the text of the message.
	Delta *string `json:"delta,omitempty"`
	// Call is set for tool.updated and replaces the earlier state of the same call.
	Call *AssistantToolCall `json:"call,omitempty"`
	// Error is set for error.
	Error *AssistantError `json:"error,omitempty"`
}

func (t AssistantRunEventType) isKnown() bool {
	switch t {
	case AssistantRunEventStarted, AssistantRunEventTextDelta, AssistantRunEventToolUpdated,
		AssistantRunEventRunUpdated, AssistantRunEventError, AssistantRunEventFinished:
		return true
	default:
		return false
	}
}

func (e *AssistantRunEvent) isComplete() bool {
	switch e.Type {
	case AssistantRunEventStarted:
		return e.Run != nil && e.ConversationID != nil && e.AssistantMessageID != nil
	case AssistantRunEventTextDelta:
		return e.MessageID != nil && e.Delta != nil
	case AssistantRunEventToolUpdated:
		return e.MessageID != nil && e.Call != nil
	case AssistantRunEventError:
		return e.Error != nil
	default:
		return e.Run != nil
	}
}

// parseAssistantRunEvent reads one line. An event of an unknown type keeps only Seq and Type.
func parseAssistantRunEvent(line []byte) (*AssistantRunEvent, error) {
	// encoding/json replaces invalid bytes instead of failing.
	if !utf8.Valid(line) {
		return nil, errors.New("event is not valid UTF-8")
	}
	var header struct {
		Seq  *int                  `json:"seq"`
		Type AssistantRunEventType `json:"type"`
		// UserMessage may be null in run.started, but not missing.
		UserMessage json.RawMessage `json:"user_message"`
	}
	if err := json.Unmarshal(line, &header); err != nil {
		return nil, err
	}
	if header.Seq == nil || header.Type == "" {
		return nil, errors.New("event has no seq or type")
	}
	event := &AssistantRunEvent{Seq: *header.Seq, Type: header.Type}
	if !header.Type.isKnown() {
		return event, nil
	}
	if err := json.Unmarshal(line, event); err != nil {
		return nil, err
	}
	if err := checkRequiredFields(line, reflect.TypeOf(event)); err != nil {
		return nil, err
	}
	if !event.isComplete() || event.Type == AssistantRunEventStarted && header.UserMessage == nil {
		return nil, fmt.Errorf("%s event is incomplete", event.Type)
	}
	return event, nil
}

// AssistantRunEventStream reads the events of one run, each once and in order, over as many
// connections as needed. Call Next, read Event, and check Err after iteration stops. Always
// call Close, which may happen on another goroutine; the other methods belong to one.
type AssistantRunEventStream struct {
	client  *Client
	ctx     context.Context
	path    string
	config  requestConfig
	silence time.Duration
	wait    func(context.Context, time.Duration) error

	event    AssistantRunEvent
	err      error
	lastSeq  int
	failures int
	// received and advanced describe the current connection: any line that proves life, and a
	// new event number.
	received bool
	advanced bool
	// silent means that the previous connection sent nothing for too long.
	silent bool

	// mu guards the fields that Close shares with Next.
	mu         sync.Mutex
	closed     bool
	reading    bool
	runCtx     context.Context
	cancel     context.CancelFunc
	connection *assistantConnection
}

// StreamAssistantRunEvents follows the answer of one run. Pass 0 as after to read from the
// start, or the last number already received to continue. The stream connects on the first
// Next, reconnects by itself and ends after run.finished. The timeout of the HTTP client does
// not apply to it: a connection is replaced after 30 seconds of silence, and the stream fails
// after 5 reconnects in a row that receive nothing. Cancelling ctx stops it with an error. It
// needs an app access token with the api:assistant scope, set with WithAccessToken.
func (c *Client) StreamAssistantRunEvents(ctx context.Context, projectID, runID string, after int, options ...RequestOption) *AssistantRunEventStream {
	stream := &AssistantRunEventStream{
		client:  c,
		ctx:     ctx,
		path:    assistantPath(projectID, "runs/"+url.PathEscape(runID)+"/events"),
		config:  newRequestConfig(options...),
		silence: assistantStreamSilence,
		wait:    waitForRetry,
		lastSeq: after,
	}
	stream.err = requireOpaqueID(runID, "runID")
	if stream.err == nil && (after < 0 || after > math.MaxInt32) {
		stream.err = &ConfigurationError{Message: "after must be between 0 and 2147483647."}
	}
	if stream.err == nil {
		stream.err = c.validateRequestConfiguration(ctx, stream.path, stream.config)
	}
	stream.closed = stream.err != nil
	return stream
}

// Next waits for the next event. It returns false after the last event, an error or Close.
func (s *AssistantRunEventStream) Next() bool {
	s.setReading(true)
	defer s.setReading(false)
	for s.isOpen() {
		event, err := s.read()
		if err != nil {
			s.disconnect()
			if err = s.resume(err); err == nil {
				continue
			}
			// Close interrupts every pending call. That is not a failure of the stream.
			if s.isOpen() {
				s.err = err
			}
			s.Close()
			return false
		}
		if event == nil {
			continue
		}
		s.event = *event
		if event.Type == AssistantRunEventFinished {
			s.Close()
		}
		return true
	}
	return false
}

// Event returns the current event after Next returns true.
func (s *AssistantRunEventStream) Event() AssistantRunEvent { return s.event }

// Err returns the error that ended the stream, or nil after run.finished or Close.
func (s *AssistantRunEventStream) Err() error { return s.err }

// LastSeq returns the number of the last event received. Pass it as after to continue the run
// in a new stream.
func (s *AssistantRunEventStream) LastSeq() int { return s.lastSeq }

// Close ends the stream and its connection. A Next that is waiting returns false. The error is
// always nil, and closing again does nothing.
func (s *AssistantRunEventStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.cancel != nil {
		s.cancel()
	}
	if !s.reading {
		s.closeConnection()
	}
	return nil
}

// setReading makes Next the only user of the connection while it runs. Not every response body
// can be closed during a read, so Close then only cancels the request and Next closes the body.
func (s *AssistantRunEventStream) setReading(reading bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reading = reading
	if s.closed && !reading {
		s.closeConnection()
	}
}

// closeConnection needs mu.
func (s *AssistantRunEventStream) closeConnection() {
	if s.connection != nil {
		s.connection.Close()
		s.connection = nil
	}
}

// isOpen also creates the context that Close cancels, so an unused stream holds nothing.
func (s *AssistantRunEventStream) isOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed && s.runCtx == nil {
		s.runCtx, s.cancel = context.WithCancel(s.ctx)
	}
	return !s.closed
}

// read returns the next new event, or nil for a line that the caller does not see. io.EOF
// means that the server ended the connection.
func (s *AssistantRunEventStream) read() (*AssistantRunEvent, error) {
	if s.ctx.Err() != nil {
		return nil, s.networkError(s.ctx.Err())
	}
	if s.connection == nil {
		if err := s.connect(); err != nil {
			return nil, err
		}
	}
	line, err := s.connection.lines.ReadBytes('\n')
	if err == io.EOF {
		// Without its newline the last line may be cut short. The next connection sends it again.
		return nil, err
	}
	if err != nil {
		return nil, s.connectionError(s.connection.ctx, err)
	}
	if len(bytes.Trim(line, " \t\r\n")) == 0 {
		return nil, nil
	}
	event, err := parseAssistantRunEvent(line)
	if err != nil {
		return nil, &ResponseError{Body: string(line), Cause: err, Method: http.MethodGet, StatusCode: s.connection.statusCode, URL: s.requestURL()}
	}
	switch {
	case event.Type == assistantRunEventHeartbeat:
		s.received = true
		return nil, nil
	case event.Seq <= s.lastSeq:
		return nil, nil
	case event.Seq > s.lastSeq+1:
		return nil, s.networkError(fmt.Errorf("assistant run event %d is missing", s.lastSeq+1))
	}
	s.received = true
	s.advanced = true
	s.lastSeq = event.Seq
	if !event.Type.isKnown() {
		return nil, nil
	}
	return event, nil
}

// resume prepares the next connection after the current one ended with cause, or returns the
// error that ends the stream.
func (s *AssistantRunEventStream) resume(cause error) error {
	received, advanced := s.received, s.advanced
	s.received, s.advanced = false, false
	if received {
		s.failures = 0
	}
	if cause == io.EOF {
		// The server ends long connections on purpose. With new events, continue at once.
		if advanced {
			s.silent = false
			return nil
		}
		if !received {
			cause = s.networkError(io.ErrUnexpectedEOF)
		}
	}
	if cause != io.EOF {
		if s.failures >= assistantStreamMaxReconnects || !canReconnectAssistantStream(cause) {
			return cause
		}
		s.failures++
	}
	var timeoutErr *TimeoutError
	s.silent = errors.As(cause, &timeoutErr)
	delay := retryBackoff(max(s.failures-1, 0))
	var apiErr *APIError
	if errors.As(cause, &apiErr) {
		if retryAfter, ok := apiErr.RetryAfter(); ok {
			delay = retryAfter
		}
	}
	if err := s.wait(s.runCtx, delay); err != nil {
		return s.networkError(err)
	}
	return nil
}

// Reading events changes nothing on the server, so gateway failures are also worth a new try.
func canReconnectAssistantStream(err error) bool {
	var networkErr *NetworkError
	var timeoutErr *TimeoutError
	if errors.As(err, &networkErr) || errors.As(err, &timeoutErr) {
		return true
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.explicitlyNonRetryable() {
		return false
	}
	switch apiErr.StatusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func (s *AssistantRunEventStream) connect() error {
	ctx, cancel := context.WithCancelCause(s.runCtx)
	s.config.query.Set("after", strconv.Itoa(s.lastSeq))
	req, requestURL, err := s.client.newRequest(ctx, http.MethodGet, s.path, s.config)
	if err != nil {
		cancel(nil)
		return err
	}
	req.Header.Set("Accept", "application/x-ndjson, application/problem+json")
	if s.silent {
		// Over HTTP/2 a cancelled request leaves its connection open for the next one, although it
		// may be dead. When another call still holds it, Close keeps later attempts off it. Without
		// silence this must not happen, because it can disturb a call that starts at the same time.
		s.client.httpClient.CloseIdleConnections()
		req.Close = true
	}

	// The client timeout covers the whole body and would cut a healthy stream.
	httpClient := *s.client.httpClient
	httpClient.Timeout = 0
	watchdog := time.AfterFunc(s.silence, func() { cancel(errAssistantStreamSilent) })
	resp, err := httpClient.Do(req)
	watchdog.Stop()
	if err != nil {
		err = s.connectionError(ctx, err)
		cancel(nil)
		return err
	}

	connection := &assistantConnection{ctx: ctx, cancel: cancel, body: resp.Body, watchdog: watchdog, silence: s.silence, statusCode: resp.StatusCode}
	connection.lines = bufio.NewReader(connection)
	resp.Body = connection
	s.mu.Lock()
	s.connection = connection
	s.mu.Unlock()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	_, _, err = readResponse(resp, http.MethodGet, requestURL)
	var networkErr *NetworkError
	if errors.As(err, &networkErr) {
		return s.connectionError(ctx, networkErr.Cause)
	}
	return err
}

func (s *AssistantRunEventStream) disconnect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeConnection()
}

// connectionError tells a cancelled caller and a silent connection from a network failure.
func (s *AssistantRunEventStream) connectionError(ctx context.Context, err error) error {
	if s.ctx.Err() != nil {
		return s.networkError(s.ctx.Err())
	}
	if context.Cause(ctx) == errAssistantStreamSilent {
		return &TimeoutError{Message: fmt.Sprintf("the assistant event stream sent nothing for %s", s.silence)}
	}
	return s.networkError(err)
}

func (s *AssistantRunEventStream) networkError(cause error) error {
	return &NetworkError{Cause: cause, Method: http.MethodGet, URL: s.requestURL()}
}

func (s *AssistantRunEventStream) requestURL() string {
	return mustBuildURL(s.client, s.path, s.config.query)
}

// assistantConnection is a response body that cancels its request after too much silence. The
// watchdog runs only while a read waits, so a slow caller does not count as silence.
type assistantConnection struct {
	ctx        context.Context
	cancel     context.CancelCauseFunc
	body       io.ReadCloser
	lines      *bufio.Reader
	watchdog   *time.Timer
	silence    time.Duration
	statusCode int
}

func (c *assistantConnection) Read(p []byte) (int, error) {
	c.watchdog.Reset(c.silence)
	defer c.watchdog.Stop()
	return c.body.Read(p)
}

func (c *assistantConnection) Close() error {
	c.cancel(nil)
	return c.body.Close()
}
