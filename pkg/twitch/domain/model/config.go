package model

type Config struct {
	Twitch TwitchConfig `json:"twitch"`
	Server ServerConfig `json:"server"`
}

type TwitchConfig struct {
	Username          string `json:"username"`
	ClientID          string `json:"clientId"`
	ClientSecret      string `json:"clientSecret"`
	AuthorizationCode string `json:"authorizationCode"`
	// Channel is stored without a leading '#'; the IRC layer adds it.
	Channel string `json:"channel"`
}

// ServerConfig configures the overlay HTTP/WebSocket server.
type ServerConfig struct {
	// Port the overlay server listens on (127.0.0.1). Defaults to 8080.
	Port int `json:"port"`
}
