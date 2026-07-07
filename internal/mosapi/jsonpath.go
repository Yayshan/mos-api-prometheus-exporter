package mosapi

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type pathIndex struct {
	idx      int
	wildcard bool
}

func ResolvePath(root any, path string) (any, error) {
	if path == "" || path == "." {
		return root, nil
	}

	current := root
	parts := strings.Split(path, ".")
	for _, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}

		name, indexes := splitIndexes(part)
		if name != "" {
			resolved, err := resolveField(current, name)
			if err != nil {
				return nil, err
			}
			current = resolved
		}

		for _, index := range indexes {
			arr, ok := current.([]any)
			if !ok {
				return nil, fmt.Errorf("index access: expected array, got %T", current)
			}
			if index.wildcard {
				current = arr
				continue
			}
			if index.idx < 0 || index.idx >= len(arr) {
				return nil, fmt.Errorf("index %d out of range", index.idx)
			}
			current = arr[index.idx]
		}
	}

	return current, nil
}

func resolveField(current any, name string) (any, error) {
	if arr, ok := current.([]any); ok {
		flattened := make([]any, 0)
		for _, item := range arr {
			obj, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("segment %q: expected object in array, got %T", name, item)
			}
			value, found := obj[name]
			if !found {
				return nil, fmt.Errorf("segment %q not found", name)
			}
			if nested, ok := value.([]any); ok {
				flattened = append(flattened, nested...)
			} else {
				flattened = append(flattened, value)
			}
		}
		return flattened, nil
	}

	obj, ok := current.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("segment %q: expected object, got %T", name, current)
	}
	value, found := obj[name]
	if !found {
		return nil, fmt.Errorf("segment %q not found", name)
	}
	return value, nil
}

func splitIndexes(part string) (string, []pathIndex) {
	name := part
	var indexes []pathIndex
	for {
		open := strings.Index(name, "[")
		if open == -1 {
			break
		}
		close := strings.Index(name[open:], "]")
		if close == -1 {
			break
		}
		close += open
		rawIndex := strings.TrimSpace(name[open+1 : close])
		if rawIndex == "*" {
			indexes = append(indexes, pathIndex{wildcard: true})
			name = name[:open] + name[close+1:]
			continue
		}
		idx, err := strconv.Atoi(rawIndex)
		if err != nil {
			break
		}
		indexes = append(indexes, pathIndex{idx: idx})
		name = name[:open] + name[close+1:]
	}
	return name, indexes
}

func ToFloat64(v any) (float64, error) {
	switch n := v.(type) {
	case float64:
		return n, nil
	case float32:
		return float64(n), nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case int32:
		return float64(n), nil
	case uint:
		return float64(n), nil
	case uint64:
		return float64(n), nil
	case uint32:
		return float64(n), nil
	case json.Number:
		parsed, err := n.Float64()
		if err != nil {
			return 0, fmt.Errorf("parse json.Number %q: %w", n.String(), err)
		}
		return parsed, nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return 0, fmt.Errorf("parse float %q: %w", n, err)
		}
		return parsed, nil
	case bool:
		if n {
			return 1, nil
		}
		return 0, nil
	default:
		return 0, fmt.Errorf("unsupported number type %T", v)
	}
}

func ToString(v any) string {
	switch s := v.(type) {
	case nil:
		return ""
	case string:
		return s
	case fmt.Stringer:
		return s.String()
	default:
		return fmt.Sprintf("%v", v)
	}
}
