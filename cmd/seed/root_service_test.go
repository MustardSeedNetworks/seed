// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// TestDaemonPathsNameEverySource fails when the daemon gains a flag, an
// environment variable or a config field that may say where a file is. If root
// would use that file, add it to daemonPaths and to
// TestRootCommandsServeOnlyRootsInstall. Then list the source here.
func TestDaemonPathsNameEverySource(t *testing.T) {
	t.Parallel()

	t.Run("flags", func(t *testing.T) {
		t.Parallel()
		state := newCLIState()
		initCommands(state)
		root := state.rootCmd
		serve, _, err := root.Find([]string{"serve"})
		require.NoError(t, err)
		var flags []string
		for _, set := range []*pflag.FlagSet{root.Flags(), root.PersistentFlags(), serve.Flags()} {
			set.VisitAll(func(flag *pflag.Flag) { flags = append(flags, flag.Name) })
		}
		assert.Equal(t, []string{
			"cert-dir", "config", "data-dir", "interface-policy-file",
			"trusted-proxies", // addresses
		}, sortedSet(flags))
	})

	t.Run("config", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, []string{
			"database.path", "logging.file", "networkDiscovery.oui_file_path",
			"server.cert_file", "server.key_file",
		}, sortedSet(pathFields(reflect.TypeFor[config.Config](), "")))
	})

	t.Run("environment", func(t *testing.T) {
		t.Parallel()
		saysWhereFilesAre := []string{
			`os.Getenv("HOME")`,
			`os.UserHomeDir()`,
			`os.UserCacheDir()`,
			`os.UserConfigDir()`, // the install and uninstall commands
			`os.Getenv(envVar)`,  // in the two helpers whose calls follow
			"knownFolder(windows.FOLDERID_ProgramData, \"ProgramData\", `C:\\ProgramData`)",
			"knownFolder(windows.FOLDERID_ProgramFiles, \"ProgramFiles\", `C:\\Program Files`)",
			// For an account that is not root.
			`xdgDir("XDG_CACHE_HOME", homeDir, ".cache")`,
			`xdgDir("XDG_CONFIG_HOME", homeDir, ".config")`,
			`xdgDir("XDG_DATA_HOME", homeDir, ".local", "share")`,
			`xdgDir("XDG_STATE_HOME", homeDir, ".local", "state")`,
			`os.Getenv("SEED_CONFIG_PATH")`,
			`os.Getenv("SEED_TLS_CERT_FILE")`,
			`os.Getenv("SEED_TLS_KEY_FILE")`,
			// The same three, where a command follows the Windows service.
			`os.Getenv(configPathEnv)`, `os.Getenv(certFileEnv)`, `os.Getenv(keyFileEnv)`,
		}
		saysSomethingElse := []string{
			`os.Getenv("INVOCATION_ID")`, `os.Getenv("NOTIFY_SOCKET")`, `os.Getenv("XPC_SERVICE_NAME")`,
			`os.Getenv("SEED_HTTPS_PORT")`, `os.Getenv(httpsPortEnv)`, `os.Getenv("SEED_PUBLIC_ORIGIN")`,
			`os.Getenv("SEED_FLOW_BIND")`, `os.Getenv("SEED_SNMP_TRAP_BIND")`, `os.Getenv("SEED_SYSLOG_BIND")`,
			`os.Getenv("SEED_MICROBURST_IFACE")`, `os.Getenv("SEED_VOIP_IFACE")`,
			`os.Getenv(dekEnvVar)`, `os.Getenv(keyringEnv)`, // the key itself
			`os.Getenv(hibpEnvEnable)`, `os.Getenv(loginMaxAttemptsEnv)`,
			`os.LookupEnv(name)`, // names of settings that are gone
			`os.Environ()`,       // passed on to the system's network commands
		}
		assert.Equal(t, sortedSet(slices.Concat(saysWhereFilesAre, saysSomethingElse)),
			sortedSet(environmentReads(t)))
	})
}

func sortedSet(names []string) []string {
	slices.Sort(names)
	return slices.Compact(names)
}

// pathFields lists the fields of a config section, at any depth, that hold text
// and whose name says file, path or directory.
func pathFields(section reflect.Type, prefix string) []string {
	var found []string
	for field := range section.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if !field.IsExported() || name == "" || name == "-" {
			continue
		}
		kind := field.Type
		for slices.Contains([]reflect.Kind{reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map}, kind.Kind()) {
			kind = kind.Elem()
		}
		if kind.Kind() == reflect.Struct {
			found = append(found, pathFields(kind, prefix+name+".")...)
			continue
		}
		saysPath := func(ending string) bool { return strings.HasSuffix(strings.ToLower(name), ending) }
		if kind.Kind() == reflect.String && slices.ContainsFunc([]string{
			"file", "files", "path", "paths", "dir", "dirs", "directory", "directories", "folder", "folders",
		}, saysPath) {
			found = append(found, prefix+name)
		}
	}
	return found
}

func TestPathFieldsFindsEveryShape(t *testing.T) {
	t.Parallel()
	type section struct {
		KeyPath string `json:"keyPath"`
	}
	type settings struct {
		Name      string             `json:"name"`
		CertFile  string             `json:"cert_file"`
		DataDir   *string            `json:"dataDir,omitempty"`
		Paths     []string           `json:"paths"`
		Pointer   *section           `json:"pointer"`
		List      []section          `json:"list"`
		Named     map[string]section `json:"named"`
		MaxFile   int                `json:"max_file"`
		NotStored string             `json:"-"`
	}
	assert.Equal(t, []string{
		"cert_file", "dataDir", "list.keyPath", "named.keyPath", "paths", "pointer.keyPath",
	}, sortedSet(pathFields(reflect.TypeFor[settings](), "")))
}

// environmentReads lists each call in the product's code that asks the
// environment, as it is written there. The two helpers that take the name of a
// variable count as such calls, so each name shows.
func environmentReads(t *testing.T) []string {
	t.Helper()
	asks := []string{
		"os.Getenv", "os.LookupEnv", "os.Environ", "os.ExpandEnv", "os.Expand", "syscall.Getenv",
		"os.UserHomeDir", "os.UserCacheDir", "os.UserConfigDir", "xdgDir", "knownFolder",
	}
	var found []string
	for _, tree := range []string{".", "../../internal"} {
		require.NoError(t, filepath.WalkDir(tree, func(path string, entry fs.DirEntry, err error) error {
			// testutil only holds helpers of tests: the program has none of it.
			if entry != nil && entry.IsDir() && (entry.Name() == "testdata" || entry.Name() == "testutil") {
				return filepath.SkipDir
			}
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok && slices.Contains(asks, types.ExprString(call.Fun)) {
					found = append(found, types.ExprString(call))
				}
				return true
			})
			return nil
		}))
	}
	return found
}
