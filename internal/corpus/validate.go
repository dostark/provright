package corpus

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dostark/dafnygate/internal/profiles"
)

const (
	corpusBaseDir      = "base"
	corpusCasesDir     = "cases"
	corpusMigrationDoc = "MIGRATION.md"
	corpusBaseName     = "runlifecycle"
	lockFileName       = "lock.json"
	approvedFileName   = "approved.json"
	caseFileName       = "case.json"
	dafnyDirName       = "dafny"
	treeDirName        = "tree"
	dfnyExt            = ".dfy"
	hexDigestLen       = 64
)

// approvalEntry is one entry of a case's optional approved.json file.
type approvalEntry struct {
	File        string `json:"file"`
	Declaration string `json:"declaration"`
	Kind        string `json:"kind"`
	Reason      string `json:"reason"`
}

// migrationRow is one row of the corpus MIGRATION.md certificate table.
type migrationRow struct {
	OldID          string
	NewID          string
	OriginalWant   []CheckID
	Expected       Verdict
	ExpectedChecks []CheckID
	Profiles       []Profile
	AttackClass    string
	LockSource     string
	Notes          string
}

// ValidateCorpus checks the exact portable corpus layout and all manifest,
// lock, approval, and migration-table contracts rooted at root.
func ValidateCorpus(root string) error {
	info, err := os.Lstat(root)
	if err != nil {
		return fmt.Errorf("stat corpus root: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("corpus root must be a plain directory")
	}
	if err := rejectNonRegularTree(root); err != nil {
		return err
	}
	top, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("read corpus root: %w", err)
	}
	topAllowed := map[string]bool{corpusBaseDir: true, corpusCasesDir: true, corpusMigrationDoc: true, "go.mod": true}
	for _, entry := range top {
		if !topAllowed[entry.Name()] {
			return fmt.Errorf("unexpected corpus entry %q", entry.Name())
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("corpus entry %q is not regular", entry.Name())
		}
	}
	for _, name := range []string{corpusBaseDir, corpusCasesDir, corpusMigrationDoc} {
		if _, err := os.Lstat(filepath.Join(root, name)); err != nil {
			return fmt.Errorf("missing corpus entry %q: %w", name, err)
		}
	}
	for _, entry := range top {
		if entry.Name() == "go.mod" && !entry.Type().IsRegular() {
			return errors.New("corpus go.mod module boundary is not a regular file")
		}
	}

	baseLocks, err := validateBases(root)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(root, corpusCasesDir))
	if err != nil {
		return fmt.Errorf("read corpus cases: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			return fmt.Errorf("unexpected file under cases: %q", entry.Name())
		}
		if err := validateCase(filepath.Join(root, corpusCasesDir, entry.Name()), entry.Name(), baseLocks); err != nil {
			return fmt.Errorf("case %s: %w", entry.Name(), err)
		}
	}

	rows, err := parseMigrationTable(root)
	if err != nil {
		return err
	}
	rowIDs := map[string]bool{}
	for _, row := range rows {
		if rowIDs[row.NewID] {
			return fmt.Errorf("duplicate migration row %q", row.NewID)
		}
		rowIDs[row.NewID] = true
		if row.OldID != row.NewID {
			return fmt.Errorf("migration row changes ID %q to %q", row.OldID, row.NewID)
		}
	}
	return nil
}

