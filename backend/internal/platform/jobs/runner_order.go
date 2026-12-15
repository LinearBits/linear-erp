package jobs

import "sort"

func sortJobSpecs(specs []jobSpec) {
	sort.Slice(specs, func(i, j int) bool {
		if specs[i].critical != specs[j].critical {
			return specs[i].critical
		}
		return specs[i].name < specs[j].name
	})
}
