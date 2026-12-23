package bisibility

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// connectionStep scripts one connection: the body, then an error, silence or a clean end.
// stall never answers, and refuse fails to connect.
type connectionStep struct {
	body    string
	chunk   int
	failure error
	hang    bool
	stall   bool
	refuse  error
	status  int
	header  http.Header
}

type scriptedBody struct {
	ctx    context.Context
	step   connectionStep
	offset int
	closed *atomic.Int32
	hung   chan<- struct{}
}

func (b *scriptedBody) Read(p []byte) (int, error) {
	if b.ctx.Err() != nil {
		return 0, b.ctx.Err()
	}
	if b.offset < len(b.step.body) {
		if b.step.chunk > 0 && len(p) > b.step.chunk {
			p = p[:b.step.chunk]
		}
		n := copy(p, b.step.body[b.offset:])
		b.offset += n
		return n, nil
	}
	if b.step.hang {
		b.hung <- struct{}{}
		<-b.ctx.Done()
		return 0, b.ctx.Err()
	}
	if b.step.failure != nil {
		return 0, b.step.failure
	}
	return 0, io.EOF
}

func (b *scriptedBody) Close() error {
	b.closed.Add(1)
	return nil
}

// scriptedStream reads a run from scripted connections and records every wait.
type scriptedStream struct {
	*AssistantRunEventStream
	after  []string
	alone  []bool
	delays []time.Duration
	opened int32
	closed atomic.Int32
	hung   chan struct{}
}

func newScriptedStream(t *testing.T, ctx context.Context, after int, steps ...connectionStep) *scriptedStream {
	t.Helper()
	script := &scriptedStream{hung: make(chan struct{}, 10)}
	client, err := NewClient(WithAccessToken(assistantToken), WithProjectID(additionsProject), WithBaseURL("https://api.example.com/api/v1"), WithHTTPClient(&http.Client{
		Timeout: time.Nanosecond,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if _, hasDeadline := r.Context().Deadline(); hasDeadline {
				t.Error("the client timeout applies to the stream")
			}
			assertEqual(t, r.Method, http.MethodGet)
			assertEqual(t, r.URL.Path, "/api/v1/projects/"+additionsProject+"/assistant/runs/run-1/events")
			assertEqual(t, r.Header.Get("Accept"), "application/x-ndjson, application/problem+json")
			assertEqual(t, r.Header.Get("Authorization"), "Bearer "+assistantToken)
			assertEqual(t, r.Header.Get(projectHeader), additionsProject)
			assertEqual(t, r.Header.Get("X-Bisibility-Source"), "sdk")
			assertEqual(t, r.Header.Get("X-Request"), "yes")
			index := len(script.after)
			script.alone = append(script.alone, r.Close)
			script.after = append(script.after, r.URL.Query().Get("after"))
			if index >= len(steps) {
				t.Errorf("unexpected connection %d", index+1)
				return nil, errors.New("unexpected connection")
			}
			step := steps[index]
			if step.refuse != nil {
				return nil, step.refuse
			}
			if step.stall {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			script.opened++
			if step.status == 0 {
				step.status = http.StatusOK
			}
			if step.header == nil {
				step.header = http.Header{}
			}
			return &http.Response{StatusCode: step.status, Header: step.header, Request: r, Body: &scriptedBody{ctx: r.Context(), step: step, closed: &script.closed, hung: script.hung}}, nil
		}),
	}))
	if err != nil {
		t.Fatal(err)
	}
	script.AssistantRunEventStream = client.StreamAssistantRunEvents(ctx, additionsProject, "run-1", after, WithRequestHeader("X-Request", "yes"))
	script.wait = func(ctx context.Context, delay time.Duration) error {
		script.delays = append(script.delays, delay)
		return ctx.Err()
	}
	t.Cleanup(func() { script.Close() })
	return script
}

