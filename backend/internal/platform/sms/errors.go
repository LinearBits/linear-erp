package sms

import (
	"errors"
	"fmt"
	"net/http"
)

// Error is Twilio's refusal of one text.
type Error struct {
	// Status is the HTTP status, Code Twilio's own error number.
	Status  int
	Code    int
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("twilio refused the text (status %d, code %d): %s", e.Status, e.Code, e.Message)
}

// Twilio's error numbers, by what is wrong.
var (
	// stoppedCodes: the phone answered STOP to this sender.
	stoppedCodes = map[int]bool{21610: true}
	// numberCodes: the phone number cannot get a text.
	numberCodes = map[int]bool{
		21211: true, // invalid 'To' number
		21214: true, // 'To' number cannot be reached
		21217: true, // number does not look valid
		21401: true, // invalid phone number
		21407: true, // number is not SMS-capable
		21408: true, // the account may not text this country
		21612: true, // 'To' cannot get a text from this sender
		21614: true, // 'To' is not a mobile number
		21635: true, // 'To' is a landline
	}
	// accountCodes: the account or its sender is wrong, whoever the text is for.
	accountCodes = map[int]bool{
		20003: true, // authentication failed
		20005: true, // account not active
		20404: true, // account not found
		21212: true, // invalid 'From' number
		21603: true, // 'From' is required
		21606: true, // 'From' cannot send texts
		21611: true, // the sender's queue is full
		21659: true, // 'From' is not a Twilio number
		21660: true, // 'From' does not belong to the account
		21701: true, // messaging service not found
		21703: true, // messaging service has no numbers
		21704: true, // messaging service's numbers cannot send
		21705: true, // messaging service is not valid
	}
)

// Problem is what a failed Send means for the text and for the account.
type Problem int

const (
	// ProblemPassing: try again later.
	ProblemPassing Problem = iota
	// ProblemNumber: this number will never get the text.
	ProblemNumber
	// ProblemStopped: this number asked the sender to stop.
	ProblemStopped
	// ProblemAccount: nothing leaves until the company's account is put right.
	ProblemAccount
	// ProblemRefused: Twilio will not take this text, for another reason.
	ProblemRefused
)

// ProblemOf sorts the error of a failed Send.
func ProblemOf(err error) Problem {
	var refusal *Error
	if !errors.As(err, &refusal) {
		return ProblemPassing
	}
	switch {
	case stoppedCodes[refusal.Code]:
		return ProblemStopped
	case numberCodes[refusal.Code]:
		return ProblemNumber
	case accountCodes[refusal.Code], refusal.Status == http.StatusUnauthorized, refusal.Status == http.StatusForbidden, refusal.Status == http.StatusNotFound:
		return ProblemAccount
	case refusal.Status >= 500, refusal.Status == http.StatusTooManyRequests:
		return ProblemPassing
	}
	return ProblemRefused
}

// Reasons a text was not sent, as the person who wrote it reads them.
const (
	ReasonStopped     = "This number answered STOP, so it gets no more texts."
	ReasonNumber      = "This phone number cannot get text messages."
	ReasonAccount     = "Twilio refused the company's account or sender. Check it in Settings, Text messages."
	ReasonRefused     = "Twilio refused this text."
	ReasonUnreachable = "Twilio could not be reached."
)

// Reason says in plain words why a Send failed.
func Reason(err error) string {
	switch ProblemOf(err) {
	case ProblemStopped:
		return ReasonStopped
	case ProblemNumber:
		return ReasonNumber
	case ProblemAccount:
		return ReasonAccount
	case ProblemRefused:
		return ReasonRefused
	}
	return ReasonUnreachable
}
