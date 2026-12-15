package pagination

// Int32Page clamps page to int32 range. Non-positive values return 0.
func Int32Page(page int) int32 {
	if page <= 0 {
		return 0
	}
	const maxInt32 = int(^uint32(0) >> 1)
	if page > maxInt32 {
		page = maxInt32
	}
	//nolint:gosec // page is clamped to int32 max above.
	return int32(page)
}

// Int32Offset converts page/size to offset and clamps to int32 range.
func Int32Offset(page, size int) int32 {
	if page <= 1 || size <= 0 {
		return 0
	}
	const maxInt32 = int64(^uint32(0) >> 1)
	p := int64(Int32Page(page))
	s := int64(Int32Size(size))
	offset := (p - 1) * s
	if offset > maxInt32 {
		offset = maxInt32
	}
	//nolint:gosec // offset is clamped to int32 max above.
	return int32(offset)
}

// Int32Size clamps size to int32 range. Non-positive values return 0.
func Int32Size(size int) int32 {
	if size <= 0 {
		return 0
	}
	const maxInt32 = int(^uint32(0) >> 1)
	if size > maxInt32 {
		size = maxInt32
	}
	//nolint:gosec // size is clamped to int32 max above.
	return int32(size)
}
