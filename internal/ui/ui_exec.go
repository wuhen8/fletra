package ui

func valueOrDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