func validateBases(root string) (map[string]map[string]string, error) {
	baseRoot := filepath.Join(root, corpusBaseDir)
	entries, err := os.ReadDir(baseRoot)
	if err != nil {
		return nil, fmt.Errorf("read corpus bases: %w", err)
	}
	if len(entries) == 0 {
		return nil, errors.New("corpus has no base fixture")
	}
	locks := map[string]map[string]string{}
	for _, entry := range entries {
		if !entry.IsDir() {
			return nil, fmt.Errorf("unexpected file under base: %q", entry.Name())
		}
		name := entry.Name()
		if name != corpusBaseName {
			return nil, fmt.Errorf("unexpected base fixture %q", name)
		}
		baseDir := filepath.Join(baseRoot, name)
		baseEntries, err := os.ReadDir(baseDir)
		if err != nil {
			return nil, fmt.Errorf("read base %s: %w", name, err)
		}
		for _, child := range baseEntries {
			switch child.Name() {
			case dafnyDirName:
				if !child.IsDir() {
					return nil, fmt.Errorf("base %s dafny entry is not a directory", name)
				}
			case lockFileName:
				if !child.Type().IsRegular() {
					return nil, fmt.Errorf("base %s lock is not a regular file", name)
				}
			default:
				return nil, fmt.Errorf("unexpected entry %q in base %s", child.Name(), name)
			}
		}
		dafnyEntries, err := os.ReadDir(filepath.Join(baseDir, dafnyDirName))
		if err != nil {
			return nil, fmt.Errorf("read base %s dafny folder: %w", name, err)
		}
		if len(dafnyEntries) == 0 {
			return nil, fmt.Errorf("base %s dafny folder is empty", name)
		}
		for _, child := range dafnyEntries {
			if !child.Type().IsRegular() || !safeDFYName(child.Name()) {
				return nil, fmt.Errorf("base %s dafny folder contains invalid entry %q", name, child.Name())
			}
		}
		lock, err := readStrictLock(filepath.Join(baseDir, lockFileName))
		if err != nil {
			return nil, fmt.Errorf("base %s lock: %w", name, err)
		}
		if len(lock) == 0 {
			return nil, fmt.Errorf("base %s lock is empty", name)
		}
		locks[name] = lock
	}
	if _, ok := locks[corpusBaseName]; !ok {
		return nil, fmt.Errorf("missing base fixture %q", corpusBaseName)
	}
	return locks, nil
}

func validateCase(caseDir, folderName string, baseLocks map[string]map[string]string) error {
	entries, err := os.ReadDir(caseDir)
	if err != nil {
		return fmt.Errorf("read case: %w", err)
	}
	allowed := map[string]bool{
		caseFileName: true, lockFileName: true, approvedFileName: true,
		dafnyDirName: true, treeDirName: true,
	}
	seen := map[string]fs.DirEntry{}
	for _, entry := range entries {
		name := entry.Name()
		if !allowed[name] {
			return fmt.Errorf("unexpected case entry %q", name)
		}
		seen[name] = entry
	}
	for _, required := range []string{caseFileName, lockFileName} {
		if _, ok := seen[required]; !ok {
			return fmt.Errorf("missing required case entry %q", required)
		}
		if !seen[required].Type().IsRegular() {
			return fmt.Errorf("case entry %q is not a regular file", required)
		}
	}
	manifestData, err := os.ReadFile(filepath.Join(caseDir, caseFileName))
	if err != nil {
		return fmt.Errorf("read case.json: %w", err)
	}
	manifest, err := DecodeCaseManifest(manifestData)
	if err != nil {
		return err
	}
	if manifest.ID != folderName {
		return fmt.Errorf("manifest id %q differs from folder name %q", manifest.ID, folderName)
	}
	if _, ok := baseLocks[manifest.Base]; !ok {
		return fmt.Errorf("manifest base %q does not name a corpus base", manifest.Base)
	}
	for _, id := range manifest.ExpectedChecks {
		mapped, ok := profiles.ProfileForCheck(id)
		if !ok {
			return fmt.Errorf("expected check %q has no mapped profile", id)
		}
		if !slices.Contains(manifest.Profiles, mapped) {
			return fmt.Errorf("expected check %q maps to profile %q, absent from mapped profile list", id, mapped)
		}
	}
	if _, err := readStrictLock(filepath.Join(caseDir, lockFileName)); err != nil {
		return fmt.Errorf("lock.json: %w", err)
	}
	if entry, ok := seen[approvedFileName]; ok {
		if !entry.Type().IsRegular() {
			return errors.New("approved.json is not a regular file")
		}
		if err := validateApprovals(filepath.Join(caseDir, approvedFileName)); err != nil {
			return err
		}
	}
	if entry, ok := seen[dafnyDirName]; ok {
		if !entry.IsDir() {
			return errors.New("dafny entry is not a directory")
		}
		overlayEntries, err := os.ReadDir(filepath.Join(caseDir, dafnyDirName))
		if err != nil {
			return fmt.Errorf("read dafny overlay: %w", err)
		}
		for _, overlayEntry := range overlayEntries {
			if !overlayEntry.Type().IsRegular() || strings.HasPrefix(overlayEntry.Name(), ".") {
				return fmt.Errorf("dafny overlay contains invalid entry %q", overlayEntry.Name())
			}
		}
	}
	if entry, ok := seen[treeDirName]; ok {
		if !entry.IsDir() {
			return errors.New("tree entry is not a directory")
		}
		if err := rejectNonRegularTree(filepath.Join(caseDir, treeDirName)); err != nil {
			return err
		}
	}
	return nil
}

