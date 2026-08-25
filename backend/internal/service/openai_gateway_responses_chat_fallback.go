package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/util/responseheaders"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

type compactContinuityEntry struct {
	Summary   string
	UpdatedAt time.Time
}

func compactContinuitySessionKey(c *gin.Context, accountID int64) string {
	if c == nil || accountID <= 0 {
		return ""
	}
	for _, name := range []string{"session_id", "conversation_id", "x-codex-turn-state"} {
		if value := strings.TrimSpace(c.GetHeader(name)); value != "" {
			return fmt.Sprintf("%d:%s:%s", accountID, name, value)
		}
	}
	return ""
}

func (s *OpenAIGatewayService) injectCompactContinuity(c *gin.Context, accountID int64, body []byte) []byte {
	key := compactContinuitySessionKey(c, accountID)
	if key == "" {
		return body
	}
	value, ok := s.compactContinuityBySession.Load(key)
	if !ok || time.Since(value.(compactContinuityEntry).UpdatedAt) > 2*time.Hour {
		return body
	}
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		return body
	}
	input, err := normalizeGrokCompactInput(payload["input"])
	if err != nil {
		return body
	}
	entry := value.(compactContinuityEntry)
	input = append([]any{map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "<conversation_summary>\n" + entry.Summary + "\n</conversation_summary>"}}}}, input...)
	payload["input"] = input
	encoded, err := json.Marshal(payload)
	if err != nil {
		return body
	}
	return encoded
}

// forwardResponsesViaRawChatCompletions serves /v1/responses clients through an
// upstream that only supports /v1/chat/completions.
func (s *OpenAIGatewayService) forwardResponsesViaRawChatCompletions(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
) (*OpenAIForwardResult, error) {
	startTime := time.Now()
	if isOpenAIResponsesCompactPath(c) {
		var compactErr error
		body, compactErr = buildOpenAIChatFallbackCompactRequestBody(body)
		if compactErr != nil {
			return nil, compactErr
		}
	} else {
		body = s.injectCompactContinuity(c, account.ID, body)
	}

	var responsesReq apicompat.ResponsesRequest
	if err := json.Unmarshal(body, &responsesReq); err != nil {
		writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body")
		return nil, fmt.Errorf("parse responses request: %w", err)
	}
	originalModel := strings.TrimSpace(responsesReq.Model)
	if originalModel == "" {
		writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", "model is required")
		return nil, fmt.Errorf("missing model in request")
	}

	clientStream := responsesReq.Stream
	serviceTier := extractOpenAIServiceTierFromBody(body)
	// custom 工具（如 codex 的 exec）降级为 function 工具转发，回程需按名字还原为
	// custom_tool_call 项，先记下名字集合；tool_search 工具同理，回程还原为
	// tool_search_call 项；namespace 子工具（如 MCP 工具）摊平转发，回程按映射还原
	// 为带 namespace 字段的 function_call 项。
	effectiveTools, err := apicompat.EffectiveResponsesTools(&responsesReq)
	if err != nil {
		writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, fmt.Errorf("resolve responses tools: %w", err)
	}
	customTools := apicompat.CustomToolNames(effectiveTools)
	toolSearch := apicompat.HasToolSearchTool(effectiveTools)
	namespaceTools := apicompat.NamespaceToolNames(effectiveTools)

	chatReq, err := apicompat.ResponsesToChatCompletionsRequest(&responsesReq)
	if err != nil {
		writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, fmt.Errorf("convert responses to chat completions: %w", err)
	}

	billingModel := resolveOpenAIForwardModel(account, originalModel, "")
	upstreamModel := normalizeOpenAIModelForUpstream(account, billingModel)
	reasoningEffort := extractOpenAIReasoningEffortFromBody(body, upstreamModel, billingModel, originalModel)
	// 国产模型默认 effort 补充：需要 mappedModel 判定，推迟到 billingModel 算出之后。
	reasoningEffort = ApplyThinkingEnabledFallback(reasoningEffort, body, billingModel)
	chatReq.Model = upstreamModel
	if clientStream {
		chatReq.StreamOptions = &apicompat.ChatStreamOptions{IncludeUsage: true}
	}

	chatBody, err := json.Marshal(chatReq)
	if err != nil {
		return nil, fmt.Errorf("marshal chat completions fallback request: %w", err)
	}
	chatBody, err = s.applyOpenAIFastPolicyToBody(ctx, account, upstreamModel, chatBody)
	if err != nil {
		var blocked *OpenAIFastBlockedError
		if errors.As(err, &blocked) {
			writeOpenAIFastPolicyBlockedResponse(c, blocked)
		}
		return nil, err
	}
	if serviceTier == nil {
		serviceTier = extractOpenAIServiceTierFromBody(chatBody)
	}

	logger.L().Debug("openai responses: forwarding via raw chat completions",
		zap.Int64("account_id", account.ID),
		zap.String("original_model", originalModel),
		zap.String("billing_model", billingModel),
		zap.String("upstream_model", upstreamModel),
		zap.Bool("stream", clientStream),
	)

	// Build and send upstream request via the shared CC pipeline
	apiKey, targetURL, err := s.resolveCCFallbackTarget(account)
	if err != nil {
		return nil, err
	}
	resp, err := s.sendCCUpstreamRequest(ctx, c, account, targetURL, chatBody, clientStream, apiKey, account.GetOpenAIUserAgent(), "")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody, upstreamMsg := s.readOpenAIUpstreamError(resp)
		if foErr := s.failoverOpenAIUpstreamHTTPError(ctx, c, account, resp, respBody, upstreamMsg, upstreamModel); foErr != nil {
			return nil, foErr
		}
		return s.handleErrorResponse(ctx, resp, c, account, chatBody, billingModel)
	}

	if clientStream {
		return s.streamChatCompletionsAsResponses(c, resp, originalModel, customTools, toolSearch, namespaceTools, billingModel, upstreamModel, reasoningEffort, serviceTier, startTime)
	}
	return s.bufferChatCompletionsAsResponses(c, resp, account.ID, originalModel, customTools, toolSearch, namespaceTools, billingModel, upstreamModel, reasoningEffort, serviceTier, startTime)
}

