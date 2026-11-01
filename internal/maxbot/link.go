// Package maxbot talks to a MAX bot and builds the deeplink used to pair a car.
package maxbot

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

const startLimit = 128

var (
	nameRe    = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)
	payloadRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
)

// NormalizeName accepts the username MAX returns, with or without a leading @.
func NormalizeName(name string) (string, bool) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if !nameRe.MatchString(name) {
		return "", false
	}
	return name, true
}

// ValidPayload reports whether code can be a MAX start parameter.
// The deeplink start value is at most 128 characters.
func ValidPayload(code string) bool {
	return payloadRe.MatchString(strings.TrimSpace(code)) && len(strings.TrimSpace(code)) <= startLimit
}

// Link is the chat deeplink that delivers code as the bot_started payload.
func Link(username, code string) (string, error) {
	name, ok := NormalizeName(username)
	if !ok {
		return "", errors.New("бот")
	}
	code = strings.TrimSpace(code)
	if !ValidPayload(code) {
		return "", errors.New("ключ")
	}
	return "https://max.ru/" + name + "?start=" + url.QueryEscape(code), nil
}
