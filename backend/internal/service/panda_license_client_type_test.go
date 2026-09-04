package service

import "testing"

func TestNormalizePandaClientTypeDefaultsLegacyValuesToRelay(t *testing.T) {
	tests := map[string]string{
		"":                  PandaClientTypeRelay,
		"  ":                PandaClientTypeRelay,
		"unknown-client":    PandaClientTypeRelay,
		"PANDA_RELAY":       PandaClientTypeRelay,
		"BLACKJACK_DESKTOP": PandaClientTypeBlackjack,
		"NEW_APP":           PandaClientTypeNewApp,
	}

	for input, expected := range tests {
		if actual := normalizePandaClientType(input); actual != expected {
			t.Fatalf("normalizePandaClientType(%q) = %q, want %q", input, actual, expected)
		}
	}
}
