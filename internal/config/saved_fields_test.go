package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// Undoing an update does not bring the settings file back, and a Seed refuses one with a
// field that it does not know. It ignores such a field only in a file of a later format
// that names its own in readable_from. So whoever adds a field raises ConfigVersion,
// has Marshal write readable_from, and gives the new format a list of its own here.
func TestTheSettingsHaveTheFieldsOfTheirFormat(t *testing.T) {
	t.Parallel()
	list, err := os.ReadFile(filepath.Join("testdata", fmt.Sprintf("fields-of-format-%d.txt", config.ConfigVersion)))
	require.NoError(t, err)
	fields := jsonFields(reflect.TypeFor[config.Config](), "")
	slices.Sort(fields)
	require.Equal(t, strings.Fields(string(list)), slices.Compact(fields), "see the comment of this test")
}

// jsonFields is the path of every field that t has in JSON.
func jsonFields(t reflect.Type, at string) []string {
	if slices.Contains([]reflect.Kind{reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map}, t.Kind()) {
		return jsonFields(t.Elem(), at)
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	var fields []string
	for field := range t.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		switch {
		case name == "-" || !field.IsExported():
			continue
		case name == "" && field.Anonymous:
			fields = append(fields, jsonFields(field.Type, at)...)
			continue
		case name == "":
			name = field.Name
		}
		fields = append(fields, at+name)
		fields = append(fields, jsonFields(field.Type, at+name+".")...)
	}
	return fields
}
