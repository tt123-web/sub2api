package service

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// kiroStreamResult holds parsed usage and timing from a Kiro stream.
type kiroStreamResult struct {
	usage            *ClaudeUsage
	firstTokenMs     *int
	clientDisconnect bool
}

// streamKiroToAnthropic reads Kiro's AWS Event Stream response and writes
// Anthropic SSE format to the gin response writer.

func streamKiroToAnthropic(
	c *gin.Context,
	resp *http.Response,
	requestedModel string,
	startTime time.Time,
) *kiroStreamResult {
	usage := &ClaudeUsage{}
	result := &kiroStreamResult{usage: usage}

	msgID := "msg_" + uuid.New().String()[:24]

	sendAnthropicSSE(c, "message_start", map[string]interface{}{
		"type": "message_start",
		"message": map[string]interface{}{
			"id":            msgID,
			"type":          "message",
			"role":          "assistant",
			"content":       []interface{}{},
			"model":         requestedModel,
			"stop_reason":   nil,
			"stop_sequence": nil,
			"usage": map[string]interface{}{
				"input_tokens":  0,
				"output_tokens": 1,
			},
		},
	})
	// Defer content_block_start until we know the first event type.
	// Previously we always sent a text block at index 0, which broke
	// tool-only responses (Claude Code would see an empty text block
	// and never receive the tool_use).
	sendAnthropicSSEPing(c)
	flushGin(c)

	parser := &kiroStreamParser{}

	reader := bufio.NewReaderSize(resp.Body, 64*1024)
	var firstTokenSent bool

	type toolState struct {
		index    int
		name     string
		inputBuf strings.Builder
	}
	toolMap := map[string]*toolState{}
	contentBlockIndex := 0
	textBlockOpen := false
	textBlockIndex := -1
	var stopReason string

	flusher, hasFlusher := c.Writer.(http.Flusher)

	// openTextBlock lazily opens a text content block when the first text
	// delta arrives.  Callers must check textBlockOpen first.
	openTextBlock := func() {
		if textBlockOpen {
			return
		}
		textBlockIndex = contentBlockIndex
		contentBlockIndex++
		textBlockOpen = true
		sendAnthropicSSE(c, "content_block_start", map[string]interface{}{
			"type":  "content_block_start",
			"index": textBlockIndex,
			"content_block": map[string]interface{}{
				"type": "text",
				"text": "",
			},
		})
	}

	// closeTextBlock sends content_block_stop for the text block if it is open.
	closeTextBlock := func() {
		if !textBlockOpen {
			return
		}
		sendAnthropicSSE(c, "content_block_stop", map[string]interface{}{
			"type":  "content_block_stop",
			"index": textBlockIndex,
		})
		textBlockOpen = false
	}

	for {
		chunk, err := readKiroChunk(reader)
		if err != nil {
			if err == io.EOF {
				break
			}
			if c.Request.Context().Err() != nil {
				result.clientDisconnect = true
				break
			}
			logger.LegacyPrintf("service.kiro_gateway", "stream read error: %v", err)
			break
		}
		if len(chunk) == 0 {
			continue
		}

		events := parser.feed(chunk)
		for _, ev := range events {
			switch ev.evType {
			case "content":
				if ev.text == "" {
					continue
				}
				openTextBlock()
				if !firstTokenSent {
					ms := int(time.Since(startTime).Milliseconds())
					result.firstTokenMs = &ms
					firstTokenSent = true
				}
				sendAnthropicSSE(c, "content_block_delta", map[string]interface{}{
					"type":  "content_block_delta",
					"index": textBlockIndex,
					"delta": map[string]interface{}{
						"type": "text_delta",
						"text": ev.text,
					},
				})
				if hasFlusher {
					flusher.Flush()
				}

			case "tool_start":
				// Close any open text block before starting a tool_use block.
				closeTextBlock()
				if !firstTokenSent {
					ms := int(time.Since(startTime).Milliseconds())
					result.firstTokenMs = &ms
					firstTokenSent = true
				}
				ts := &toolState{
					index: contentBlockIndex,
					name:  ev.toolName,
				}
				contentBlockIndex++
				toolMap[ev.toolUseID] = ts
				sendAnthropicSSE(c, "content_block_start", map[string]interface{}{
					"type":  "content_block_start",
					"index": ts.index,
					"content_block": map[string]interface{}{
						"type":  "tool_use",
						"id":    ev.toolUseID,
						"name":  ev.toolName,
						"input": map[string]interface{}{},
					},
				})
				if hasFlusher {
					flusher.Flush()
				}
				// Emit initial input delta if the tool_start carried one.
				if ev.text != "" {
					ts.inputBuf.WriteString(ev.text)
					sendAnthropicSSE(c, "content_block_delta", map[string]interface{}{
						"type":  "content_block_delta",
						"index": ts.index,
						"delta": map[string]interface{}{
							"type":         "input_json_delta",
							"partial_json": ev.text,
						},
					})
					if hasFlusher {
						flusher.Flush()
					}
				}

			case "tool_input":
				ts, ok := toolMap[ev.toolUseID]
				if !ok {
					continue
				}
				ts.inputBuf.WriteString(ev.text)
				sendAnthropicSSE(c, "content_block_delta", map[string]interface{}{
					"type":  "content_block_delta",
					"index": ts.index,
					"delta": map[string]interface{}{
						"type":         "input_json_delta",
						"partial_json": ev.text,
					},
				})
				if hasFlusher {
					flusher.Flush()
				}

			case "tool_stop":
				ts, ok := toolMap[ev.toolUseID]
				if !ok {
					continue
				}
				sendAnthropicSSE(c, "content_block_stop", map[string]interface{}{
					"type":  "content_block_stop",
					"index": ts.index,
				})
				if stopReason == "" {
					stopReason = "tool_use"
				}

			case "usage":
				if ev.inputTokens > 0 {
					usage.InputTokens = ev.inputTokens
				}
				if ev.outputTokens > 0 {
					usage.OutputTokens = ev.outputTokens
				}
			}
		}
	}

	// Close any remaining open tool_use blocks (stream ended during tool_use).
	for _, ts := range toolMap {
		sendAnthropicSSE(c, "content_block_stop", map[string]interface{}{
			"type":  "content_block_stop",
			"index": ts.index,
		})
		if stopReason == "" {
			stopReason = "tool_use"
		}
	}

	// Close the text block if it's still open (stream ended during text).
	closeTextBlock()

	if stopReason == "" {
		stopReason = "end_turn"
	}

	// Kiro doesn't always return usage; estimate input from output as a fallback.
	if usage.InputTokens == 0 && usage.OutputTokens > 0 {
		usage.InputTokens = usage.OutputTokens / 2
	}

	sendAnthropicSSE(c, "message_delta", map[string]interface{}{
		"type": "message_delta",
		"delta": map[string]interface{}{
			"stop_reason":   stopReason,
			"stop_sequence": nil,
		},
		"usage": map[string]interface{}{
			"output_tokens": usage.OutputTokens,
		},
	})
	sendAnthropicSSE(c, "message_stop", map[string]interface{}{
		"type": "message_stop",
	})

	if hasFlusher {
		flusher.Flush()
	}

	return result
}

