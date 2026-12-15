// Command script-runner runs one tenant script for the API in its own
// process (see scripting.RunnerMain), so a script that exhausts memory ends
// this process instead of the API.
package main

import (
	"os"

	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

func main() {
	os.Exit(scripting.RunnerMain())
}
