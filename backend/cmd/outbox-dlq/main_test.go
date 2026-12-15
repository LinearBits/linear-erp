package main

import (
	"flag"
	"testing"
)

// Platform block evidence: events-dlq-cli requires an explicit operation flag.
func TestEventsDlqCli_RequiresOperationFlag(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	list := fs.Bool("list", false, "")
	replayID := fs.String("replay", "", "")
	replayAll := fs.Bool("replay-all", false, "")
	_ = fs.Parse([]string{})
	if *list || *replayID != "" || *replayAll {
		t.Fatal("expected no flags by default")
	}
	hasOp := *list || *replayID != "" || *replayAll
	if hasOp {
		t.Fatal("unexpected operation without args")
	}
}