// collectKiroToAnthropic reads Kiro stream and returns a full Anthropic non-streaming response.
func collectKiroToAnthropic(resp *http.Response, requestedModel string) ([]byte, *ClaudeUsage, error) {
	usage := &ClaudeUsage{}
	parser := &kiroStreamParser{}

	reader := bufio.NewReaderSize(resp.Body, 64*1024)

	var textBuf strings.Builder
	type collectedTool struct {
		id    string
		name  string
		input strings.Builder
	}
	var tools []*collectedTool
	toolByID := map[string]*collectedTool{}

	for {
		chunk, err := readKiroChunk(reader)
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, usage, fmt.Errorf("kiro stream read: %w", err)
		}
		if len(chunk) == 0 {
			continue
		}

		for _, ev := range parser.feed(chunk) {
			switch ev.evType {
			case "content":
				textBuf.WriteString(ev.text)
			case "tool_start":
				ct := &collectedTool{id: ev.toolUseID, name: ev.toolName}
				if ev.text != "" {
					ct.input.WriteString(ev.text)
				}
				tools = append(tools, ct)
				toolByID[ev.toolUseID] = ct
			case "tool_input":
				if ct, ok := toolByID[ev.toolUseID]; ok {
					ct.input.WriteString(ev.text)
				}
			case "usage":
				if ev.inputTokens > 0 {
					usage.InputTokens = ev.inputTokens
				}
				if ev.outputTokens > 0 {
					usage.OutputTokens = ev.outputTokens
				}
			}
		}
	}

	var content []map[string]interface{}
	if textBuf.Len() > 0 {
		content = append(content, map[string]interface{}{
			"type": "text",
			"text": textBuf.String(),
		})
	}

	stopReason := "end_turn"
	for _, ct := range tools {
		var input map[string]interface{}
		if err := json.Unmarshal([]byte(ct.input.String()), &input); err != nil {
			input = map[string]interface{}{}
		}
		content = append(content, map[string]interface{}{
			"type":  "tool_use",
			"id":    ct.id,
			"name":  ct.name,
			"input": input,
		})
		stopReason = "tool_use"
	}
	if len(content) == 0 {
		content = []map[string]interface{}{{"type": "text", "text": ""}}
	}

	// Kiro doesn't always return usage; estimate input from output as a fallback.
	if usage.InputTokens == 0 && usage.OutputTokens > 0 {
		usage.InputTokens = usage.OutputTokens / 2
	}

	msgID := "msg_" + uuid.New().String()[:24]
	anthropicResp := map[string]interface{}{
		"id":            msgID,
		"type":          "message",
		"role":          "assistant",
		"content":       content,
		"model":         requestedModel,
		"stop_reason":   stopReason,
		"stop_sequence": nil,
		"usage": map[string]interface{}{
			"input_tokens":  usage.InputTokens,
			"output_tokens": usage.OutputTokens,
		},
	}

	out, err := json.Marshal(anthropicResp)
	return out, usage, err
}

