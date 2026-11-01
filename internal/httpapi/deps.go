package httpapi

import (
	"q05/internal/bot"
	"q05/internal/fleet"
	"q05/internal/store"
)

type Deps struct {
	Fleet     *fleet.Service
	Bot       *bot.Bot
	DB        store.Store
	PublicURL string
	BotToken  string
	MaxToken  string
}
