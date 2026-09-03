package config

// MqpkConfig controls the mqpk business proxy.
type MqpkConfig struct {
	// BaseURL is the mqpk inject server address, normally on the same host.
	BaseURL string `mapstructure:"base_url"`
	// TimeoutSeconds limits calls to mqpk stats and business endpoints.
	TimeoutSeconds int `mapstructure:"timeout_seconds"`
	// AppAccessToken is optional. When empty, /inject, /inject_off and /peek
	// remain compatible with the current mqpk app.
	AppAccessToken string `mapstructure:"app_access_token"`
}
