package core

// JSONValue represents data that can be encoded as JSON. Tool arguments,
// provider diagnostics, and tool metadata use this portable shape.
type JSONValue = any

// JSONObject is a JSON object with string keys.
type JSONObject map[string]JSONValue