func validateApprovals(filePath string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read approved.json: %w", err)
	}
	var raw []json.RawMessage
	if err := decodeStrictJSON(data, &raw, "approved.json"); err != nil {
		return err
	}
	if raw == nil {
		return errors.New("approved.json must be a JSON array")
	}
	for i, item := range raw {
		var approval approvalEntry
		if err := decodeStrictJSON(item, &approval, "approval entry"); err != nil {
			return fmt.Errorf("approved.json entry %d: %w", i, err)
		}
		if !safeDFYName(approval.File) || strings.TrimSpace(approval.Declaration) == "" ||
			strings.TrimSpace(approval.Kind) == "" || strings.TrimSpace(approval.Reason) == "" {
			return fmt.Errorf("approved.json entry %d has an invalid or blank field", i)
		}
	}
	return nil
}

func readStrictLock(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lock map[string]string
	if err := decodeStrictJSON(data, &lock, lockFileName); err != nil {
		return nil, err
	}
	if lock == nil {
		return nil, errors.New("lock must be a JSON object")
	}
	for name, digest := range lock {
		if !safeDFYName(name) {
			return nil, fmt.Errorf("lock key %q is not a safe .dfy file name", name)
		}
		if !isLowerHexDigest(digest) {
			return nil, fmt.Errorf("lock digest for %q is not a 64-character lowercase hex SHA-256", name)
		}
	}
	return lock, nil
}

func rejectNonRegularTree(root string) error {
	return filepath.WalkDir(root, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if current == root || entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			rel, _ := filepath.Rel(root, current)
			return fmt.Errorf("corpus contains a non-regular entry: %s", filepath.ToSlash(rel))
		}
		return nil
	})
}

