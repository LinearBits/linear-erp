package sms

import (
	"strings"
	"unicode/utf8"
)

// One text holds 160 characters of the phone alphabet (GSM-7), or 70 of any
// other script.
const (
	SingleGSM   = 160
	SingleOther = 70
	maxCompany  = 30
)

const (
	gsmBasic    = "@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà"
	gsmExtended = "^{}\\[~]|€\f"
)

// StopHint is added to a text when it still fits in one message.
const StopHint = "Reply STOP to opt out."

// Length is how much of a message text takes: its characters as the network
// counts them, and whether it is written in the phone alphabet.
func Length(text string) (units int, gsm bool) {
	gsm = true
	for _, r := range text {
		switch {
		case strings.ContainsRune(gsmBasic, r):
			units++
		case strings.ContainsRune(gsmExtended, r):
			units += 2
		default:
			gsm = false
		}
	}
	if gsm {
		return units, true
	}
	units = 0
	for _, r := range text {
		units += utf8.RuneLen(r)/4 + 1
	}
	return units, false
}

// FitsOne reports whether text goes out as a single message.
func FitsOne(text string) bool {
	units, gsm := Length(text)
	if gsm {
		return units <= SingleGSM
	}
	return units <= SingleOther
}

// Compose writes a text: the company's name first, then what it is about,
// then each of extras that still keeps it one message long. The first part is
// never dropped, so a long one makes a longer text.
func Compose(company, core string, extras ...string) string {
	company = plain(company)
	if runes := []rune(company); len(runes) > maxCompany {
		company = strings.TrimSpace(string(runes[:maxCompany]))
	}
	text := plain(core)
	if company != "" {
		text = company + ": " + text
	}
	for _, extra := range extras {
		extra = plain(extra)
		if extra == "" {
			continue
		}
		if longer := text + " " + extra; FitsOne(longer) {
			text = longer
		}
	}
	return text
}

// plain is text on one line, with the quotes and dashes a phone would count as
// another script written the plain way.
func plain(text string) string {
	return strings.Join(strings.Fields(typed.Replace(text)), " ")
}

var typed = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "–", "-", "—", "-", "…", "...", "\u00a0", " ", "·", "-")