// ---- SSE helpers ----

func sendAnthropicSSE(c *gin.Context, eventName string, data interface{}) {
	raw, _ := json.Marshal(data)
	fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", eventName, raw)
}

func sendAnthropicSSEPing(c *gin.Context) {
	fmt.Fprintf(c.Writer, "event: ping\ndata: {\"type\":\"ping\"}\n\n")
}

func flushGin(c *gin.Context) {
	if f, ok := c.Writer.(http.Flusher); ok {
		f.Flush()
	}
}

// ---- AWS Event Stream decoder with CRC32 validation ----

// eventStreamCRCTable is the CRC32 IEEE table used by AWS EventStream.
var eventStreamCRCTable = crc32.MakeTable(crc32.IEEE)

// awsEventStreamDecoder incrementally decodes AWS Event Stream binary framing.
// Frame layout: totalLen(4 BE) + headersLen(4 BE) + preludeCRC(4) + headers + payload + messageCRC(4)
type awsEventStreamDecoder struct {
	buf []byte
}

func (d *awsEventStreamDecoder) feed(chunk []byte) [][]byte {
	d.buf = append(d.buf, chunk...)
	var payloads [][]byte
	for {
		if len(d.buf) < 12 {
			break
		}
		totalLen := int(binary.BigEndian.Uint32(d.buf[0:4]))
		headersLen := int(binary.BigEndian.Uint32(d.buf[4:8]))

		// Basic sanity bounds: 16-byte minimum, 32 MB max, headers fit in frame.
		if totalLen < 16 || totalLen > 32<<20 || headersLen > totalLen-16 {
			d.buf = d.buf[1:]
			continue
		}
		if len(d.buf) < totalLen {
			break
		}

		// Validate prelude CRC (covers first 8 bytes).
		preludeCRC := binary.BigEndian.Uint32(d.buf[8:12])
		computedPrelude := crc32.Checksum(d.buf[0:8], eventStreamCRCTable)
		if preludeCRC != computedPrelude {
			logger.LegacyPrintf("service.kiro_gateway", "aws_event_stream: prelude CRC mismatch expected=%x got=%x, resyncing", preludeCRC, computedPrelude)
			d.buf = d.buf[1:]
			continue
		}

		// Validate message CRC (covers everything except the last 4 bytes).
		msgCRC := binary.BigEndian.Uint32(d.buf[totalLen-4 : totalLen])
		computedMsg := crc32.Checksum(d.buf[0:totalLen-4], eventStreamCRCTable)
		if msgCRC != computedMsg {
			logger.LegacyPrintf("service.kiro_gateway", "aws_event_stream: message CRC mismatch expected=%x got=%x, dropping frame", msgCRC, computedMsg)
			d.buf = d.buf[totalLen:]
			continue
		}

		payloadStart := 12 + headersLen
		payloadEnd := totalLen - 4

		// Check for error/exception message type in headers.
		if headersLen > 0 {
			headers := d.buf[12 : 12+headersLen]
			msgType := eventStreamHeaderString(headers, ":message-type")
			if msgType == "exception" || msgType == "error" {
				if payloadEnd > payloadStart {
					payload := make([]byte, payloadEnd-payloadStart)
					copy(payload, d.buf[payloadStart:payloadEnd])
					payloads = append(payloads, payload)
				}
				d.buf = d.buf[totalLen:]
				continue
			}
			if excType := eventStreamHeaderString(headers, ":exception-type"); excType != "" {
				logger.LegacyPrintf("service.kiro_gateway", "aws_event_stream: exception frame type=%s", excType)
			}
		}

		if payloadEnd > payloadStart {
			payload := make([]byte, payloadEnd-payloadStart)
			copy(payload, d.buf[payloadStart:payloadEnd])
			payloads = append(payloads, payload)
		}
		d.buf = d.buf[totalLen:]
	}
	return payloads
}

