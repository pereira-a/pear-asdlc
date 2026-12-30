package pi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/activity"
)

// activityEvent is the part of one pi event that the activity reader uses.
type activityEvent struct {
	Type                  string           `json:"type"`
	Message               *activityMessage `json:"message"`
	AssistantMessageEvent *activityUpdate  `json:"assistantMessageEvent"`
	ToolCallID            string           `json:"toolCallId"`
	ToolName              string           `json:"toolName"`
	Args                  json.RawMessage  `json:"args"`
	IsError               bool             `json:"isError"`
	Attempt               int              `json:"attempt"`
	MaxAttempts           int              `json:"maxAttempts"`
	DelayMs               float64          `json:"delayMs"`
	ErrorMessage          string           `json:"errorMessage"`
	Reason                string           `json:"reason"`
}

// activityMessage is the message of a message event.
type activityMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

// activityUpdate is the nested event of a message_update record.
type activityUpdate struct {
	Type         string `json:"type"`
	ContentIndex int    `json:"contentIndex"`
	Delta        string `json:"delta"`
	Content      string `json:"content"`
}

// roleAssistant is the message role that carries assistant text.
const roleAssistant = "assistant"

// activityReader maps pi events to activities that do not name pi.
type activityReader struct {
	dir           string
	report        func(activity.Activity)
	messageNumber int
	texts         map[int]string
	tools         map[string]activity.Activity
}

// newActivityReader returns a reader that reports to report
// and removes the prefix dir from tool paths.
func newActivityReader(dir string, report func(activity.Activity)) *activityReader {
	return &activityReader{
		dir:    dir,
		report: report,
		texts:  map[int]string{},
		tools:  map[string]activity.Activity{},
	}
}

// nextMessage starts a new message number and clears the text buffers.
func (r *activityReader) nextMessage() {
	r.messageNumber++
	r.texts = map[int]string{}
}

// messageID returns the activity ID of one text block of the current message.
func (r *activityReader) messageID(contentIndex int) string {
	return fmt.Sprintf("message-%d-%d", r.messageNumber, contentIndex)
}

// read reads one record of the stream. It ignores a record that does not decode.
func (r *activityReader) read(line []byte) {
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}
	var ev activityEvent
	if err := json.Unmarshal(line, &ev); err != nil {
		return
	}
	switch ev.Type {
	case "message_start":
		if ev.Message != nil && ev.Message.Role == roleAssistant {
			r.nextMessage()
		}
	case "message_update":
		r.readMessageUpdate(ev.AssistantMessageEvent)
	case "message_end":
		r.readMessageEnd(ev.Message)
	case "tool_execution_start":
		r.readToolStart(&ev)
	case "tool_execution_end":
		r.readToolEnd(&ev)
	case "auto_retry_start", "summarization_retry_scheduled":
		r.report(activity.Activity{
			Kind:        activity.KindRetry,
			Text:        ev.ErrorMessage,
			Attempt:     ev.Attempt,
			MaxAttempts: ev.MaxAttempts,
			Delay:       time.Duration(ev.DelayMs * float64(time.Millisecond)),
		})
	case "compaction_start":
		r.report(activity.Activity{Kind: activity.KindCompaction, Text: ev.Reason})
	}
}

// readMessageUpdate reads one streaming update of an assistant message.
func (r *activityReader) readMessageUpdate(update *activityUpdate) {
	if update == nil {
		return
	}
	if r.messageNumber == 0 {
		r.messageNumber = 1
	}
	switch update.Type {
	case "text_delta":
		r.texts[update.ContentIndex] += update.Delta
		r.report(activity.Activity{
			Kind: activity.KindMessage,
			ID:   r.messageID(update.ContentIndex),
			Text: r.texts[update.ContentIndex],
		})
	case "text_end":
		r.texts[update.ContentIndex] = update.Content
		r.report(activity.Activity{
			Kind: activity.KindMessage,
			ID:   r.messageID(update.ContentIndex),
			Text: update.Content,
		})
	}
}

// readMessageEnd reads one completed message.
func (r *activityReader) readMessageEnd(message *activityMessage) {
	if message == nil || message.Role != roleAssistant {
		return
	}
	if r.messageNumber == 0 {
		r.messageNumber = 1
	}
	var blocks []contentBlock
	if len(message.Content) > 0 && json.Unmarshal(message.Content, &blocks) == nil {
		for i, block := range blocks {
			if block.Type == "text" && block.Text != "" {
				r.report(activity.Activity{
					Kind: activity.KindMessage,
					ID:   r.messageID(i),
					Text: block.Text,
				})
			}
		}
	}
	r.nextMessage()
}

// readToolStart reads the start of a tool call.
func (r *activityReader) readToolStart(ev *activityEvent) {
	a := activity.Activity{
		Kind:   activity.KindTool,
		ID:     ev.ToolCallID,
		Tool:   ev.ToolName,
		Target: toolTarget(r.dir, ev.Args),
	}
	if ev.ToolCallID != "" {
		r.tools[ev.ToolCallID] = a
	}
	r.report(a)
}

// readToolEnd reads the end of a tool call. Only a failed call is an activity.
func (r *activityReader) readToolEnd(ev *activityEvent) {
	a, ok := r.tools[ev.ToolCallID]
	delete(r.tools, ev.ToolCallID)
	if !ev.IsError {
		return
	}
	if !ok {
		a = activity.Activity{Kind: activity.KindTool, ID: ev.ToolCallID, Tool: ev.ToolName}
	}
	a.Failed = true
	r.report(a)
}

// toolTarget returns the target of a tool call: the string arguments in a
// fixed order, or the compact JSON of all arguments.
func toolTarget(dir string, raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var args map[string]any
	if err := json.Unmarshal(raw, &args); err != nil {
		return compactJSON(raw)
	}
	keys := []string{"command", "pattern", "path", "url", "query"}
	var parts []string
	for _, key := range keys {
		value, ok := args[key].(string)
		if !ok {
			continue
		}
		if key == "path" && dir != "" {
			prefix := dir + string(filepath.Separator)
			if rest, cut := strings.CutPrefix(value, prefix); cut {
				value = rest
			}
		}
		parts = append(parts, value)
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	return compactJSON(raw)
}

// compactJSON returns raw without spaces between tokens.
func compactJSON(raw json.RawMessage) string {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return strings.TrimSpace(string(raw))
	}
	return buf.String()
}
