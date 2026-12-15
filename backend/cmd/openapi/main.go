// Command openapi writes docs/routes.json and docs/openapi-metadata.json.
//
//	go run ./cmd/openapi routes
//	go run ./cmd/openapi metadata
package main

import (
	"fmt"
	"os"

	"github.com/LinearBits/linear-erp/internal/platform/app"
)

func main() {
	if len(os.Args) != 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "routes":
		n, err := app.WriteRoutesFile()
		if err != nil {
			fmt.Fprintf(os.Stderr, "openapi routes: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Wrote %d routes to docs/routes.json\n", n)
	case "metadata":
		if err := app.WriteOpenAPIMetadataFile(); err != nil {
			fmt.Fprintf(os.Stderr, "openapi metadata: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Wrote docs/openapi-metadata.json")
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: openapi <routes|metadata>")
}
