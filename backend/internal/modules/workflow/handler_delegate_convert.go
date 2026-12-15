package workflow

import (
	"context"
	"encoding/json"
)

func wireSlice[From, To any](fn func(context.Context) ([]From, error)) func(context.Context) ([]To, error) {
	return func(ctx context.Context) ([]To, error) {
		return convertSlice[From, To](fn(ctx))
	}
}

func convertSlice[From, To any](items []From, err error) ([]To, error) {
	if err != nil {
		return nil, err
	}
	if items == nil {
		return nil, nil
	}
	b, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	var out []To
	return out, json.Unmarshal(b, &out)
}

func convertPtr[From, To any](item *From, err error) (*To, error) {
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, nil
	}
	b, err := json.Marshal(item)
	if err != nil {
		return nil, err
	}
	var out To
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
