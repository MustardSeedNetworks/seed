package support

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/seed/internal/fsutil"
)

// Backup archive entries. The archive never carries a path from the machine
// that wrote it: each entry names a role, and restore maps the role to a
// destination under the layout of the machine reading it. That is what makes a
// hostile or corrupted archive unable to land a file anywhere unexpected.
const (
	EntryConfig      = "config/seed.json"
	EntryKeyring     = "config/credential.key"
	EntryDatabase    = "data/seed.db"
	EntryDatabaseWAL = "data/seed.db-wal"
	EntryDatabaseSHM = "data/seed.db-shm"
	EntryCertificate = "certs/server.crt"
	EntryKey         = "certs/server.key"

	// ManifestEntry is the archive's first entry: format version and contents.
	ManifestEntry = "backup.json"
)

const (
	manifestVersion = 1
	// maxManifestBytes bounds the manifest decode; a real one is a few lines.
	maxManifestBytes = 1 << 20
	dirMode          = 0o700
	privateMode      = 0o600
	publicCertMode   = 0o644
)

// MaxSetAside is how many settings files that were set aside a backup carries.
const MaxSetAside = 100

// Restore caps: the manifest, one entry per role and the files set aside, none over
// 64 GiB (the database is the only large one).
const (
	maxEntries    = 8 + MaxSetAside
	maxEntryBytes = 64 << 30
	maxTotalBytes = 2 * maxEntryBytes
)

func archiveLimits() supportbundle.Limits {
	return supportbundle.Limits{Entries: maxEntries, EntryBytes: maxEntryBytes, TotalBytes: maxTotalBytes}
}

// knownEntry reports whether name is a role a backup carries.
func knownEntry(name string) bool {
	switch name {
	case EntryConfig, EntryKeyring, EntryDatabase, EntryDatabaseWAL, EntryDatabaseSHM,
		EntryCertificate, EntryKey:
		return true
	default:
		return setAsideSuffix(name) != ""
	}
}

// setAsidePattern is what fileformat adds to the name of a file that it sets aside.
var setAsidePattern = regexp.MustCompile(`^` + regexp.QuoteMeta(fileformat.UnreadMark) + `\d{8}T\d{6}Z(-\d{1,6})?$`)

// SetAsideMember is the backup's member for path, a settings file that was set aside
// from the one at configPath.
func SetAsideMember(configPath, path string) (Member, bool) {
	suffix, beside := strings.CutPrefix(path, configPath)
	return Member{Entry: EntryConfig + suffix, Path: path}, beside && setAsidePattern.MatchString(suffix)
}

// setAsideSuffix is what the entry name adds to [EntryConfig], or "" when it is no
// settings file that was set aside.
func setAsideSuffix(name string) string {
	suffix, _ := strings.CutPrefix(name, EntryConfig)
	if !setAsidePattern.MatchString(suffix) {
		return ""
	}
	return suffix
}

// besideConfig is where a settings file that was set aside goes: beside the settings
// file under its own name, unless that name is taken. It may be another file there, and
// nobody would look for it in the state before the restore.
func besideConfig(entry string, config Target) (Target, error) {
	target := Target{Entry: entry}
	if config.Path == "" {
		return target, nil // [Extract] installs nothing
	}
	target.Path = config.Path + setAsideSuffix(entry)
	_, err := os.Lstat(target.Path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return target, fmt.Errorf("inspect %s: %w", target.Path, err)
	}
	target.Skip = err == nil
	return target, nil
}

// Member is one file to carry in a backup.
type Member struct {
	Entry string
	Path  string
}

// Target is where one archive entry lands on restore. RemoveIfAbsent deletes
// the destination when the archive has no such entry: a restored database must
// not keep the old database's write-ahead log, which would replay onto it.
// Skip accepts the entry and leaves the destination alone; with RemoveIfAbsent
// it is removed as if the archive had none. From, when set, is
// the file to install in place of the archive's entry.
type Target struct {
	Entry          string
	Path           string
	RemoveIfAbsent bool
	Skip           bool
	From           string
}

type manifest struct {
	Version       int      `json:"version"`
	CreatedAt     string   `json:"createdAt"`
	Seed          string   `json:"seedVersion"`
	BeforeUpgrade bool     `json:"beforeUpgrade,omitempty"`
	Entries       []string `json:"entries"`
}

