package service

import (
	"encoding/binary"
	"hash/crc32"
	"testing"
)

// buildEventStreamMessage constructs a valid AWS Event Stream binary message with correct CRC32 checksums.
func buildEventStreamMessage(t *testing.T, payload []byte) []byte {
	t.Helper()
	headersLen := 0
	totalLen := 12 + headersLen + len(payload) + 4
	buf := make([]byte, totalLen)
	binary.BigEndian.PutUint32(buf[0:4], uint32(totalLen))
	binary.BigEndian.PutUint32(buf[4:8], uint32(headersLen))
	// Prelude CRC covers first 8 bytes.
	preludeCRC := crc32.Checksum(buf[0:8], eventStreamCRCTable)
	binary.BigEndian.PutUint32(buf[8:12], preludeCRC)
	// Copy payload after prelude.
	copy(buf[12:], payload)
	// Message CRC covers everything except last 4 bytes.
	msgCRC := crc32.Checksum(buf[0:totalLen-4], eventStreamCRCTable)
	binary.BigEndian.PutUint32(buf[totalLen-4:], msgCRC)
	return buf
}

func TestKiroStreamParserContentAndUsage(t *testing.T) {
	p := &kiroStreamParser{}

	msg1 := buildEventStreamMessage(t, []byte(`{"content":"hello"}`))
	msg2 := buildEventStreamMessage(t, []byte(`{"content":" world"}`))
	msg3 := buildEventStreamMessage(t, []byte(`{"usage":{"inputTokens":10,"outputTokens":5}}`))

	data := append(append(msg1, msg2...), msg3...)
	events := p.feed(data)

	var content string
	var inputTokens, outputTokens int
	for _, ev := range events {
		switch ev.evType {
		case "content":
			content += ev.text
		case "usage":
			inputTokens = ev.inputTokens
			outputTokens = ev.outputTokens
		}
	}

	if content != "hello world" {
		t.Fatalf("expected content %q, got %q", "hello world", content)
	}
	if inputTokens != 10 || outputTokens != 5 {
		t.Fatalf("expected usage 10/5, got %d/%d", inputTokens, outputTokens)
	}
}

func TestKiroStreamParserDedup(t *testing.T) {
	p := &kiroStreamParser{}

	msg1 := buildEventStreamMessage(t, []byte(`{"content":"same"}`))
	msg2 := buildEventStreamMessage(t, []byte(`{"content":"same"}`))

	data := append(msg1, msg2...)
	events := p.feed(data)

	var count int
	for _, ev := range events {
		if ev.evType == "content" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected 1 content event after dedup, got %d", count)
	}
}

func TestKiroStreamParserSplitAcrossChunks(t *testing.T) {
	p := &kiroStreamParser{}

	msg := buildEventStreamMessage(t, []byte(`{"content":"split"}`))

	var events []kiroStreamEvent
	for i := 0; i < len(msg); i++ {
		events = append(events, p.feed(msg[i:i+1])...)
	}

	var content string
	for _, ev := range events {
		if ev.evType == "content" {
			content += ev.text
		}
	}
	if content != "split" {
		t.Fatalf("expected content %q, got %q", "split", content)
	}
}

func TestKiroStreamParserToolCalls(t *testing.T) {
	p := &kiroStreamParser{}

	msg1 := buildEventStreamMessage(t, []byte(`{"name":"get_weather","toolUseId":"toolu_1"}`))
	msg2 := buildEventStreamMessage(t, []byte(`{"input":"{\"city\":\"London\"}"}`))
	msg3 := buildEventStreamMessage(t, []byte(`{"stop":true}`))

	data := append(append(msg1, msg2...), msg3...)
	events := p.feed(data)

	var toolStart, toolInput, toolStop bool
	for _, ev := range events {
		switch ev.evType {
		case "tool_start":
			toolStart = ev.toolName == "get_weather" && ev.toolUseID == "toolu_1"
		case "tool_input":
			toolInput = ev.text == `{"city":"London"}`
		case "tool_stop":
			toolStop = true
		}
	}

	if !toolStart || !toolInput || !toolStop {
		t.Fatalf("tool events missing: start=%v input=%v stop=%v", toolStart, toolInput, toolStop)
	}
}
