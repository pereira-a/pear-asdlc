package pi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// streamEvent is one record of the pi JSON event stream. It holds the fields
// of the log state and of the activity reader, so that each line is decoded
// once for both.
type streamEvent struct {
	Type                  string          `json:"type"`
	ID                    string          `json:"id"`
	Aborted               bool            `json:"aborted"`
	Message               *streamMessage  `json:"message"`
	AssistantMessageEvent *activityUpdate `json:"assistantMessageEvent"`
	ToolCallID            string          `json:"toolCallId"`
	ToolName              string          `json:"toolName"`
	Args                  json.RawMessage `json:"args"`
	IsError               bool            `json:"isError"`
	Attempt               int             `json:"attempt"`
	MaxAttempts           int             `json:"maxAttempts"`
	DelayMs               float64         `json:"delayMs"`
	ErrorMessage          string          `json:"errorMessage"`
	Reason                string          `json:"reason"`
}

// streamMessage is the message of a message record.
type streamMessage struct {
	Role         string          `json:"role"`
	Content      json.RawMessage `json:"content"`
	StopReason   string          `json:"stopReason"`
	ErrorMessage string          `json:"errorMessage"`
}

// contentBlock is one block of the content of a message.
type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// decodeBlocks decodes the content of a message into its blocks.
func decodeBlocks(raw json.RawMessage) []contentBlock {
	if len(raw) == 0 {
		return nil
	}
	var blocks []contentBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	return blocks
}

// streamWriter writes the event stream to a log, keeps the live tool output
// and reads the events and the activity. It writes complete lines and holds a
// partial line until its LF arrives.
type streamWriter struct {
	log          io.Writer
	reader       *activityReader
	live         *liveWriter
	buf          []byte
	logErr       error
	sessionID    string
	settled      bool
	aborted      bool
	hasAssistant bool
	stopReason   string
	errorMessage string
	text         string
}

// newStreamWriter returns a writer that copies the stream to log, when log is
// not nil, reports activity to reader, when reader is not nil, and keeps the
// latest running tool output in live, when live is not nil.
func newStreamWriter(log io.Writer, reader *activityReader, live *liveWriter) *streamWriter {
	return &streamWriter{log: log, reader: reader, live: live}
}

// Write buffers p and handles each complete line. A write error to the log
// stops the process that writes the stream, as before the log was buffered.
func (w *streamWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		at := bytes.IndexByte(w.buf, '\n')
		if at < 0 {
			break
		}
		raw := bytes.Clone(w.buf[:at+1])
		line := w.buf[:at]
		w.buf = w.buf[at+1:]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if err := w.handleLine(raw, line); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// handleLine handles one complete line, with its line end in raw.
func (w *streamWriter) handleLine(raw, line []byte) error {
	if len(bytes.TrimSpace(line)) == 0 {
		return w.writeLog(raw)
	}
	var ev streamEvent
	if err := json.Unmarshal(line, &ev); err != nil {
		return w.writeLog(raw)
	}
	if ev.Type == "tool_execution_update" {
		if w.live != nil {
			w.live.update(ev.ToolCallID, raw)
		}
		return nil
	}
	if ev.Type == eventToolEnd && w.live != nil {
		w.live.toolEnd(ev.ToolCallID)
	}
	if needsPearTime(ev.Type) {
		if err := w.writeLog(pearTimeLine()); err != nil {
			return err
		}
	}
	if err := w.writeLog(raw); err != nil {
		return err
	}
	w.readEvent(&ev)
	if w.reader != nil {
		w.reader.readEvent(&ev)
	}
	return nil
}

// eventToolEnd is the pi event that ends a tool call.
const eventToolEnd = "tool_execution_end"

// needsPearTime reports whether pear puts its time line before the event.
func needsPearTime(kind string) bool {
	switch kind {
	case "tool_execution_start", eventToolEnd,
		"auto_retry_start", "auto_retry_end",
		"compaction_start", "compaction_end":
		return true
	default:
		return false
	}
}

// pearTimeLine returns the time line that pear writes before an event that
// has no time of its own.
func pearTimeLine() []byte {
	at := time.Now().UTC().Format(time.RFC3339Nano)
	return fmt.Appendf(nil, "{\"type\":\"pear_time\",\"at\":%q}\n", at)
}

// writeLog writes data to the log and returns its error.
func (w *streamWriter) writeLog(data []byte) error {
	if w.log == nil {
		return nil
	}
	_, err := w.log.Write(data)
	if err != nil && w.logErr == nil {
		w.logErr = err
	}
	return err
}

// Close writes the last partial line as it came, stops the live writer and
// removes the live file before any other write can happen.
func (w *streamWriter) Close() {
	if len(w.buf) > 0 {
		rest := bytes.Clone(w.buf)
		w.buf = nil
		_ = w.writeLog(rest)
	}
	if w.live != nil {
		_ = w.live.close()
	}
}

// logError returns the first error from writing the log.
func (w *streamWriter) logError() error { return w.logErr }

// saveError returns the first error from writing a file other than the log.
func (w *streamWriter) saveError() error {
	if w.live == nil {
		return nil
	}
	return w.live.errValue()
}

// readEvent reads one record for the session state.
func (w *streamWriter) readEvent(ev *streamEvent) {
	switch ev.Type {
	case "session":
		w.sessionID = ev.ID
	case "agent_start":
		w.settled = false
		w.aborted = false
	case "agent_settled":
		w.settled = true
		w.aborted = ev.Aborted
	case "message_end":
		if ev.Message == nil || ev.Message.Role != roleAssistant {
			return
		}
		w.hasAssistant = true
		w.stopReason = ev.Message.StopReason
		w.errorMessage = ev.Message.ErrorMessage
		w.text = messageText(decodeBlocks(ev.Message.Content))
	}
}

// messageText returns the text of the text blocks of a message.
func messageText(blocks []contentBlock) string {
	var b strings.Builder
	for _, block := range blocks {
		if block.Type == "text" {
			b.WriteString(block.Text)
		}
	}
	return b.String()
}

// result returns the text of the last assistant message, together with any
// error. It fails when the stream did not settle with a stop.
func (w *streamWriter) result(stderr string) (string, error) {
	if !w.settled {
		return w.text, errors.New("pi: the event stream has no agent_settled event")
	}
	if w.aborted {
		return w.text, errors.New("pi: agent_settled has aborted: true")
	}
	if !w.hasAssistant {
		return w.text, errors.New("pi: the event stream has no assistant message")
	}
	if w.stopReason != "stop" {
		msg := fmt.Sprintf("pi: the assistant message has stopReason %q", w.stopReason)
		if w.errorMessage != "" {
			msg += ": " + w.errorMessage
		}
		if s := strings.TrimSpace(stderr); s != "" {
			msg += "; stderr: " + s
		}
		return w.text, errors.New(msg)
	}
	return w.text, nil
}
