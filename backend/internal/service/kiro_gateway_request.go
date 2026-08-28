package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/google/uuid"
)

// kiroModelMapping maps user-facing model names to the exact Kiro API model IDs.
// Special full-version IDs are required for specific models.
var kiroModelMapping = map[string]string{
	"claude-opus-4-7":            "claude-opus-4.7",
	"claude-opus-4-7-thinking":   "claude-opus-4.7",
	"claude-opus-4-6":            "claude-opus-4.6",
	"claude-opus-4-6-thinking":   "claude-opus-4.6",
	"claude-sonnet-4-6":          "claude-sonnet-4.6",
	"claude-opus-4-5":            "claude-opus-4.5",
	"claude-opus-4-5-20251101":   "claude-opus-4.5",
	"claude-haiku-4-5":           "claude-haiku-4.5",
	"claude-haiku-4-5-20251001":  "claude-haiku-4.5",
	"claude-sonnet-4-5":          "CLAUDE_SONNET_4_5_20250929_V1_0",
	"claude-sonnet-4-5-20250929": "CLAUDE_SONNET_4_5_20250929_V1_0",
	"claude-sonnet-4-20250514":   "CLAUDE_SONNET_4_20250514_V1_0",
	"claude-3-7-sonnet-20250219": "CLAUDE_3_7_SONNET_20250219_V1_0",
}

// kiroModelID maps a user-facing model name to the Kiro API model ID.
// Falls back to dot-normalized form for unmapped models.
func kiroModelID(model string) string {
	model = strings.TrimSpace(model)
	if id, ok := kiroModelMapping[strings.ToLower(model)]; ok {
		return id
	}
	return normalizeFallbackKiroModel(model)
}

// normalizeFallbackKiroModel converts dash-separated version to dot notation.
// e.g. "claude-opus-4-6" ->"claude-opus-4.6"
func normalizeFallbackKiroModel(model string) string {
	parts := strings.Split(model, "-")
	if len(parts) < 2 {
		return model
	}
	// Strip trailing 8-digit date (YYYYMMDD).
	last := parts[len(parts)-1]
	if len(last) == 8 {
		allDigit := true
		for _, c := range last {
			if c < '0' || c > '9' {
				allDigit = false
				break
			}
		}
		if allDigit {
			parts = parts[:len(parts)-1]
		}
	}
	if len(parts) < 2 {
		return model
	}
	// Convert last two numeric parts to dot notation.
	secondLast := parts[len(parts)-2]
	lastPart := parts[len(parts)-1]
	if isNumericStr(secondLast) && isNumericStr(lastPart) {
		base := strings.Join(parts[:len(parts)-2], "-")
		return base + "-" + secondLast + "." + lastPart
	}
	return strings.Join(parts, "-")
}

