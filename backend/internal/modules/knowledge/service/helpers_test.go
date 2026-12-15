package service

func convID(v any) string {
	id, _ := v.(string)
	return id
}
