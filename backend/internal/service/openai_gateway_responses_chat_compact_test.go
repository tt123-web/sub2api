package service

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestBuildOpenAIChatFallbackCompactRequestBodyPreservesHistoryAndAddsPrompt(t *testing.T) {
	body := []byte(`{
		"model":"deepseek-v4-pro",
		"stream":true,
		"tools":[{"type":"namespace","name":"runtime"}],
		"input":[
			{"type":"compaction","summary":[{"type":"summary_text","text":"prior compact memory"}]},
			{"type":"message","role":"user","content":[{"type":"input_text","text":"latest request"}]},
			{"type":"additional_tools","tools":[{"type":"namespace","name":"runtime"}]},
			{"type":"compaction_trigger"}
		]
	}`)

	patched, err := buildOpenAIChatFallbackCompactRequestBody(body)
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(patched, "tools").Exists())
	require.NotContains(t, string(patched), "additional_tools")
	require.NotContains(t, string(patched), "compaction_trigger")
	require.Equal(t, "compaction", gjson.GetBytes(patched, "input.0.type").String())
	require.Equal(t, "prior compact memory", gjson.GetBytes(patched, "input.0.summary.0.text").String())
	require.Equal(t, "latest request", gjson.GetBytes(patched, "input.1.content.0.text").String())
	require.Contains(t, gjson.GetBytes(patched, "input.2.content.0.text").String(), "Primary Request and Intent")
}

func TestSynthesizeOpenAICompactResponseFromChatStripsSummaryEnvelope(t *testing.T) {
	body := []byte(`{
		"id":"resp_1",
		"output":[{"type":"message","content":[{"type":"output_text","text":"<summary>\nremember the deployment state\n</summary>"}]}]
	}`)

	patched := synthesizeOpenAICompactResponseFromChat(body)
	require.Equal(t, "compaction", gjson.GetBytes(patched, "output.0.type").String())
	require.Equal(t, "remember the deployment state", gjson.GetBytes(patched, "output.0.summary.0.text").String())
	require.NotEmpty(t, gjson.GetBytes(patched, "output.0.encrypted_content").String())
}