func isNumericStr(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// kiroMsg is a unified internal message representation.
type kiroMsg struct {
	role        string
	text        string
	toolUses    []kiroToolUse    // for assistant messages
	toolResults []kiroToolResult // for user messages
}

type kiroToolUse struct {
	id    string
	name  string
	input interface{}
}

type kiroToolResult struct {
	toolUseID string
	content   string
}

// buildKiroRequest constructs the Kiro API request payload from an Anthropic messages request body (JSON bytes).
func buildKiroRequest(rawBody []byte, profileARN string) ([]byte, error) {
	var body map[string]interface{}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		return nil, fmt.Errorf("kiro: unmarshal request body: %w", err)
	}
	modelRaw, _ := body["model"].(string)
	modelID := kiroModelID(modelRaw)

	rawMessages, _ := body["messages"].([]interface{})
	maxTokens := 8096
	if v, ok := body["max_tokens"].(float64); ok && v > 0 {
		maxTokens = int(v)
	}

	// Extract and flatten system prompt.
	var systemPrompt string
	if sys, ok := body["system"].(string); ok {
		systemPrompt = sys
	} else if sysArr, ok := body["system"].([]interface{}); ok {
		for _, item := range sysArr {
			if m, ok := item.(map[string]interface{}); ok {
				if m["type"] == "text" {
					if t, ok := m["text"].(string); ok {
						systemPrompt += t
					}
				}
			}
		}
	}

	// Parse messages into structured form preserving tool_use/tool_result.
	msgs := kiroParseMessages(rawMessages)

	// Merge adjacent same-role messages.
	msgs = kiroMergeAdjacent(msgs)

	// Ensure first message is user.
	if len(msgs) > 0 && msgs[0].role != "user" {
		msgs = append([]kiroMsg{{role: "user", text: "(empty placeholder)"}}, msgs...)
	}

	// Ensure alternating roles (insert synthetic assistant between consecutive users).
	msgs = kiroEnsureAlternating(msgs)

	// Build history (all but last) and current (last).
	var history []map[string]interface{}

	currentContent := "(empty placeholder)"
	var currentToolResults []kiroToolResult

	// Inject system prompt into first user message.
	if systemPrompt != "" && len(msgs) > 0 {
		for i := range msgs {
			if msgs[i].role == "user" {
				if msgs[i].text == "" || msgs[i].text == "(empty placeholder)" {
					msgs[i].text = systemPrompt
				} else {
					msgs[i].text = systemPrompt + "\n\n" + msgs[i].text
				}
				break
			}
		}
	}

	// Split into history and current.
	historyMsgs := msgs
	if len(msgs) > 1 {
		historyMsgs = msgs[:len(msgs)-1]
	} else {
		historyMsgs = nil
	}

	for _, m := range historyMsgs {
		history = append(history, kiroMsgToHistoryEntry(m, modelID))
	}

	// Current message is the last one.
	if len(msgs) > 0 {
		last := msgs[len(msgs)-1]
		if last.role == "assistant" {
			// Last is assistant: add to history, current becomes placeholder.
			history = append(history, kiroMsgToHistoryEntry(last, modelID))
			currentContent = "(empty placeholder)"
		} else {
			currentContent = last.text
			if currentContent == "" {
				currentContent = "(empty placeholder)"
			}
			currentToolResults = last.toolResults
		}
	}

	// Kiro requires history to end with an assistantResponseMessage.
	if len(history) > 0 {
		if _, isUser := history[len(history)-1]["userInputMessage"]; isUser {
			history = append(history, kiroAssistantMsg("(empty placeholder)"))
		}
	}

	// Build current userInputMessage.
	currentUserInput := map[string]interface{}{
		"content": currentContent,
		"modelId": modelID,
		"origin":  kiroOriginAIEditor,
	}

	// Build userInputMessageContext (tools + toolResults).
	ctx := map[string]interface{}{}

	// Forward tools if present.
	if tools, ok := body["tools"].([]interface{}); ok && len(tools) > 0 {
		ctx["tools"] = kiroConvertTools(tools)
	}

	// Add tool results to context.
	if len(currentToolResults) > 0 {
		ctx["toolResults"] = kiroConvertToolResults(currentToolResults)
	}

	if len(ctx) > 0 {
		currentUserInput["userInputMessageContext"] = ctx
	}

	conversationState := map[string]interface{}{
		"chatTriggerType": kiroChatTriggerManual,
		"conversationId":  uuid.New().String(),
		"currentMessage": map[string]interface{}{
			"userInputMessage": currentUserInput,
		},
	}
	if len(history) > 0 {
		conversationState["history"] = history
	}

	request := map[string]interface{}{
		"conversationState": conversationState,
	}

	profileARN = strings.TrimSpace(profileARN)
	if profileARN != "" {
		request["profileArn"] = profileARN
	}

	if maxTokens > 0 {
		request["maxOutputTokens"] = maxTokens
	}

	logger.LegacyPrintf("service.kiro_gateway", "buildKiroRequest: model=%s kiro_model=%s history_len=%d",
		modelRaw, modelID, len(history))

	// DEBUG: log tools being sent to Kiro
	if tools, ok := body["tools"].([]interface{}); ok && len(tools) > 0 {
		toolNames := make([]string, 0, len(tools))
		for _, t := range tools {
			if tm, ok := t.(map[string]interface{}); ok {
				if n, ok := tm["name"].(string); ok {
					toolNames = append(toolNames, n)
				}
			}
		}
		logger.LegacyPrintf("service.kiro_gateway", "buildKiroRequest: DEBUG tools_count=%d tools=%v",
			len(tools), toolNames)
	} else {
		logger.LegacyPrintf("service.kiro_gateway", "buildKiroRequest: DEBUG no tools in request")
	}

	return json.Marshal(request)
}