// Origin is what a backup's manifest says about where it came from.
type Origin struct {
	// SeedVersion is the version that wrote the archive.
	SeedVersion string
	// BeforeUpgrade marks the copy Seed makes of the previous version's
	// database, which is restored to go back to that version.
	BeforeUpgrade bool
}

// Backup writes members to w as a gzipped tar led by a manifest, through
// roots' archive writer. Every source is opened through an [os.Root] on
// its own directory and must be a regular file, so a link is refused rather
// than followed. The archive holds regular files only, never a directory
// entry.
func Backup(w io.Writer, members []Member, origin Origin, now time.Time) error {
	sorted := append([]Member(nil), members...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Entry < sorted[j].Entry })

	entries := make([]string, 0, len(sorted))
	for _, member := range sorted {
		if !knownEntry(member.Entry) {
			return fmt.Errorf("backup entry %q is not a known role", member.Entry)
		}
		entries = append(entries, member.Entry)
	}
	doc, err := json.MarshalIndent(manifest{
		Version:       manifestVersion,
		CreatedAt:     now.UTC().Format(time.RFC3339),
		Seed:          origin.SeedVersion,
		BeforeUpgrade: origin.BeforeUpgrade,
		Entries:       entries,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("render manifest: %w", err)
	}

	archive := supportbundle.NewBackup(w)
	if err = archive.Add(ManifestEntry, append(doc, '\n')); err != nil {
		return err
	}
	for _, member := range sorted {
		if err = addMember(archive, member); err != nil {
			return err
		}
	}
	return archive.Close()
}

func addMember(archive *supportbundle.Backup, member Member) error {
	root, base, err := fsutil.RootAt(member.Path)
	if err != nil {
		return fmt.Errorf("open %s: %w", member.Path, err)
	}
	defer func() { _ = root.Close() }()
	return archive.AddFile(member.Entry, root, base)
}

// Restore reads the whole archive and checks it, then stages every entry
// beside its destination, then replaces them as one change. Nothing live is
// written until every entry has been read to its end and passed the checks,
// so a truncated, corrupt or hostile archive leaves the install exactly as it
// was. beforeInstall runs after staging and before the first live change,
// which is where a caller keeps a copy of what is about to be replaced; its
// error aborts the restore. keyTrust is what the daemon checks its TLS key
// with: on Windows it replaces the pair when anyone else can read the key. It
// returns the entries it restored.
func Restore(
	src io.ReadSeeker, targets []Target, keyTrust securedir.Options, beforeInstall func() error,
) ([]string, error) {
	byEntry := make(map[string]Target, len(targets))
	for _, target := range targets {
		byEntry[target.Entry] = target
	}
	present, _, err := validate(src, byEntry)
	if err != nil {
		return nil, err
	}
	if _, seekErr := src.Seek(0, io.SeekStart); seekErr != nil {
		return nil, fmt.Errorf("rewind archive: %w", seekErr)
	}

	dirs := targetDirs{}
	defer dirs.close()
	var swap supportbundle.Swap
	defer swap.Abort()
	var beside newFiles
	defer beside.abort()
	if err = stage(src, byEntry, dirs, &swap, &beside, keyTrust); err != nil {
		return nil, err
	}
	targets = slices.Clone(targets)
	for _, entry := range slices.Sorted(maps.Keys(present)) {
		if setAsideSuffix(entry) != "" {
			targets = append(targets, byEntry[entry])
		}
	}
	restored := make([]string, 0, len(present))
	for _, target := range targets {
		if present[target.Entry] {
			restored = append(restored, target.Entry)
			continue
		}
		if !target.RemoveIfAbsent {
			continue
		}
		root, base, openErr := dirs.open(target.Path)
		if openErr != nil {
			return nil, openErr
		}
		if err = swap.Remove(root, base); err != nil {
			return nil, err
		}
	}
	if beforeInstall != nil {
		if hookErr := beforeInstall(); hookErr != nil {
			return nil, fmt.Errorf("before restoring: %w", hookErr)
		}
	}
	if err = swap.Commit(); err != nil {
		return nil, err
	}
	beside = nil
	return restored, nil
}

// Extracted is an archive's contents on disk.
type Extracted struct {
	Origin

	// Files is each file's path by entry.
	Files map[string]string

	// SetAside names the archive's settings files that were set aside. They are not in dir.
	SetAside []string
}

