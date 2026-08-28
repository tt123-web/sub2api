package service

import "testing"

func TestAccountIsKiro(t *testing.T) {
	tests := []struct {
		name    string
		account *Account
		want    bool
	}{
		{name: "anthropic subtype", account: &Account{Platform: PlatformAnthropic, Type: AccountTypeKiro}, want: true},
		{name: "legacy platform", account: &Account{Platform: PlatformKiro, Type: AccountTypeOAuth}, want: true},
		{name: "wrong platform", account: &Account{Platform: PlatformOpenAI, Type: AccountTypeKiro}, want: false},
		{name: "regular anthropic", account: &Account{Platform: PlatformAnthropic, Type: AccountTypeOAuth}, want: false},
		{name: "nil", account: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.account.IsKiro(); got != tt.want {
				t.Fatalf("IsKiro() = %v, want %v", got, tt.want)
			}
		})
	}
}