// collect reads the whole stream: the text of a delta, or the type of another event.
func (s *scriptedStream) collect(t *testing.T) string {
	t.Helper()
	var events []string
	for s.Next() {
		event := s.Event()
		assertEqual(t, s.LastSeq(), event.Seq)
		if event.Delta != nil {
			events = append(events, *event.Delta)
		} else {
			events = append(events, string(event.Type))
		}
	}
	assertEqual(t, s.closed.Load(), s.opened)
	return strings.Join(events, " ")
}

func (s *scriptedStream) expect(t *testing.T, events, after string, delays ...time.Duration) {
	t.Helper()
	assertEqual(t, s.collect(t), events)
	if err := s.Err(); err != nil {
		t.Fatalf("stream error: %v", err)
	}
	assertEqual(t, strings.Join(s.after, " "), after)
	if len(delays)+len(s.delays) > 0 && !reflect.DeepEqual(s.delays, delays) {
		t.Fatalf("delays = %v, want %v", s.delays, delays)
	}
}

func deltaLine(seq int, text string) string {
	return fmt.Sprintf(`{"seq":%d,"type":"text.delta","message_id":"message-1","delta":%q}`+"\n", seq, text)
}

func heartbeatLine(seq int) string { return fmt.Sprintf(`{"seq":%d,"type":"heartbeat"}`+"\n", seq) }

func runLine(seq int, eventType AssistantRunEventType, status AssistantRunStatus) string {
	return fmt.Sprintf(`{"seq":%d,"type":%q,"run":{"id":"run-1","status":%q,"model_id":"model","provider":"openai","funding":"credits","started_at":"2026-12-22T05:00:00.000Z","finished_at":null,"error":null,"usage":null,"usage_uncertain":false}}`+"\n", seq, eventType, status)
}

func assistantCallJSON(status string) string {
	return fmt.Sprintf(`{"id":"call-1","status":%q,"category":"paid","title":"Check","summary":"Checks one keyword.","tool_name":"run_rank_check","args_preview":[{"label":"Keyword","value":"example"}],"args_hash":%q,"max_cost_cents":25,"estimated_cost_cents":25,"expires_at":"2026-12-22T05:00:00.000Z","error":null,"result":null,"target":null,"tool_funding":null}`, status, strings.Repeat("a", 64))
}

func finishedLine(seq int) string {
	return runLine(seq, AssistantRunEventFinished, AssistantRunStatusCompleted)
}

func TestAssistantStreamReadsLinesSplitAnywhere(t *testing.T) {
	long := strings.Repeat("ż", 100_000)
	body := deltaLine(1, "zażółć") + "\n \r\n" + strings.Replace(deltaLine(2, "b"), "\n", "\r\n", 1) + deltaLine(3, long) + finishedLine(4) + deltaLine(5, "late")
	stream := newScriptedStream(t, context.Background(), 0, connectionStep{body: body, chunk: 1})
	stream.expect(t, "zażółć b "+long+" run.finished", "0")
}

