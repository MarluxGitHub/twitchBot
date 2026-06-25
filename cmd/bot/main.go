package main

import (
	"fmt"
	"os"

	"marluxGitHub/twitchbot/pkg/twitch/application"
)

func main() {
	chatBot, err := application.NewChatBot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}

	if err := chatBot.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}
