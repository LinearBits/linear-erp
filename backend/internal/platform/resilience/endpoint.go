package resilience

import "fmt"

// EndpointError returns err, or an error when the HTTP status is a server
// failure. Statuses below 500 are success.
func EndpointError(err error, statusCode int) error {
	if err != nil {
		return err
	}
	if statusCode >= 500 {
		return fmt.Errorf("endpoint returned status %d", statusCode)
	}
	return nil
}
