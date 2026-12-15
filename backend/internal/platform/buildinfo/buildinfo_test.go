package buildinfo

import "testing"

func TestGet(t *testing.T) {
	i := Get()
	if i.GoVersion == "" {
		t.Fatal("GoVersion")
	}
	_ = i.Version + i.Commit + i.BuildTime
}

func TestCommitSHA_Precedence(t *testing.T) {
	originalCommit := Commit
	Commit = "compiled"
	t.Cleanup(func() { Commit = originalCommit })

	t.Setenv("BUILD_SHA", "build")
	t.Setenv("RAILWAY_GIT_COMMIT_SHA", "railway")
	if got := CommitSHA(); got != "railway" {
		t.Fatalf("Railway deployment SHA precedence: got %q", got)
	}

	t.Setenv("RAILWAY_GIT_COMMIT_SHA", "")
	if got := CommitSHA(); got != "build" {
		t.Fatalf("BUILD_SHA fallback: got %q", got)
	}

	t.Setenv("BUILD_SHA", "")
	if got := CommitSHA(); got != "compiled" {
		t.Fatalf("compiled fallback: got %q", got)
	}
}
