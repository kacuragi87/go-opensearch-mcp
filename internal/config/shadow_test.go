package config

import (
	"reflect"
	"testing"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
)

// TestShadowParity verifies that openSearchShadow mirrors client.Config field-for-field.
// A rename or new field in client.Config without a corresponding update in openSearchShadow
// would silently drop the TOML key or fail to decode it, breaking the config layer.
func TestShadowParity(t *testing.T) {
	clientType := reflect.TypeOf(client.Config{})
	shadowType := reflect.TypeOf(openSearchShadow{})

	// Collect field names + toml tags from client.Config.
	clientFields := make(map[string]string)
	for i := 0; i < clientType.NumField(); i++ {
		field := clientType.Field(i)
		tag := field.Tag.Get("toml")
		if tag == "" || tag == "-" {
			continue // unexported or explicitly ignored
		}
		clientFields[field.Name] = tag
	}

	// Collect field names + toml tags from openSearchShadow.
	shadowFields := make(map[string]string)
	for i := 0; i < shadowType.NumField(); i++ {
		field := shadowType.Field(i)
		tag := field.Tag.Get("toml")
		if tag == "" || tag == "-" {
			continue
		}
		shadowFields[field.Name] = tag
	}

	// Every client.Config field must exist in openSearchShadow with the same tag.
	for name, tag := range clientFields {
		shadowTag, ok := shadowFields[name]
		if !ok {
			t.Errorf("client.Config.%s (toml:%q) is missing from openSearchShadow", name, tag)
			continue
		}
		if shadowTag != tag {
			t.Errorf("client.Config.%s has tag %q but openSearchShadow.%s has tag %q", name, tag, name, shadowTag)
		}
	}

	// Every openSearchShadow field must exist in client.Config (no extra keys).
	for name := range shadowFields {
		if _, ok := clientFields[name]; !ok {
			t.Errorf("openSearchShadow.%s has no corresponding field in client.Config", name)
		}
	}
}
