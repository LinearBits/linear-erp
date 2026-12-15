package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeServerlessFunctionCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid fields", func(t *testing.T) {
		data := map[string]any{
			"name":        "Test Function",
			"script_body": "console.log('hello');",
			"active":      true,
			"company_id":  "company-1",
		}
		err := NormalizeServerlessFunctionCreate(ctx, data)
		assert.NoError(t, err)
		assert.Equal(t, "Test Function", data["name"])
		assert.Equal(t, "console.log('hello');", data["script_body"])
		assert.Equal(t, false, data["active"], "new scripts are always created unpublished")
		assert.NotContains(t, data, "company_id")
	})

	t.Run("defaults active to false (explicit publish required)", func(t *testing.T) {
		data := map[string]any{
			"name":        "Test Function",
			"script_body": "console.log('hello');",
		}
		err := NormalizeServerlessFunctionCreate(ctx, data)
		assert.NoError(t, err)
		assert.Equal(t, false, data["active"])
	})

	t.Run("missing name", func(t *testing.T) {
		data := map[string]any{
			"script_body": "console.log('hello');",
		}
		err := NormalizeServerlessFunctionCreate(ctx, data)
		assert.Error(t, err)
	})

	t.Run("missing script_body", func(t *testing.T) {
		data := map[string]any{
			"name": "Test Function",
		}
		err := NormalizeServerlessFunctionCreate(ctx, data)
		assert.Error(t, err)
	})

	t.Run("invalid active boolean string", func(t *testing.T) {
		data := map[string]any{
			"name":        "Test Function",
			"script_body": "console.log('hello');",
			"active":      "not-a-bool",
		}
		err := NormalizeServerlessFunctionCreate(ctx, data)
		assert.Error(t, err)
	})
}

func TestNormalizeServerlessFunctionUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("partial active update", func(t *testing.T) {
		data := map[string]any{"active": "false", "company_id": "company-1"}
		err := NormalizeServerlessFunctionUpdate(ctx, data)
		assert.NoError(t, err)
		assert.Equal(t, false, data["active"])
		assert.NotContains(t, data, "company_id")
		_, hasName := data["name"]
		assert.False(t, hasName)
	})

	t.Run("blank script body when supplied", func(t *testing.T) {
		data := map[string]any{"script_body": " "}
		err := NormalizeServerlessFunctionUpdate(ctx, data)
		assert.Error(t, err)
	})
}
