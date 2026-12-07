package httpapi

import (
	"q05/internal/bot"
	"q05/internal/fleet"
	"q05/internal/store"
	"q05/internal/telegrambot"
)

type Deps struct {
	PushKey       string
	Fleet         *fleet.Service
	Bot           *bot.Bot
	DB            store.Store
	PublicURL     string
	BotToken      string
	MaxToken      string
	TelegramToken string
	TelegramBot   *telegrambot.Bot
}
