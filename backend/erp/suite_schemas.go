package erp

import "github.com/LinearBits/linear-erp/internal/suites"

// SuiteSearchPath is the search_path ERP sessions need: erp first, then public.
// A host sharing its pool with the embedded ERP sets it on that pool
// (LinearBits Pad: database.DefaultSearchPath).
func SuiteSearchPath() string { return suites.SearchPath() }