// Extract checks the whole archive as [Restore] does and writes its config,
// credential key and database, with the database's write-ahead log, into dir,
// which only the caller may read.
func Extract(src io.ReadSeeker, dir string) (Extracted, error) {
	targets := make(map[string]Target)
	for _, entry := range []string{
		EntryConfig, EntryKeyring, EntryDatabase, EntryDatabaseWAL, EntryDatabaseSHM, EntryCertificate, EntryKey,
	} {
		targets[entry] = Target{Entry: entry}
	}
	present, doc, err := validate(src, targets)
	if err != nil {
		return Extracted{}, err
	}
	aside := slices.DeleteFunc(slices.Sorted(maps.Keys(present)), func(entry string) bool {
		return setAsideSuffix(entry) == ""
	})
	if _, err = src.Seek(0, io.SeekStart); err != nil {
		return Extracted{}, fmt.Errorf("rewind archive: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Extracted{}, err
	}
	defer func() { _ = root.Close() }()
	files := make(map[string]string)
	err = supportbundle.Read(src, archiveLimits(), func(e supportbundle.Entry) error {
		switch e.Name {
		case EntryConfig, EntryKeyring, EntryDatabase, EntryDatabaseWAL:
		default:
			return nil
		}
		name := path.Base(e.Name)
		file, openErr := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateMode)
		if openErr != nil {
			return openErr
		}
		_, copyErr := io.Copy(file, e.Body)
		files[e.Name] = filepath.Join(dir, name)
		return errors.Join(copyErr, file.Close())
	})
	if err != nil {
		return Extracted{}, err
	}
	return Extracted{SeedVersion: doc.Seed, BeforeUpgrade: doc.BeforeUpgrade, Files: files, SetAside: aside}, nil
}

// validate reads every entry to its end, checking it is a known role this
// install restores, led by a manifest seed can read, and returns the roles
// the archive carries, with its manifest. roots' reader refuses anything but a regular
// file, an unsafe or duplicate name, oversized entries and a corrupt archive. It adds
// the settings files that were set aside to targets.
func validate(src io.Reader, targets map[string]Target) (map[string]bool, manifest, error) {
	var doc manifest
	present, held := make(map[string]bool), make(map[string]bool)
	sawManifest := false
	err := supportbundle.Read(src, archiveLimits(), func(e supportbundle.Entry) error {
		if e.Name == ManifestEntry {
			sawManifest = true
			return readManifest(e.Body, &doc)
		}
		if !sawManifest {
			return fmt.Errorf("%w: %s must lead the archive", supportbundle.ErrArchive, ManifestEntry)
		}
		if setAsideSuffix(e.Name) != "" {
			beside, err := besideConfig(e.Name, targets[EntryConfig])
			if err != nil {
				return err
			}
			targets[e.Name] = beside
		}
		target, ok := targets[e.Name]
		if !ok || !knownEntry(e.Name) {
			return fmt.Errorf("%w: unexpected entry %q", supportbundle.ErrArchive, e.Name)
		}
		held[e.Name] = true
		if !target.Skip {
			present[e.Name] = true
		}
		return nil
	})
	if err != nil {
		return nil, doc, err
	}
	if !sawManifest {
		return nil, doc, fmt.Errorf("%w: no %s; this is not a seed backup", supportbundle.ErrArchive, ManifestEntry)
	}
	// One half beside the install's own other half is a pair that does not match.
	if held[EntryCertificate] != held[EntryKey] {
		return nil, doc, fmt.Errorf("%w: it holds only one of the TLS certificate and its key; "+
			"a backup holds both or neither", supportbundle.ErrArchive)
	}
	if len(present) == 0 {
		return nil, doc, fmt.Errorf("%w: the archive holds no files", supportbundle.ErrArchive)
	}
	return present, doc, nil
}

func readManifest(r io.Reader, doc *manifest) error {
	if err := json.NewDecoder(io.LimitReader(r, maxManifestBytes)).Decode(doc); err != nil {
		return fmt.Errorf("%w: unreadable %s: %w", supportbundle.ErrArchive, ManifestEntry, err)
	}
	if doc.Version != manifestVersion {
		return fmt.Errorf("%w: backup format %d is not supported (want %d)",
			supportbundle.ErrArchive, doc.Version, manifestVersion)
	}
	return nil
}

