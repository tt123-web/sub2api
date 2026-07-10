package service

import "testing"

func TestAccountGetCustomHeaders_FiltersInvalid(t *testing.T) {
	a := &Account{Extra: map[string]any{
		"custom_headers": map[string]any{
			"X-Forwarded-For": "13.115.232.238",
			"X-Real-IP":       "13.115.232.238",
			"Bad Name":        "x",       // 含空格，非法 header 名
			"X-Int":           123,       // 非字符串值
			"X-CRLF":          "a\r\nb",  // 含 CRLF，非法值
			" X-Trim ":        "1.2.3.4", // 两端空格会被 trim
		},
	}}

	got := a.GetCustomHeaders()
	if got["X-Forwarded-For"] != "13.115.232.238" || got["X-Real-IP"] != "13.115.232.238" {
		t.Fatalf("valid headers missing: %v", got)
	}
	if _, ok := got["Bad Name"]; ok {
		t.Fatalf("invalid header name should be skipped")
	}
	if _, ok := got["X-Int"]; ok {
		t.Fatalf("non-string value should be skipped")
	}
	if _, ok := got["X-CRLF"]; ok {
		t.Fatalf("CRLF value should be skipped")
	}
	if got["X-Trim"] != "1.2.3.4" {
		t.Fatalf("trimmed header name should be kept, got %v", got)
	}
}

func TestAccountGetCustomHeaders_Empty(t *testing.T) {
	if (&Account{}).GetCustomHeaders() != nil {
		t.Fatalf("nil extra should yield nil")
	}
	a := &Account{Extra: map[string]any{"custom_headers": map[string]any{}}}
	if a.GetCustomHeaders() != nil {
		t.Fatalf("empty map should yield nil")
	}
}

func TestAccountGetCustomHeaders_StringMap(t *testing.T) {
	a := &Account{Extra: map[string]any{
		"custom_headers": map[string]string{"X-Forwarded-For": "13.115.232.238"},
	}}

	got := a.GetCustomHeaders()
	if got["X-Forwarded-For"] != "13.115.232.238" {
		t.Fatalf("map[string]string custom_headers not parsed: %v", got)
	}
}

func TestValidateCustomHeaders(t *testing.T) {
	if err := ValidateCustomHeaders(nil); err != nil {
		t.Fatalf("nil extra should be valid: %v", err)
	}
	ok := map[string]any{"custom_headers": map[string]any{"X-Forwarded-For": "13.115.232.238"}}
	if err := ValidateCustomHeaders(ok); err != nil {
		t.Fatalf("valid headers rejected: %v", err)
	}
	okStringMap := map[string]any{"custom_headers": map[string]string{"X-Forwarded-For": "13.115.232.238"}}
	if err := ValidateCustomHeaders(okStringMap); err != nil {
		t.Fatalf("valid string-map headers rejected: %v", err)
	}
	badType := map[string]any{"custom_headers": []any{"x"}}
	if err := ValidateCustomHeaders(badType); err == nil {
		t.Fatalf("non-object custom_headers should be rejected")
	}
	badName := map[string]any{"custom_headers": map[string]any{"X Y": "z"}}
	if err := ValidateCustomHeaders(badName); err == nil {
		t.Fatalf("invalid header name should be rejected")
	}
	badValue := map[string]any{"custom_headers": map[string]any{"X-Inject": "a\r\nb"}}
	if err := ValidateCustomHeaders(badValue); err == nil {
		t.Fatalf("CRLF value should be rejected")
	}
}
