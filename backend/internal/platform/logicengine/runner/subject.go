package runner

import "context"

// Subject is the record a decision is about.
type Subject struct {
	Entity string
	ID     string
}

type subjectKey struct{}

// ForRecord names the record the rule asked with ctx decides about, for a
// caller whose rule is not told it. The decision is found in that record's
// history. entity is spelled as the record's type is ("CashierSession").
func ForRecord(ctx context.Context, entity, id string) context.Context {
	return context.WithValue(ctx, subjectKey{}, Subject{Entity: entity, ID: id})
}

type onlyAskingKey struct{}

// OnlyAsking marks ctx as asking what a rule would say: nothing is done with
// the answer, so it is not a decision about any record and no record's history
// shows it.
func OnlyAsking(ctx context.Context) context.Context {
	return context.WithValue(ctx, onlyAskingKey{}, true)
}

// SubjectOf returns the record named by ForRecord, if any. decides is false
// when ctx is OnlyAsking.
func SubjectOf(ctx context.Context) (subject Subject, decides bool) {
	if asking, _ := ctx.Value(onlyAskingKey{}).(bool); asking {
		return Subject{}, false
	}
	subject, _ = ctx.Value(subjectKey{}).(Subject)
	return subject, true
}