// ---- Kiro stream event parser ----

type kiroStreamEvent struct {
	evType       string // "content", "tool_start", "tool_input", "tool_stop", "usage"
	text         string
	toolUseID    string
	toolName     string
	inputTokens  int
	outputTokens int
}

type kiroStreamParser struct {
	decoder     awsEventStreamDecoder
	lastContent string
	currentTool *kiroInProgressTool
}

type kiroInProgressTool struct {
	toolUseID string
	name      string
}

func (p *kiroStreamParser) feed(chunk []byte) []kiroStreamEvent {
	payloads := p.decoder.feed(chunk)
	if len(payloads) == 0 && len(chunk) > 0 {
		n := len(chunk)
		if n > 64 {
			n = 64
		}
		logger.LegacyPrintf("service.kiro_gateway", "kiro_stream_debug: got chunk len=%d no_payloads buf_len=%d first_bytes=%x",
			len(chunk), len(p.decoder.buf), chunk[:n])
	}
	var events []kiroStreamEvent
	for _, payload := range payloads {
		for _, ev := range p.parsePayload(payload) {
			events = append(events, *ev)
		}
	}
	return events
}

// parsePayload parses a single EventStream JSON payload into a kiroStreamEvent.
func (p *kiroStreamParser) parsePayload(payload []byte) []*kiroStreamEvent {
	// DEBUG: log raw Kiro stream event
	logger.LegacyPrintf("service.kiro_gateway", "kiroStreamParser: DEBUG raw_event=%s", string(payload))
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil
	}

	// content event
	if contentRaw, ok := raw["content"]; ok {
		if _, hasFollowup := raw["followupPrompt"]; hasFollowup {
			return nil
		}
		var content string
		if err := json.Unmarshal(contentRaw, &content); err != nil {
			return nil
		}
		if content == p.lastContent {
			return nil
		}
		p.lastContent = content
		return []*kiroStreamEvent{{evType: "content", text: content}}
	}

	// toolUse start --has "name" and "toolUseId"; may have initial "input"
	if nameRaw, ok := raw["name"]; ok {
		var name string
		if err := json.Unmarshal(nameRaw, &name); err != nil || name == "" {
			return nil
		}
		toolUseID := ""
		if idRaw, ok := raw["toolUseId"]; ok {
			_ = json.Unmarshal(idRaw, &toolUseID)
		}
		if toolUseID == "" {
			toolUseID = "toolu_" + uuid.New().String()[:12]
		}
		p.currentTool = &kiroInProgressTool{toolUseID: toolUseID, name: name}

		// Extract initial input value if present (may be string or dict).
		var initialInput string
		if inputRaw, ok := raw["input"]; ok {
			var inputStr string
			var inputDict map[string]json.RawMessage
			if err := json.Unmarshal(inputRaw, &inputStr); err == nil {
				initialInput = inputStr
			} else if err2 := json.Unmarshal(inputRaw, &inputDict); err2 == nil && len(inputDict) > 0 {
				b, _ := json.Marshal(inputDict)
				initialInput = string(b)
			}
		}

		// Check for stop:true in same event (single-event tool call).
		var stop bool
		if stopRaw, ok := raw["stop"]; ok {
			_ = json.Unmarshal(stopRaw, &stop)
		}

		ev := &kiroStreamEvent{evType: "tool_start", toolUseID: toolUseID, toolName: name}
		if stop {
			// Emit tool_start + tool_stop to properly close the content block.
			p.currentTool = nil
			if initialInput != "" {
				ev.text = initialInput
			}
			stopEv := &kiroStreamEvent{evType: "tool_stop", toolUseID: toolUseID}
			return []*kiroStreamEvent{ev, stopEv}
		}
		if initialInput != "" {
			ev.text = initialInput
		}
		return []*kiroStreamEvent{ev}
	}

	// toolUse input delta --has "input" field (string delta or dict)
	if inputRaw, ok := raw["input"]; ok && p.currentTool != nil {
		var inputStr string
		var inputDict map[string]json.RawMessage
		if err := json.Unmarshal(inputRaw, &inputStr); err == nil {
			// string delta
		} else if err2 := json.Unmarshal(inputRaw, &inputDict); err2 == nil {
			if len(inputDict) > 0 {
				b, _ := json.Marshal(inputDict)
				inputStr = string(b)
			}
		}
		return []*kiroStreamEvent{{evType: "tool_input", toolUseID: p.currentTool.toolUseID, text: inputStr}}
	}

	// toolUse stop --has "stop": true
	if stopRaw, ok := raw["stop"]; ok && p.currentTool != nil {
		var stop bool
		if err := json.Unmarshal(stopRaw, &stop); err == nil && stop {
			ev := &kiroStreamEvent{evType: "tool_stop", toolUseID: p.currentTool.toolUseID}
			p.currentTool = nil
			return []*kiroStreamEvent{ev}
		}
	}

	// usage event
	if usageRaw, ok := raw["usage"]; ok {
		var usageData struct {
			InputTokens  int `json:"inputTokens"`
			OutputTokens int `json:"outputTokens"`
		}
		if err := json.Unmarshal(usageRaw, &usageData); err == nil {
			return []*kiroStreamEvent{{evType: "usage", inputTokens: usageData.InputTokens, outputTokens: usageData.OutputTokens}}
		}
	}

	// contextUsagePercentage / other ignored events
	return nil
}

