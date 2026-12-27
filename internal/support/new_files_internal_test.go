package support

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The name was free when the archive was read. A file that has got it since stays.
func TestANewFileNeverReplacesOne(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	defer root.Close()
	path := filepath.Join(dir, "taken")
	require.NoError(t, os.WriteFile(path, []byte("somebody's"), 0o600))

	var files newFiles
	require.ErrorIs(t, files.write(root, "taken", strings.NewReader("restored")), fs.ErrExist)
	files.abort()
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "somebody's", string(got))
}