// kiroParseMessages converts raw Anthropic messages to kiroMsg structs.
func kiroParseMessages(rawMessages []interface{}) []kiroMsg {
	var msgs []kiroMsg
	for _, rawMsg := range rawMessages {
		m, ok := rawMsg.(map[string]interface{})
		if !ok {
			continue
		}
		role, _ := m["role"].(string)
		if role == "" {
			continue
		}
		msg := kiroMsg{role: role}

		content := m["content"]
		switch v := content.(type) {
		case string:
			msg.text = v
		case []interface{}:
			for _, block := range v {
				blk, ok := block.(map[string]interface{})
				if !ok {
					continue
				}
				t, _ := blk["type"].(string)
				switch t {
				case "text":
					msg.text += blk["text"].(string)
				case "tool_use":
					id, _ := blk["id"].(string)
					name, _ := blk["name"].(string)
					msg.toolUses = append(msg.toolUses, kiroToolUse{
						id:    id,
						name:  name,
						input: blk["input"],
					})
				case "tool_result":
					toolUseID, _ := blk["tool_use_id"].(string)
					resultText := kiroExtractToolResultContent(blk["content"])
					if resultText == "" {
						resultText = "(empty result)"
					}
					msg.toolResults = append(msg.toolResults, kiroToolResult{
						toolUseID: toolUseID,
						content:   resultText,
					})
				}
			}
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

// kiroExtractToolResultContent extracts text from a tool_result content field.
func kiroExtractToolResultContent(content interface{}) string {
	switch v := content.(type) {
	case string:
		return v
	case []interface{}:
		var sb strings.Builder
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				if m["type"] == "text" {
					if txt, ok := m["text"].(string); ok {
						sb.WriteString(txt)
					}
				}
			}
		}
		return sb.String()
	}
	return ""
}

// kiroMergeAdjacent merges consecutive same-role messages.
func kiroMergeAdjacent(msgs []kiroMsg) []kiroMsg {
	if len(msgs) == 0 {
		return msgs
	}
	result := []kiroMsg{msgs[0]}
	for _, m := range msgs[1:] {
		last := &result[len(result)-1]
		if m.role == last.role {
			if last.text == "" {
				last.text = m.text
			} else if m.text != "" {
				last.text += "\n" + m.text
			}
			last.toolUses = append(last.toolUses, m.toolUses...)
			last.toolResults = append(last.toolResults, m.toolResults...)
		} else {
			result = append(result, m)
		}
	}
	return result
}

// kiroEnsureAlternating inserts synthetic assistant messages between consecutive user messages.
func kiroEnsureAlternating(msgs []kiroMsg) []kiroMsg {
	if len(msgs) < 2 {
		return msgs
	}
	result := []kiroMsg{msgs[0]}
	for _, m := range msgs[1:] {
		prev := result[len(result)-1]
		if m.role == "user" && prev.role == "user" {
			result = append(result, kiroMsg{role: "assistant", text: "(empty placeholder)"})
		}
		result = append(result, m)
	}
	return result
}

// kiroMsgToHistoryEntry converts a kiroMsg to a Kiro API history entry.
func kiroMsgToHistoryEntry(m kiroMsg, modelID string) map[string]interface{} {
	if m.role == "assistant" {
		content := m.text
		if content == "" {
			content = "(empty placeholder)"
		}
		entry := map[string]interface{}{"content": content}
		if len(m.toolUses) > 0 {
			var toolUses []map[string]interface{}
			for _, tu := range m.toolUses {
				toolUses = append(toolUses, map[string]interface{}{
					"name":      tu.name,
					"input":     tu.input,
					"toolUseId": tu.id,
				})
			}
			entry["toolUses"] = toolUses
		}
		return map[string]interface{}{"assistantResponseMessage": entry}
	}

	// user message
	content := m.text
	if content == "" {
		content = "(empty placeholder)"
	}
	userInput := map[string]interface{}{
		"content": content,
		"modelId": modelID,
		"origin":  kiroOriginAIEditor,
	}
	if len(m.toolResults) > 0 {
		userInput["userInputMessageContext"] = map[string]interface{}{
			"toolResults": kiroConvertToolResults(m.toolResults),
		}
	}
	return map[string]interface{}{"userInputMessage": userInput}
}

// kiroConvertToolResults converts tool results to Kiro API format.
func kiroConvertToolResults(results []kiroToolResult) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(results))
	for _, r := range results {
		out = append(out, map[string]interface{}{
			"content":   []map[string]interface{}{{"text": r.content}},
			"status":    "success",
			"toolUseId": r.toolUseID,
		})
	}
	return out
}

func kiroAssistantMsg(content string) map[string]interface{} {
	return map[string]interface{}{
		"assistantResponseMessage": map[string]interface{}{
			"content": content,
		},
	}
}