// stage writes every entry of the validated archive beside its destination.
// The certificate is world-readable, as the listener writes it; every other
// file is owner-only.
func stage(
	src io.Reader, targets map[string]Target, dirs targetDirs, swap *supportbundle.Swap, beside *newFiles,
	keyTrust securedir.Options,
) error {
	return supportbundle.Read(src, archiveLimits(), func(e supportbundle.Entry) error {
		if e.Name == ManifestEntry {
			return nil
		}
		target := targets[e.Name]
		if target.Skip {
			return nil
		}
		root, base, err := dirs.open(target.Path)
		if err != nil {
			return err
		}
		if setAsideSuffix(e.Name) != "" {
			return beside.write(root, base, e.Body)
		}
		if e.Name == EntryKey {
			return swap.WriteKey(root, base, e.Body, keyTrust)
		}
		mode := fs.FileMode(privateMode)
		if e.Name == EntryCertificate {
			mode = publicCertMode
		}
		if target.From == "" {
			return swap.Write(root, base, e.Body, mode)
		}
		file, err := os.Open(target.From)
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		return swap.Write(root, base, file, mode)
	})
}

// newFiles are files that a restore adds and that replace nothing, so they need no swap:
// its rename would go over a file that got the name in the meantime.
type newFiles []func()

func (n *newFiles) write(dir *os.Root, name string, body io.Reader) error {
	owner, err := dir.Stat(".")
	if err != nil {
		return err
	}
	file, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateMode)
	if err != nil {
		return fmt.Errorf("restore %s: %w", name, err)
	}
	*n = append(*n, func() { _ = dir.Remove(name) })
	_, err = io.Copy(file, body)
	if err == nil {
		err = fsutil.GiveToOwnerOf(file, owner)
	}
	if err == nil {
		err = file.Sync()
	}
	if err = cmp.Or(err, file.Close()); err != nil {
		return fmt.Errorf("restore %s: %w", name, err)
	}
	return nil
}

func (n *newFiles) abort() {
	for _, remove := range *n {
		remove()
	}
}

// targetDirs holds one [os.Root] per destination directory, shared by every
// target in it, open until the swap is finished.
type targetDirs map[string]*os.Root

// open returns the root on p's directory and p's base name, creating the
// directory when it does not exist yet (a fresh host has no certs/). The
// directory is refused if it is a link, which is how a planted certs/ or data/
// would redirect a restore; roots' swap refuses a link at the file.
func (d targetDirs) open(p string) (*os.Root, string, error) {
	dir := filepath.Dir(p)
	if root, ok := d[dir]; ok {
		return root, filepath.Base(p), nil
	}
	if err := ensureDir(dir); err != nil {
		return nil, "", fmt.Errorf("prepare %s: %w", p, err)
	}
	if err := refuseLinkedDir(dir); err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", fmt.Errorf("prepare %s: %w", p, err)
	}
	d[dir] = root
	return root, filepath.Base(p), nil
}

func (d targetDirs) close() {
	for _, root := range d {
		_ = root.Close()
	}
}

// refuseLinkedDir refuses a target directory that is itself a link, which is
// how a planted certs/ or data/ would redirect a restore. It looks the
// directory up through its own parent so the lookup cannot follow it.
func refuseLinkedDir(dir string) error {
	parent := filepath.Dir(dir)
	if parent == dir {
		return nil
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return fmt.Errorf("open %s: %w", parent, err)
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(filepath.Base(dir))
	if err != nil {
		return fmt.Errorf("inspect %s: %w", dir, err)
	}
	if info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return fmt.Errorf("%w %s: the directory is a link", supportbundle.ErrUnsafeTarget, dir)
	}
	return nil
}

// ensureDir creates dir through an [os.Root] on its nearest existing ancestor,
// so the creation cannot be redirected by a symlink inside the new part.
func ensureDir(dir string) error {
	ancestor := dir
	var missing []string
	for {
		if _, err := os.Stat(ancestor); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return fmt.Errorf("no existing ancestor of %s", dir)
		}
		missing = append([]string{filepath.Base(ancestor)}, missing...)
		ancestor = parent
	}
	if len(missing) == 0 {
		return nil
	}
	root, err := os.OpenRoot(ancestor)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return root.MkdirAll(filepath.Join(missing...), dirMode)
}