func TestAssistantStreamEventFields(t *testing.T) {
	call := assistantCallJSON("proposed")
	message := `{"id":"message-1","role":"user","seq":1,"run_id":null,"partial":false,"created_at":"2026-12-22T05:00:00.000Z","parts":[{"type":"text","text":"Which?"}]}`
	started := strings.TrimSuffix(strings.TrimSpace(runLine(1, AssistantRunEventStarted, AssistantRunStatusStreaming)), "}")
	stream := newScriptedStream(t, context.Background(), 0, connectionStep{body: started + `,"conversation_id":"conversation-1","assistant_message_id":"message-2","user_message":` + message + "}\n" +
		`{"seq":2,"type":"tool.updated","message_id":"message-2","call":` + call + "}\n" +
		runLine(3, AssistantRunEventRunUpdated, AssistantRunStatusRunningTool) +
		`{"seq":4,"type":"error","error":{"code":"timeout","message":"Too slow."}}` + "\n" +
		runLine(5, AssistantRunEventFinished, AssistantRunStatusFailed)})

	var events []AssistantRunEvent
	for stream.Next() {
		events = append(events, stream.Event())
	}
	if stream.Err() != nil || len(events) != 5 {
		t.Fatalf("events = %d, error = %v", len(events), stream.Err())
	}
	assertEqual(t, *events[0].ConversationID, "conversation-1")
	assertEqual(t, *events[0].AssistantMessageID, "message-2")
	assertEqual(t, *events[0].UserMessage.Parts[0].Text, "Which?")
	assertEqual(t, events[0].Run.StartedAt, time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC))
	assertEqual(t, *events[1].Call.MaxCostCents, 25)
	assertEqual(t, *events[1].MessageID, "message-2")
	assertEqual(t, events[2].Run.Status, AssistantRunStatusRunningTool)
	assertEqual(t, events[3].Error.Code, AssistantErrorTimeout)
	assertEqual(t, events[4].Run.Status, AssistantRunStatusFailed)
}

func TestAssistantStreamResumesWithoutLosingOrRepeating(t *testing.T) {
	stream := newScriptedStream(t, context.Background(), 0,
		connectionStep{body: deltaLine(1, "a") + deltaLine(2, "b") + `{"seq":3,"type":"te`, failure: io.ErrUnexpectedEOF},
		connectionStep{body: deltaLine(2, "b") + deltaLine(3, "c")},
		connectionStep{body: finishedLine(4)},
	)
	stream.expect(t, "a b c run.finished", "0 2 3", 500*time.Millisecond)
}

func TestAssistantStreamIgnoresALineWithoutItsNewline(t *testing.T) {
	stream := newScriptedStream(t, context.Background(), 0,
		connectionStep{body: deltaLine(1, "a") + strings.TrimSpace(deltaLine(2, "cut"))},
		connectionStep{body: deltaLine(2, "whole") + finishedLine(3)},
	)
	stream.expect(t, "a whole run.finished", "0 1")
}

func TestAssistantStreamSkipsHeartbeatsAndUnknownTypes(t *testing.T) {
	stream := newScriptedStream(t, context.Background(), 0,
		connectionStep{body: deltaLine(1, "a") + heartbeatLine(1) + `{"seq":2,"type":"new.kind","run":5}` + "\n"},
		connectionStep{body: heartbeatLine(9) + deltaLine(3, "c") + finishedLine(4)},
	)
	stream.expect(t, "a c run.finished", "0 2")
}

func TestAssistantStreamReadsAgainAfterAMissingNumber(t *testing.T) {
	stream := newScriptedStream(t, context.Background(), 0,
		connectionStep{body: deltaLine(1, "a") + deltaLine(3, "c")},
		connectionStep{body: deltaLine(2, "b") + deltaLine(3, "c") + finishedLine(4)},
	)
	stream.expect(t, "a b c run.finished", "0 1", 500*time.Millisecond)
}

func TestAssistantStreamContinuesAfterADecision(t *testing.T) {
	stream := newScriptedStream(t, context.Background(), 6, connectionStep{body: runLine(7, AssistantRunEventFinished, AssistantRunStatusAwaitingApproval)})
	stream.expect(t, "run.finished", "6")
	assertEqual(t, stream.Event().Run.Status, AssistantRunStatusAwaitingApproval)

	next := newScriptedStream(t, context.Background(), stream.LastSeq(), connectionStep{body: finishedLine(8)})
	next.expect(t, "run.finished", "7")
}