// buildOpenAIChatFallbackCompactRequestBody turns Codex remote compaction into
// an ordinary Chat summarization turn. Chat-only upstreams do not understand
// compaction_trigger or Responses tool catalogues, so remove those protocol
// items and append the same continuity-focused summary prompt used by the Grok
// compact adapter.
func buildOpenAIChatFallbackCompactRequestBody(body []byte) ([]byte, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode chat fallback compact request: %w", err)
	}
	input, err := normalizeGrokCompactInput(payload["input"])
	if err != nil {
		return nil, err
	}
	filtered := make([]any, 0, len(input)+1)
	for _, raw := range input {
		if item, ok := raw.(map[string]any); ok {
			switch strings.TrimSpace(stringValue(item["type"])) {
			case "compaction_trigger", "additional_tools":
				continue
			}
		}
		filtered = append(filtered, raw)
	}
	filtered = append(filtered, map[string]any{
		"type": "message",
		"role": "user",
		"content": []any{map[string]any{
			"type": "input_text",
			"text": compactContinuityPrompt,
		}},
	})
	payload["input"] = filtered
	payload["stream"] = false
	payload["store"] = false
	delete(payload, "tools")
	delete(payload, "tool_choice")
	delete(payload, "parallel_tool_calls")

	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode chat fallback compact request: %w", err)
	}
	return encoded, nil
}

