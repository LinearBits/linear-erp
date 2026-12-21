package service

import (
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestRefusalNoteReadsAsASentence(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{apperr.Forbidden("only the employee's manager or HR can review this leave request"), "Only the employee's manager or HR can review this leave request."},
		{apperr.Forbidden("You already approved this stage. It needs another approver."), "You already approved this stage. It needs another approver."},
		{errors.New("connection reset"), ""},
	} {
		if got := refusalNote(tc.err); got != tc.want {
			t.Errorf("refusalNote(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}
