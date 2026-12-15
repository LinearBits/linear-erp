package erp

import "github.com/LinearBits/linear-erp/internal/suites"

// SuiteSearchPath is the search_path ERP sessions need: public, then every
// domain suite's schema. A host sharing its pool with the embedded ERP sets it
// on that pool (Linear Pad: database.DefaultSearchPath).
func SuiteSearchPath() string { return suites.SearchPath() }