func (s *OpenAIGatewayService) bufferChatCompletionsAsResponses(
	c *gin.Context,
	resp *http.Response,
	accountID int64,
	originalModel string,
	customTools map[string]bool,
	toolSearch bool,
	namespaceTools map[string]apicompat.NamespacedToolName,
	billingModel string,
	upstreamModel string,
	reasoningEffort *string,
	serviceTier *string,
	startTime time.Time,
) (*OpenAIForwardResult, error) {
	requestID := resp.Header.Get("x-request-id")
	ccResp, usage, err := s.readCCUpstreamJSONResponse(c, resp, writeOpenAIResponsesFallbackError)
	if err != nil {
		return nil, err
	}
	responsesResp := apicompat.ChatCompletionsResponseToResponses(ccResp, originalModel, customTools, toolSearch, namespaceTools)
	responseBody, marshalErr := json.Marshal(responsesResp)
	if marshalErr != nil {
		return nil, fmt.Errorf("marshal responses fallback response: %w", marshalErr)
	}
	if isOpenAIResponsesCompactPath(c) {
		if summary := extractOpenAICompactSummary(responseBody); summary != "" {
			if key := compactContinuitySessionKey(c, accountID); key != "" {
				s.compactContinuityBySession.Store(key, compactContinuityEntry{Summary: summary, UpdatedAt: time.Now()})
			}
		}
	}
	if openAICompactClientWantsStream(c) && isOpenAIResponsesCompactPath(c) {
		responseBody = synthesizeOpenAICompactResponseFromChat(responseBody)
		if writeOpenAICompactSSEBridge(c, http.StatusOK, responseBody) {
			return &OpenAIForwardResult{
				RequestID:       requestID,
				Usage:           usage,
				Model:           originalModel,
				BillingModel:    billingModel,
				UpstreamModel:   upstreamModel,
				ReasoningEffort: reasoningEffort,
				ServiceTier:     serviceTier,
				Stream:          false,
				Duration:        time.Since(startTime),
			}, nil
		}
	}

	if s.responseHeaderFilter != nil {
		responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	}
	c.JSON(http.StatusOK, responsesResp)

	return &OpenAIForwardResult{
		RequestID:       requestID,
		Usage:           usage,
		Model:           originalModel,
		BillingModel:    billingModel,
		UpstreamModel:   upstreamModel,
		ReasoningEffort: reasoningEffort,
		ServiceTier:     serviceTier,
		Stream:          false,
		Duration:        time.Since(startTime),
	}, nil
}

// synthesizeOpenAICompactResponseFromChat adapts a Chat Completions summary
// into the single compaction item required by Codex remote compaction v2.
// The visible summary is preserved; encrypted_content is intentionally left
// absent because a Chat-only upstream cannot produce an OpenAI encrypted blob.
func synthesizeOpenAICompactResponseFromChat(body []byte) []byte {
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return body
	}
	var summary strings.Builder
	for _, item := range gjson.GetBytes(body, "output").Array() {
		for _, part := range item.Get("content").Array() {
			if text := strings.TrimSpace(part.Get("text").String()); text != "" {
				if summary.Len() > 0 {
					summary.WriteByte('\n')
				}
				summary.WriteString(text)
			}
		}
	}
	text := normalizeOpenAIChatFallbackCompactSummary(summary.String())
	if text == "" {
		text = "Chat Completions compact fallback produced no visible summary."
	}
	item := []byte(`{"type":"compaction","status":"completed"}`)
	item, _ = sjson.SetBytes(item, "id", "cmp_"+strings.ReplaceAll(uuid.NewString(), "-", ""))
	item, _ = sjson.SetBytes(item, "encrypted_content", base64.RawURLEncoding.EncodeToString([]byte(text)))
	if text != "" {
		item, _ = sjson.SetBytes(item, "summary", []map[string]string{{"type": "summary_text", "text": text}})
	}
	updated, err := sjson.SetRawBytes(body, "output", []byte("["+string(item)+"]"))
	if err != nil {
		return body
	}
	updated, _ = sjson.SetBytes(updated, "status", "completed")
	return updated
}

func extractOpenAICompactSummary(body []byte) string {
	var summary strings.Builder
	for _, item := range gjson.GetBytes(body, "output").Array() {
		for _, part := range item.Get("content").Array() {
			if text := strings.TrimSpace(part.Get("text").String()); text != "" {
				if summary.Len() > 0 {
					summary.WriteByte('\n')
				}
				summary.WriteString(text)
			}
		}
	}
	return normalizeOpenAIChatFallbackCompactSummary(summary.String())
}

