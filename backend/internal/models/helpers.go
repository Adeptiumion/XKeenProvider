package models

import "strconv"

// atoi — int без ошибок (для данных из вывода команд и JSON).
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// deepCopyMap — рекурсивная копия JSON-объекта.
func deepCopyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = deepCopyValue(v)
	}
	return dst
}

// deepCopyValue — копия произвольного JSON-значения.
func deepCopyValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return deepCopyMap(t)
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = deepCopyValue(t[i])
		}
		return out
	default:
		return v
	}
}
