package customerrecords

import (
	"strconv"

	"go.laravel.com/web"
)

func RestoreValues(r *web.Request, prefix string, values map[string]string) map[string]string {
	for field := range values {
		if previous, ok := r.Session().OldInput(prefix + field); ok {
			values[field], _ = previous.(string)
		}
	}
	return values
}

func FormRevision(r *web.Request, current *int64) *int64 {
	value, present := r.Session().OldInput("revision")
	if !present {
		return current
	}
	switch value := value.(type) {
	case nil:
		return nil
	case string:
		if value == "" {
			return nil
		}
		if revision, err := strconv.ParseInt(value, 10, 64); err == nil {
			return &revision
		}
	case float64:
		if revision := int64(value); float64(revision) == value {
			return &revision
		}
	}
	return current
}

func OldCheckbox(r *web.Request, field string) bool {
	value, _ := r.Session().OldInput(field)
	return value == true || value == "true"
}