// eventStreamHeaderString extracts a string-typed header value from AWS EventStream header bytes.
func eventStreamHeaderString(headers []byte, targetName string) string {
	pos := 0
	for pos < len(headers) {
		if pos >= len(headers) {
			break
		}
		nameLen := int(headers[pos])
		pos++
		if pos+nameLen > len(headers) {
			break
		}
		name := string(headers[pos : pos+nameLen])
		pos += nameLen
		if pos >= len(headers) {
			break
		}
		valueType := headers[pos]
		pos++
		switch valueType {
		case 0, 1: // bool
			pos += 0
		case 2: // byte
			pos++
		case 3: // short
			pos += 2
		case 4: // int
			pos += 4
		case 5, 8: // long, timestamp
			pos += 8
		case 6, 7: // string, bytes
			if pos+2 > len(headers) {
				return ""
			}
			vLen := int(headers[pos])<<8 | int(headers[pos+1])
			pos += 2
			if pos+vLen > len(headers) {
				return ""
			}
			v := string(headers[pos : pos+vLen])
			pos += vLen
			if name == targetName {
				return v
			}
		case 9: // uuid
			pos += 16
		default:
			return ""
		}
	}
	return ""
}

// readKiroChunk reads the next chunk from a Kiro binary stream.
func readKiroChunk(r *bufio.Reader) ([]byte, error) {
	buf := make([]byte, 8192)
	n, err := r.Read(buf)
	if n > 0 {
		return buf[:n], nil
	}
	return nil, err
}
