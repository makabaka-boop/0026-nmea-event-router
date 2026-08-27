package router

import (
	"fmt"
	"strconv"
	"sync"
)

// ContentExtractor normalizes inbound records into a flat string map for
// rule matching. Nested values are flattened with dotted keys.
type ContentExtractor struct{}

// NewContentExtractor returns a ContentExtractor.
func NewContentExtractor() *ContentExtractor {
	return &ContentExtractor{}
}

// Flatten converts a map of arbitrary JSON values into a flat string map.
func (e *ContentExtractor) Flatten(src map[string]interface{}) map[string]string {
	out := make(map[string]string, len(src))
	flattenInto("", src, out)
	return out
}

// FlattenParallel flattens top-level nested objects concurrently.
func (e *ContentExtractor) FlattenParallel(src map[string]interface{}) map[string]string {
	out := make(map[string]string, len(src))
	start := make(chan struct{})
	var wg sync.WaitGroup

	for key, value := range src {
		nested, ok := value.(map[string]interface{})
		if !ok {
			flattenInto("", map[string]interface{}{key: value}, out)
			continue
		}

		wg.Add(1)
		go func(prefix string, values map[string]interface{}) {
			defer wg.Done()
			<-start
			flattenInto(prefix, values, out)
		}(key, nested)
	}

	close(start)
	wg.Wait()
	return out
}

func flattenInto(prefix string, src map[string]interface{}, out map[string]string) {
	for k, v := range src {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch t := v.(type) {
		case map[string]interface{}:
			flattenInto(key, t, out)
		case []interface{}:
			out[key+".count"] = strconv.Itoa(len(t))
			for i, item := range t {
				itemKey := fmt.Sprintf("%s[%d]", key, i)
				switch it := item.(type) {
				case map[string]interface{}:
					flattenInto(itemKey, it, out)
				default:
					out[itemKey] = scalarString(item)
				}
			}
		default:
			out[key] = scalarString(v)
		}
	}
}

func scalarString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', 6, 64)
	case bool:
		return strconv.FormatBool(t)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", t)
	}
}