func TestAssistantStreamRejectsBrokenEvents(t *testing.T) {
	for name, line := range map[string]string{
		"not JSON":              "not json",
		"null":                  "null",
		"no seq":                `{"type":"heartbeat"}`,
		"no type":               `{"seq":2}`,
		"text seq":              `{"seq":"2","type":"heartbeat"}`,
		"invalid UTF-8":         strings.Replace(deltaLine(2, "x"), "x", "\xff", 1),
		"delta without text":    `{"seq":2,"type":"text.delta","message_id":"message-1"}`,
		"delta without message": `{"seq":2,"type":"text.delta","delta":"a"}`,
		"delta of another type": `{"seq":2,"type":"text.delta","message_id":"message-1","delta":5}`,
		"tool without call":     `{"seq":2,"type":"tool.updated","message_id":"message-1"}`,
		"empty call":            `{"seq":2,"type":"tool.updated","message_id":"message-1","call":{}}`,
		"error without details": `{"seq":2,"type":"error"}`,
		"start without IDs":     runLine(2, AssistantRunEventStarted, AssistantRunStatusStreaming),
		"update without run":    `{"seq":2,"type":"run.updated"}`,
		"finish with empty run": `{"seq":2,"type":"run.finished","run":{}}`,
		"run without its start": strings.Replace(finishedLine(2), `"started_at"`, `"started"`, 1),
		"run without its model": strings.Replace(finishedLine(2), `"model_id":"model"`, `"model_id":null`, 1),
		"run without an error":  strings.Replace(finishedLine(2), `"error":null,`, "", 1),
		"incomplete usage":      strings.Replace(finishedLine(2), `"usage":null`, `"usage":{"certainty":"measured"}`, 1),
		"call without a title":  `{"seq":2,"type":"tool.updated","message_id":"message-1","call":` + strings.Replace(assistantCallJSON("proposed"), `"title"`, `"name"`, 1) + `}`,
		"incomplete argument":   `{"seq":2,"type":"tool.updated","message_id":"message-1","call":` + strings.Replace(assistantCallJSON("proposed"), `"value"`, `"text"`, 1) + `}`,
		"error without message": `{"seq":2,"type":"error","error":{"code":"internal"}}`,
		"start without message": strings.TrimSuffix(strings.TrimSpace(runLine(2, AssistantRunEventStarted, AssistantRunStatusStreaming)), "}") + `,"conversation_id":"conversation-1","assistant_message_id":"message-2"}`,
	} {
		t.Run(name, func(t *testing.T) {
			stream := newScriptedStream(t, context.Background(), 0, connectionStep{body: deltaLine(1, "a") + strings.TrimSpace(line) + "\n" + finishedLine(3)})
			assertEqual(t, stream.collect(t), "a")
			var response *ResponseError
			if !errors.As(stream.Err(), &response) {
				t.Fatalf("expected a response error, got %v", stream.Err())
			}
			assertEqual(t, len(stream.after), 1)
		})
	}
}

func TestAssistantStreamCleanEnds(t *testing.T) {
	first, second := 500*time.Millisecond, time.Second
	stream := newScriptedStream(t, context.Background(), 0,
		connectionStep{body: deltaLine(1, "a")},
		connectionStep{body: heartbeatLine(1)},
		connectionStep{body: heartbeatLine(1)},
		connectionStep{},
		connectionStep{},
		connectionStep{body: heartbeatLine(1)},
		connectionStep{body: finishedLine(2)},
	)
	stream.expect(t, "a run.finished", "0 1 1 1 1 1 1", first, first, first, second, first)
}

func repeatStep(step connectionStep, count int) []connectionStep {
	steps := make([]connectionStep, count)
	for index := range steps {
		steps[index] = step
	}
	return steps
}

