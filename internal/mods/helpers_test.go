package mods

func parseJSONObject(s string) (*ModJSON, error) {
	return parseModJSON([]byte(s))
}