// kiroConvertTools converts Anthropic tool definitions to Kiro API format.
// Sanitizes JSON schema to remove fields Kiro API rejects (empty required[], additionalProperties).
func kiroConvertTools(tools []interface{}) []interface{} {
	out := make([]interface{}, 0, len(tools))
	for _, toolRaw := range tools {
		tool, ok := toolRaw.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := tool["name"].(string)
		description, _ := tool["description"].(string)
		if description == "" {
			description = "Tool: " + name
		}
		inputSchema := tool["input_schema"]
		sanitized := sanitizeJSONSchema(inputSchema)

		schemaBytes, _ := json.Marshal(sanitized)
		if len(schemaBytes) == 0 {
			schemaBytes = []byte(`{}`)
		}
		out = append(out, map[string]interface{}{
			"toolSpecification": map[string]interface{}{
				"name":        name,
				"description": description,
				"inputSchema": map[string]interface{}{
					"json": json.RawMessage(schemaBytes),
				},
			},
		})
	}
	return out
}

// sanitizeJSONSchema removes fields that Kiro API rejects: empty required[], additionalProperties.
func sanitizeJSONSchema(schema interface{}) map[string]interface{} {
	m, ok := schema.(map[string]interface{})
	if !ok {
		return map[string]interface{}{}
	}
	result := make(map[string]interface{}, len(m))
	for key, value := range m {
		// Skip empty required arrays.
		if key == "required" {
			if arr, ok := value.([]interface{}); ok && len(arr) == 0 {
				continue
			}
		}
		// Skip additionalProperties --Kiro API doesn't support it.
		if key == "additionalProperties" {
			continue
		}
		// Recursively sanitize nested objects.
		if key == "properties" {
			if props, ok := value.(map[string]interface{}); ok {
				sanitizedProps := make(map[string]interface{}, len(props))
				for pname, pval := range props {
					sanitizedProps[pname] = sanitizeJSONSchema(pval)
				}
				result[key] = sanitizedProps
				continue
			}
		}
		if nested, ok := value.(map[string]interface{}); ok {
			result[key] = sanitizeJSONSchema(nested)
		} else if arr, ok := value.([]interface{}); ok {
			sanitizedArr := make([]interface{}, len(arr))
			for i, item := range arr {
				if nm, ok := item.(map[string]interface{}); ok {
					sanitizedArr[i] = sanitizeJSONSchema(nm)
				} else {
					sanitizedArr[i] = item
				}
			}
			result[key] = sanitizedArr
		} else {
			result[key] = value
		}
	}
	return result
}

// kiroExtractContent converts an Anthropic message content field to a plain string.
// Used for cases where only text is needed (e.g., logging).
func kiroExtractContent(content interface{}) string {
	switch v := content.(type) {
	case string:
		return v
	case []interface{}:
		var sb strings.Builder
		for _, part := range v {
			m, ok := part.(map[string]interface{})
			if !ok {
				continue
			}
			t, _ := m["type"].(string)
			switch t {
			case "text":
				if txt, ok := m["text"].(string); ok {
					sb.WriteString(txt)
				}
			case "tool_use":
				name, _ := m["name"].(string)
				id, _ := m["id"].(string)
				input, _ := json.Marshal(m["input"])
				if id != "" {
					sb.WriteString(fmt.Sprintf("[Called %s (%s) with args: %s]", name, id, input))
				} else {
					sb.WriteString(fmt.Sprintf("[Called %s with args: %s]", name, input))
				}
			case "tool_result":
				// Flatten tool results.
				if inner, ok := m["content"].([]interface{}); ok {
					for _, ic := range inner {
						if im, ok := ic.(map[string]interface{}); ok {
							if im["type"] == "text" {
								if txt, ok := im["text"].(string); ok {
									sb.WriteString(txt)
								}
							}
						}
					}
				} else if txt, ok := m["content"].(string); ok {
					sb.WriteString(txt)
				}
			}
		}
		return sb.String()
	}
	return ""
}

// buildKiroHTTPRequest builds the *http.Request for a Kiro API call.
func buildKiroHTTPRequest(account *Account, accessToken string, payload []byte) (*http.Request, error) {
	host := KiroAPIHost(account)
	url := host + KiroAPIPath

	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return nil, fmt.Errorf("kiro: build HTTP request: %w", err)
	}

	creds := kiroCredsFromAccount(account)
	headers := kiroHTTPHeaders(accessToken, creds)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	req.ContentLength = int64(len(payload))
	req.Body = io.NopCloser(bytes.NewReader(payload))
	return req, nil
}
