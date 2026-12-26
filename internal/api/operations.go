package api

import "sort"

func operationNames() []string {
	out := make([]string, 0, len(permissions))
	for name := range permissions {
		if name != "events.subscribe" {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}
