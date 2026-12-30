package pi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// event is one record of the pi JSON event stream.
type event struct {
	Type    string        `json:"type"`
	ID      string        `json:"id"`
	Aborted bool          `json:"aborted"`
	Message *eventMessage `json:"message"`
}

// eventMessage is the message of a message_end record.
type eventMessage struct {
	Role         string         `json:"role"`
	Content      []contentBlock `json:"content"`
	StopReason   string         `json:"stopReason"`
	ErrorMessage string         `json:"errorMessage"`
}

// contentBlock is one block of the content of a message.
type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// streamWriter writes the event stream to a log and reads the events and the activity.
// It splits records only on LF and ignores a line that is not a JSON event.
type streamWriter struct {
	log          io.Writer
	reader       *activityReader
	buf          []byte
	sessionID    string
	settled      bool
	aborted      bool
	hasAssistant bool
	stopReason   string
	errorMessage string
	text         string
}

// newStreamWriter returns a writer that copies the stream to log, when log is not nil,
// and reports activity to reader, when reader is not nil.
func newStreamWriter(log io.Writer, reader *activityReader) *streamWriter {
	return &streamWriter{log: log, reader: reader}
}

// Write writes p to the log and reads the complete records in p. A pipe can
// deliver half a record, so it keeps the rest in a buffer.
func (w *streamWriter) Write(p []byte) (int, error) {
	if w.log != nil {
		if _, err := w.log.Write(p); err != nil {
			return 0, err
		}
	}
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		line := bytes.TrimSuffix(w.buf[:i], []byte("\r"))
		w.buf = w.buf[i+1:]
		w.readRecord(line)
		if w.reader != nil {
			w.reader.read(line)
		}
	}
	return len(p), nil
}

// readRecord reads one record of the stream.
func (w *streamWriter) readRecord(line []byte) {
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}
	var ev event
	if err := json.Unmarshal(line, &ev); err != nil {
		return
	}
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
		w.text = messageText(ev.Message.Content)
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
