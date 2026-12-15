package service

import (
	"reflect"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// roundStatementAmounts rounds every amount of a statement (a pointer to its
// response) to the ledger's precision. The ledger holds whole minor units,
// but summing them as floats leaves binary noise (216915.74999999997) that a
// reader, an export or an equality check would otherwise see.
func roundStatementAmounts(statement any) {
	roundFloats(reflect.ValueOf(statement))
}

func roundFloats(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			roundFloats(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				roundFloats(v.Field(i))
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			roundFloats(v.Index(i))
		}
	case reflect.Float64, reflect.Float32:
		if v.CanSet() {
			v.SetFloat(money.Round(v.Float(), money.MaxDecimals))
		}
	}
}
