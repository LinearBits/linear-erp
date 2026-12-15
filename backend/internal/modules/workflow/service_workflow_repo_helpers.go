package workflow

func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func cloneRepoSliceResult[T any, U any](items []T, err error) ([]U, error) {
	out, cErr := cloneSliceViaJSON[T, U](items)
	return out, firstErr(err, cErr)
}

func cloneRepoPtrResult[T any, U any](item *T, err error) (*U, error) {
	if err != nil {
		return nil, err
	}
	return clonePtrViaJSON[T, U](item)
}
