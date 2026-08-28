package kiro

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func TestParseNonStreamingResponse_EventStream(t *testing.T) {
	body := append(kiroTestEventStreamFrame("assistantResponseEvent", []byte(`{"content":"hi","modelId":"claude-opus-4.6"}`)),
		kiroTestEventStreamFrame("assistantResponseEvent", []byte(`{"content":" there","modelId":"claude-opus-4.6"}`))...)

	resp := ParseNonStreamingResponse(body)
	if resp.Content != "hi there" {
		t.Fatalf("content = %q, want %q", resp.Content, "hi there")
	}
}

func TestParseEventStreamBytes_TextFallback(t *testing.T) {
	events := ParseEventStreamBytes([]byte(`noise {"content":"hello","modelId":"claude-opus-4.6"}`))
	if len(events) != 1 {
		t.Fatalf("events len = %d, want 1", len(events))
	}
	if events[0].Content != "hello" {
		t.Fatalf("content = %q, want hello", events[0].Content)
	}
}

func TestEventStreamDecoder_ToolAndUsageEvents(t *testing.T) {
	body := append(kiroTestEventStreamFrame("toolUseEvent", []byte(`{"name":"Read","toolUseId":"toolu_1"}`)),
		kiroTestEventStreamFrame("toolUseEvent", []byte(`{"input":"{\"file_path\":\"README.md\"}"}`))...)
	body = append(body, kiroTestEventStreamFrame("toolUseEvent", []byte(`{"stop":true}`))...)
	body = append(body, kiroTestEventStreamFrame("usageEvent", []byte(`{"usage":{"inputTokens":12,"outputTokens":7}}`))...)

	decoder := NewEventStreamDecoder(bytes.NewReader(body))
	wants := []struct {
		eventType string
		check     func(StreamEvent) bool
	}{
		{"toolUse", func(event StreamEvent) bool {
			return event.ToolUse != nil && event.ToolUse.ToolUseID == "toolu_1" && event.ToolUse.Name == "Read"
		}},
		{"toolUseInput", func(event StreamEvent) bool { return event.Input == `{"file_path":"README.md"}` }},
		{"toolUseStop", func(event StreamEvent) bool { return event.Stop }},
		{"usage", func(event StreamEvent) bool { return event.Usage.InputTokens == 12 && event.Usage.OutputTokens == 7 }},
	}
	for _, want := range wants {
		event, err := decoder.Decode()
		if err != nil {
			t.Fatalf("decode %s: %v", want.eventType, err)
		}
		if event.Type != want.eventType || !want.check(event) {
			t.Fatalf("event = %#v, want type %s", event, want.eventType)
		}
	}
}

func kiroTestEventStreamFrame(eventType string, payload []byte) []byte {
	var headers bytes.Buffer
	writeKiroTestHeader(&headers, ":event-type", eventType)
	writeKiroTestHeader(&headers, ":content-type", "application/json")
	writeKiroTestHeader(&headers, ":message-type", "event")

	headersBytes := headers.Bytes()
	totalLen := uint32(12 + len(headersBytes) + len(payload) + 4)
	headersLen := uint32(len(headersBytes))

	var prelude bytes.Buffer
	_ = binary.Write(&prelude, binary.BigEndian, totalLen)
	_ = binary.Write(&prelude, binary.BigEndian, headersLen)
	preludeBytes := prelude.Bytes()
	preludeCRC := crc32.Checksum(preludeBytes, crc32.MakeTable(crc32.IEEE))

	var frame bytes.Buffer
	_, _ = frame.Write(preludeBytes)
	_ = binary.Write(&frame, binary.BigEndian, preludeCRC)
	_, _ = frame.Write(headersBytes)
	_, _ = frame.Write(payload)
	messageCRC := crc32.Checksum(frame.Bytes(), crc32.MakeTable(crc32.IEEE))
	_ = binary.Write(&frame, binary.BigEndian, messageCRC)
	return frame.Bytes()
}

func writeKiroTestHeader(buf *bytes.Buffer, name, value string) {
	_ = buf.WriteByte(byte(len(name)))
	_, _ = buf.WriteString(name)
	_ = buf.WriteByte(7)
	_ = binary.Write(buf, binary.BigEndian, uint16(len(value)))
	_, _ = buf.WriteString(value)
}