func TestAssistantStreamGivesUpAfterFiveReconnects(t *testing.T) {
	for _, tt := range []struct {
		name string
		step connectionStep
		is   func(error) bool
	}{
		{"refused", connectionStep{refuse: errors.New("connection refused")}, isNetworkError},
		{"empty", connectionStep{}, isNetworkError},
		{"cut", connectionStep{failure: io.ErrUnexpectedEOF}, isNetworkError},
		{"missing number", connectionStep{body: deltaLine(5, "e")}, isNetworkError},
		{"busy", connectionStep{status: http.StatusBadGateway}, IsAPIError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stream := newScriptedStream(t, context.Background(), 0, repeatStep(tt.step, 6)...)
			assertEqual(t, stream.collect(t), "")
			if !tt.is(stream.Err()) {
				t.Fatalf("unexpected error %T: %v", stream.Err(), stream.Err())
			}
			assertEqual(t, len(stream.after), 6)
			want := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
			if !reflect.DeepEqual(stream.delays, want) {
				t.Fatalf("delays = %v, want %v", stream.delays, want)
			}
			assertEqual(t, stream.Next(), false)
		})
	}
}

func isNetworkError(err error) bool {
	var networkErr *NetworkError
	return errors.As(err, &networkErr)
}

func TestAssistantStreamCountsFailuresFromTheLastReceivedLine(t *testing.T) {
	lost := connectionStep{refuse: errors.New("connection refused")}
	steps := append(repeatStep(lost, 5), connectionStep{body: heartbeatLine(0), failure: io.ErrUnexpectedEOF})
	steps = append(steps, repeatStep(lost, 4)...)
	steps = append(steps, connectionStep{body: finishedLine(1)})
	stream := newScriptedStream(t, context.Background(), 0, steps...)
	assertEqual(t, stream.collect(t), "run.finished")
	if stream.Err() != nil {
		t.Fatal(stream.Err())
	}
}

func TestAssistantStreamRefusals(t *testing.T) {
	header := http.Header{"Content-Type": {"application/problem+json"}, "Retry-After": {"7"}}
	final := `{"title":"Paused","status":503,"details":{"retryable":false}}`
	for _, tt := range []struct {
		status      int
		body        string
		isReconnect bool
	}{
		{429, "", true}, {502, "", true}, {503, "", true}, {504, "", true},
		{503, final, false}, {429, final, false},
		{400, "", false}, {401, "", false}, {403, "", false}, {404, "", false}, {409, "", false}, {500, "", false},
	} {
		t.Run(fmt.Sprint(tt.status, tt.body), func(t *testing.T) {
			steps := []connectionStep{{status: tt.status, body: tt.body, header: header}}
			if tt.isReconnect {
				steps = append(steps, connectionStep{body: finishedLine(1)})
				newScriptedStream(t, context.Background(), 0, steps...).expect(t, "run.finished", "0 0", 7*time.Second)
				return
			}
			stream := newScriptedStream(t, context.Background(), 0, steps...)
			assertEqual(t, stream.collect(t), "")
			var apiErr *APIError
			if !errors.As(stream.Err(), &apiErr) {
				t.Fatalf("expected an API error, got %v", stream.Err())
			}
			assertEqual(t, apiErr.StatusCode, tt.status)
		})
	}
}

func TestAssistantStreamReplacesASilentConnection(t *testing.T) {
	stream := newScriptedStream(t, context.Background(), 0,
		connectionStep{body: deltaLine(1, "a"), hang: true},
		connectionStep{stall: true},
		connectionStep{status: http.StatusServiceUnavailable, hang: true},
		connectionStep{body: finishedLine(2)},
	)
	stream.silence = 20 * time.Millisecond
	stream.expect(t, "a run.finished", "0 1 1 1", 500*time.Millisecond, time.Second, 2*time.Second)
	// Only an attempt after silence may take its connection away from other calls.
	assertEqual(t, fmt.Sprint(stream.alone), "[false true true true]")
}

func TestAssistantStreamReportsLastingSilence(t *testing.T) {
	stream := newScriptedStream(t, context.Background(), 0, repeatStep(connectionStep{hang: true}, 6)...)
	stream.silence = time.Millisecond
	assertEqual(t, stream.collect(t), "")
	var timeoutErr *TimeoutError
	if !errors.As(stream.Err(), &timeoutErr) {
		t.Fatalf("expected a timeout error, got %v", stream.Err())
	}
}

