package mods

import "encoding/json"

func parseJSONObject(s string) (ModJSON, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, err
	}
	return m, nil
}
