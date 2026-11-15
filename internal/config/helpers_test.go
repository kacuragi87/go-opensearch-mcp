package config

import "slices"

// equalSlices keeps the table assertions readable: the tests compare decoded
// lists against literals, and a nil/empty distinction is not what they check.
func equalSlices(a, b []string) bool {
	return slices.Equal(a, b)
}