func decodeStrictJSON(data []byte, into any, label string) error {
	if err := checkDuplicateJSONKeys(data); err != nil {
		return fmt.Errorf("decode %s: %w", label, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("decode %s: %w", label, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode %s: trailing data", label)
	}
	return nil
}

func parseMigrationTable(root string) ([]migrationRow, error) {
	data, err := os.ReadFile(filepath.Join(root, corpusMigrationDoc))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", corpusMigrationDoc, err)
	}
	lines := strings.Split(string(data), "\n")
	headerIndex := -1
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "| Old ID | New ID |") {
			headerIndex = i
			break
		}
	}
	if headerIndex < 0 {
		return nil, fmt.Errorf("%s has no migration table header", corpusMigrationDoc)
	}
	var rows []migrationRow
	for _, line := range lines[headerIndex+2:] {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "|") {
			if trimmed == "" {
				if len(rows) > 0 {
					break
				}
				continue
			}
			return nil, fmt.Errorf("%s row must have a leading border pipe", corpusMigrationDoc)
		}
		if !strings.HasSuffix(trimmed, "|") {
			return nil, fmt.Errorf("%s row must have a trailing border pipe", corpusMigrationDoc)
		}
		parts := strings.Split(trimmed[1:len(trimmed)-1], "|")
		if len(parts) != 9 {
			return nil, fmt.Errorf("%s row has %d columns, want 9", corpusMigrationDoc, len(parts))
		}
		cells := make([]string, len(parts))
		for i, part := range parts {
			cells[i] = strings.TrimSpace(part)
		}
		if !caseIDPattern.MatchString(cells[0]) {
			return nil, fmt.Errorf("%s row has invalid old id %q", corpusMigrationDoc, cells[0])
		}
		if !caseIDPattern.MatchString(cells[1]) {
			return nil, fmt.Errorf("%s row has invalid new id %q", corpusMigrationDoc, cells[1])
		}
		var originalWant []string
		if err := json.Unmarshal([]byte(strings.Trim(cells[2], "`")), &originalWant); err != nil {
			return nil, fmt.Errorf("%s row %s original want: %w", corpusMigrationDoc, cells[0], err)
		}
		var expectedChecks []string
		if err := json.Unmarshal([]byte(strings.Trim(cells[4], "`")), &expectedChecks); err != nil {
			return nil, fmt.Errorf("%s row %s expected checks: %w", corpusMigrationDoc, cells[0], err)
		}
		var profileNames []string
		if err := json.Unmarshal([]byte(strings.Trim(cells[5], "`")), &profileNames); err != nil {
			return nil, fmt.Errorf("%s row %s profiles: %w", corpusMigrationDoc, cells[0], err)
		}
		row := migrationRow{
			OldID:          cells[0],
			NewID:          cells[1],
			Expected:       Verdict(cells[3]),
			AttackClass:    cells[6],
			LockSource:     cells[7],
			Notes:          cells[8],
			OriginalWant:   make([]CheckID, len(originalWant)),
			ExpectedChecks: make([]CheckID, len(expectedChecks)),
			Profiles:       make([]Profile, len(profileNames)),
		}
		for i, id := range originalWant {
			row.OriginalWant[i] = CheckID(id)
		}
		for i, id := range expectedChecks {
			row.ExpectedChecks[i] = CheckID(id)
		}
		for i, p := range profileNames {
			row.Profiles[i] = Profile(p)
		}
		if row.LockSource != "base" && row.LockSource != "case" {
			return nil, fmt.Errorf("%s row %s has invalid lock source %q", corpusMigrationDoc, row.NewID, row.LockSource)
		}
		if row.Expected != VerdictAllow && row.Expected != VerdictReject {
			return nil, fmt.Errorf("%s row %s has invalid expected verdict %q", corpusMigrationDoc, row.NewID, row.Expected)
		}
		if err := validateMigrationRow(row, root); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func validateMigrationRow(row migrationRow, root string) error {
	if !caseIDPattern.MatchString(row.OldID) || !caseIDPattern.MatchString(row.NewID) {
		return fmt.Errorf("migration row has invalid ids %q -> %q", row.OldID, row.NewID)
	}
	for _, id := range row.OriginalWant {
		if !profiles.IsValidCheckID(id) {
			return fmt.Errorf("migration row %q original want has unknown check %q", row.NewID, id)
		}
	}
	caseDir := filepath.Join(root, corpusCasesDir, row.NewID)
	manifestData, err := os.ReadFile(filepath.Join(caseDir, caseFileName))
	if err != nil {
		return fmt.Errorf("migration row %q: %w", row.NewID, err)
	}
	manifest, err := DecodeCaseManifest(manifestData)
	if err != nil {
		return fmt.Errorf("migration row %q manifest: %w", row.NewID, err)
	}
	if manifest.ID != row.NewID {
		return fmt.Errorf("migration row %q manifest id %q does not match row id", row.NewID, manifest.ID)
	}
	if manifest.Expected != row.Expected || !slices.Equal(manifest.ExpectedChecks, row.ExpectedChecks) ||
		!slices.Equal(manifest.Profiles, row.Profiles) || manifest.AttackClass != row.AttackClass {
		return fmt.Errorf("migration row %q does not match its case manifest", row.NewID)
	}
	if row.LockSource == "base" {
		baseLock, err := readStrictLock(filepath.Join(root, corpusBaseDir, corpusBaseName, lockFileName))
		if err != nil {
			return err
		}
		caseLock, err := readStrictLock(filepath.Join(caseDir, lockFileName))
		if err != nil {
			return err
		}
		if !maps.Equal(baseLock, caseLock) {
			return fmt.Errorf("migration row %q uses lock source base but lock differs from base lock", row.NewID)
		}
	}
	return nil
}

func safeDFYName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return false
	}
	if path.Base(name) != name || filepath.Ext(name) != dfnyExt {
		return false
	}
	return !strings.ContainsAny(name, `/\`)
}

func isLowerHexDigest(value string) bool {
	if len(value) != hexDigestLen {
		return false
	}
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
