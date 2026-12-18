package image

import "slices"

func matchInArray(arr []string, value string) bool {
	return slices.Contains(arr, value)
}

func mapKeys(mapping map[string][]string) []string {
	mk := make([]string, len(mapping))

	i := 0

	for k, _ := range mapping {
		mk[i] = k
		i++
	}

	return mk
}