func normalizeOpenAIChatFallbackCompactSummary(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "<summary>") && strings.HasSuffix(text, "</summary>") {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "<summary>"), "</summary>"))
	}
	return text
}

func (s *OpenAIGatewayService) streamChatCompletionsAsResponses(
	c *gin.Context,
	resp *http.Response,
	originalModel string,
	customTools map[string]bool,
	toolSearch bool,
	namespaceTools map[string]apicompat.NamespacedToolName,
	billingModel string,
	upstreamModel string,
	reasoningEffort *string,
	serviceTier *string,
	startTime time.Time,
) (*OpenAIForwardResult, error) {
	requestID := resp.Header.Get("x-request-id")
	writeStreamHeaders := s.newStreamHeaderWriter(c, resp.Header)

	state := apicompat.NewChatCompletionsToResponsesStreamState(originalModel)
	state.CustomTools = customTools
	state.ToolSearchDeclared = toolSearch
	state.NamespaceTools = namespaceTools
	clientDisconnected := false

	writeEvents := func(events []apicompat.ResponsesStreamEvent) {
		if clientDisconnected || len(events) == 0 {
			return
		}
		writeStreamHeaders()
		for _, event := range events {
			sse, err := apicompat.ResponsesEventToSSE(event)
			if err != nil {
				logger.L().Warn("openai responses chat fallback: failed to marshal stream event",
					zap.Error(err),
					zap.String("request_id", requestID),
				)
				continue
			}
			if _, err := fmt.Fprint(c.Writer, sse); err != nil {
				clientDisconnected = true
				logger.L().Debug("openai responses chat fallback: client disconnected, continuing to drain upstream for billing",
					zap.Error(err),
					zap.String("request_id", requestID),
				)
				return
			}
		}
		c.Writer.Flush()
	}

	scan := s.scanCCStream(resp, "openai responses chat fallback", requestID, startTime, func(chunk *apicompat.ChatCompletionsChunk) {
		writeEvents(apicompat.ChatCompletionsChunkToResponsesEvents(chunk, state))
	})

	if scan.Err != nil {
		return &OpenAIForwardResult{
			RequestID:       requestID,
			Usage:           scan.Usage,
			Model:           originalModel,
			BillingModel:    billingModel,
			UpstreamModel:   upstreamModel,
			ReasoningEffort: reasoningEffort,
			ServiceTier:     serviceTier,
			Stream:          true,
			Duration:        time.Since(startTime),
			FirstTokenMs:    scan.FirstTokenMs,
		}, fmt.Errorf("stream usage incomplete: %w", scan.Err)
	}

	writeEvents(apicompat.FinalizeChatCompletionsResponsesStream(state))
	if !clientDisconnected {
		writeStreamHeaders()
		if _, err := fmt.Fprint(c.Writer, "data: [DONE]\n\n"); err != nil {
			clientDisconnected = true
		}
		if !clientDisconnected {
			c.Writer.Flush()
		}
	}
	if !scan.SawDone {
		logCCStreamMissingDoneSentinel("openai responses chat fallback", requestID)
	}

	return &OpenAIForwardResult{
		RequestID:       requestID,
		Usage:           scan.Usage,
		Model:           originalModel,
		BillingModel:    billingModel,
		UpstreamModel:   upstreamModel,
		ReasoningEffort: reasoningEffort,
		ServiceTier:     serviceTier,
		Stream:          true,
		Duration:        time.Since(startTime),
		FirstTokenMs:    scan.FirstTokenMs,
	}, nil
}

func chatChunkStartsResponsesOutput(chunk *apicompat.ChatCompletionsChunk) bool {
	if chunk == nil {
		return false
	}
	for _, choice := range chunk.Choices {
		if choice.Delta.Content != nil || choice.Delta.ReasoningContent != nil || len(choice.Delta.ToolCalls) > 0 {
			return true
		}
	}
	return false
}
