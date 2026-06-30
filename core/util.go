package core

import (
	"encoding/json"
	"maps"
	"strings"
)

func cloneObject(in JSONObject) JSONObject {
	if in == nil {
		return nil
	}
	out := make(JSONObject, len(in))
	maps.Copy(out, in)
	return out
}

func stringifyJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(data)
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}