func TestAssistantStreamDoesNotCountASlowCallerAsSilence(t *testing.T) {
	stream := newScriptedStream(t, context.Background(), 0, connectionStep{body: deltaLine(1, "a") + finishedLine(2), chunk: len(deltaLine(1, "a"))})
	stream.silence = 20 * time.Millisecond
	assertEqual(t, stream.Next(), true)
	time.Sleep(60 * time.Millisecond)
	stream.expect(t, "run.finished", "0")
}

func TestAssistantStreamStopsWhileWaiting(t *testing.T) {
	refused := connectionStep{refuse: errors.New("connection refused")}
	for _, tt := range []struct {
		name  string
		step  connectionStep
		close bool
	}{
		{"cancel during a read", connectionStep{hang: true}, false},
		{"cancel during a backoff", refused, false},
		{"close during a read", connectionStep{hang: true}, true},
		{"close during a backoff", refused, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stream := newScriptedStream(t, ctx, 0, tt.step)
			stream.wait = func(ctx context.Context, _ time.Duration) error {
				stream.hung <- struct{}{}
				return waitForRetry(ctx, time.Hour)
			}
			var stopped sync.WaitGroup
			stopped.Add(1)
			go func() {
				defer stopped.Done()
				<-stream.hung
				if tt.close {
					stream.Close()
				} else {
					cancel()
				}
			}()
			assertEqual(t, stream.Next(), false)
			stopped.Wait()
			if tt.close && stream.Err() != nil {
				t.Fatalf("closing reported %v", stream.Err())
			}
			if !tt.close && !errors.Is(stream.Err(), context.Canceled) {
				t.Fatalf("expected a cancellation, got %v", stream.Err())
			}
			assertEqual(t, len(stream.after), 1)
			assertEqual(t, stream.closed.Load() >= stream.opened, true)
			assertEqual(t, stream.Next(), false)
		})
	}
}

func TestAssistantStreamClose(t *testing.T) {
	unused := newScriptedStream(t, context.Background(), 0)
	unused.Close()
	assertEqual(t, unused.Next(), false)
	assertEqual(t, unused.Err() == nil, true)

	stream := newScriptedStream(t, context.Background(), 0, connectionStep{body: deltaLine(1, "a") + deltaLine(2, "b"), hang: true})
	assertEqual(t, stream.Next(), true)
	stream.Close()
	stream.Close()
	assertEqual(t, stream.closed.Load(), int32(1))
	assertEqual(t, stream.Next(), false)
	assertEqual(t, stream.Err() == nil, true)
	assertEqual(t, stream.LastSeq(), 1)
}

func TestAssistantStreamOverHTTP(t *testing.T) {
	released := make(chan struct{}, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { released <- struct{}{} }()
		io.WriteString(w, deltaLine(1, "a"))
		w.(http.Flusher).Flush()
		if r.Header.Get("X-Finish") != "" {
			// Longer than the client timeout below.
			time.Sleep(150 * time.Millisecond)
			io.WriteString(w, finishedLine(2))
			return
		}
		<-r.Context().Done()
	}))
	defer server.Close()
	transport := &http.Transport{}
	client, err := NewClient(WithAccessToken(assistantToken), WithBaseURL(server.URL), WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond, Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}
	before := runtime.NumGoroutine()

	finished := client.StreamAssistantRunEvents(context.Background(), additionsProject, "run-1", 0, WithRequestHeader("X-Finish", "yes"))
	for finished.Next() {
	}
	assertEqual(t, finished.LastSeq(), 2)
	if finished.Err() != nil {
		t.Fatal(finished.Err())
	}
	<-released

	left := client.StreamAssistantRunEvents(context.Background(), additionsProject, "run-1", 0)
	assertEqual(t, left.Next(), true)
	time.AfterFunc(20*time.Millisecond, func() { left.Close() })
	assertEqual(t, left.Next(), false)
	if left.Err() != nil {
		t.Fatal(left.Err())
	}
	<-released

	ctx, cancel := context.WithCancel(context.Background())
	cancelled := client.StreamAssistantRunEvents(ctx, additionsProject, "run-1", 0)
	assertEqual(t, cancelled.Next(), true)
	cancel()
	<-released
	assertEqual(t, cancelled.Next(), false)
	if !errors.Is(cancelled.Err(), context.Canceled) {
		t.Fatalf("expected a cancellation, got %v", cancelled.Err())
	}

	transport.CloseIdleConnections()
	for deadline := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines = %d, want at most %d", runtime.NumGoroutine(), before)
		}
	}
}

// Over HTTP/2 a cancelled request leaves its connection open, and every later request would wait
// on the same dead connection.
func TestAssistantStreamLeavesASilentHTTP2Connection(t *testing.T) {
	for _, tt := range []struct {
		name       string
		isShared   bool
		reconnects int
	}{
		{"alone", false, 1},
		// The connection cannot be closed under the other call. The first new attempt marks it.
		{"with another call", true, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var silent atomic.Value
			release, held := make(chan struct{}), make(chan struct{}, 10)
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assertEqual(t, r.ProtoMajor, 2)
				if silent.CompareAndSwap(nil, r.RemoteAddr) {
					io.WriteString(w, deltaLine(1, "a"))
					w.(http.Flusher).Flush()
				}
				if silent.Load() == r.RemoteAddr {
					held <- struct{}{}
					<-release
					return
				}
				io.WriteString(w, finishedLine(2))
			}))
			server.EnableHTTP2 = true
			server.StartTLS()
			defer server.Close()
			defer close(release)
			client, err := NewClient(WithAccessToken(assistantToken), WithBaseURL(server.URL), WithHTTPClient(server.Client()))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stream := client.StreamAssistantRunEvents(ctx, additionsProject, "run-1", 0)
			defer stream.Close()
			stream.silence = 200 * time.Millisecond
			reconnects := 0
			stream.wait = func(ctx context.Context, _ time.Duration) error {
				reconnects++
				return waitForRetry(ctx, 50*time.Millisecond)
			}
			assertEqual(t, stream.Next(), true)
			<-held
			if tt.isShared {
				go client.GetAssistantConfig(ctx, additionsProject)
				<-held
			}
			for stream.Next() {
			}
			if stream.Err() != nil {
				t.Fatal(stream.Err())
			}
			assertEqual(t, stream.LastSeq(), 2)
			assertEqual(t, reconnects, tt.reconnects)
		})
	}
}

// Not every response body can be closed during a read, such as a gzip body over HTTP/2 in Go 1.22.
func TestAssistantStreamClosesTheBodyAfterItsRead(t *testing.T) {
	var reading, overlapped atomic.Bool
	started := make(chan struct{})
	client, err := NewClient(WithAccessToken(assistantToken), WithBaseURL("https://api.example.com/api/v1"), WithHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			body := &guardedBody{
				read: func() {
					reading.Store(true)
					close(started)
					<-r.Context().Done()
					time.Sleep(20 * time.Millisecond)
					reading.Store(false)
				},
				close: func() {
					if reading.Load() {
						overlapped.Store(true)
					}
				},
			}
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: r, Body: body}, nil
		}),
	}))
	if err != nil {
		t.Fatal(err)
	}
	stream := client.StreamAssistantRunEvents(context.Background(), additionsProject, "run-1", 0)
	go func() {
		<-started
		stream.Close()
	}()
	assertEqual(t, stream.Next(), false)
	assertEqual(t, stream.Err() == nil, true)
	assertEqual(t, overlapped.Load(), false)
}

type guardedBody struct{ read, close func() }

func (b *guardedBody) Read([]byte) (int, error) {
	b.read()
	return 0, context.Canceled
}

func (b *guardedBody) Close() error {
	b.close()
	return nil
}
