package kit_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rockss111/singnedbuilder/internal/kit"
)

// A rejected build must not leave a partial Kit behind when OutDir did not
// exist before the build: the output directory stays absent and no staged
// artifacts remain in its parent.
func TestForbiddenBuildOnFreshOutDirLeavesNoPartialKit(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	root := t.TempDir()
	outDir := filepath.Join(root, "kit")

	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://tenant-42.example-host.net",
		OutDir:        outDir,
		TenantStrings: []string{"tenant-42.example-host.net"},
	})
	if err == nil {
		t.Fatal("Build accepted a Kit whose URLs leak the tenant string")
	}

	if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
		t.Fatalf("rejected Build left a partial output directory at %s (stat err: %v)", outDir, statErr)
	}
	entries, readErr := os.ReadDir(root)
	if readErr != nil {
		t.Fatalf("reading output parent: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("rejected Build left artifacts in output parent: %v", entries)
	}
}

// A failed rebuild must leave the previously committed Kit byte-for-byte
// intact, and must not overwrite any of its artifacts before rejecting.
func TestFailedRebuildKeepsPreviouslyValidKitIntact(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	outDir := filepath.Join(t.TempDir(), "kit")

	if _, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	}); err != nil {
		t.Fatalf("initial Build: %v", err)
	}
	before := snapshotTree(t, outDir)

	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://tenant-42.example-host.net",
		OutDir:        outDir,
		TenantStrings: []string{"tenant-42.example-host.net"},
	})
	if err == nil {
		t.Fatal("rejected rebuild accepted a Kit whose URLs leak the tenant string")
	}

	after := snapshotTree(t, outDir)
	if !reflect.DeepEqual(after, before) {
		t.Errorf("failed rebuild changed the previously valid Kit:\nbefore: %v\nafter:  %v", before, after)
	}
	entries, readErr := os.ReadDir(filepath.Dir(outDir))
	if readErr != nil {
		t.Fatalf("reading output parent: %v", readErr)
	}
	if len(entries) != 1 || entries[0].Name() != "kit" {
		t.Errorf("failed rebuild left staging/backup artifacts in output parent: %v", entries)
	}
}

// A forbidden-string rejection must name both the leaking artifact and the
// forbidden string, so the Operator can find and fix the offending input.
func TestForbiddenBuildErrorNamesArtifactAndLeakedString(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://tenant-42.example-host.net",
		OutDir:        filepath.Join(t.TempDir(), "kit"),
		TenantStrings: []string{"tenant-42.example-host.net"},
	})
	if err == nil {
		t.Fatal("Build accepted a Kit whose URLs leak the tenant string")
	}
	for _, want := range []string{"forbidden", filepath.Join("site", "index.html"), "tenant-42.example-host.net"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("forbidden-string error %q does not clearly name %q", err, want)
		}
	}
}

// A successful rebuild over an existing OutDir replaces it with the complete
// staged Kit, matching a fresh build and removing stale files from the old Kit.
func TestSuccessfulRebuildReplacesExistingKitCompletely(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	root := t.TempDir()
	outDir := filepath.Join(root, "kit")
	req := kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	}
	if _, err := kit.Build(req); err != nil {
		t.Fatalf("initial Build: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "site", "stale.txt"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := kit.Build(req); err != nil {
		t.Fatalf("successful rebuild over existing Kit: %v", err)
	}
	got := snapshotTree(t, outDir)
	delete(got, filepath.Join("site", "stale.txt"))

	freshDir := filepath.Join(root, "fresh")
	freshReq := req
	freshReq.OutDir = freshDir
	if _, err := kit.Build(freshReq); err != nil {
		t.Fatalf("fresh reference Build: %v", err)
	}
	want := snapshotTree(t, freshDir)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rebuilt Kit differs from a fresh complete Kit:\nrebuilt: %v\nfresh:   %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(outDir, "site", "stale.txt")); !os.IsNotExist(err) {
		t.Errorf("rebuilt Kit retained stale file: %v", err)
	}
}

// A trailing path separator in OutDir is still the same Kit directory; it
// must build successfully and report a normalized path.
func TestTrailingSeparatorOutDirBuildsSuccessfully(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	root := t.TempDir()
	outDir := filepath.Join(root, "kit")
	outDirWithSlash := outDir + string(filepath.Separator)

	res, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDirWithSlash,
	})
	if err != nil {
		t.Fatalf("Build with trailing separator OutDir: %v", err)
	}
	if res.KitDir != outDir {
		t.Errorf("Result.KitDir = %q, want normalized %q", res.KitDir, outDir)
	}
	if _, err := os.Stat(filepath.Join(outDir, "site", "index.html")); err != nil {
		t.Errorf("Kit artifacts landed under normalized OutDir: %v", err)
	}
}

// A forbidden-string rejection on a fresh nested OutDir must not leave newly
// created parent directories behind as residue.
func TestRejectedNestedOutDirLeavesNoParentResidue(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	root := t.TempDir()
	missingParent := filepath.Join(root, "missing-parent")
	outDir := filepath.Join(missingParent, "kit")

	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://tenant-42.example-host.net",
		OutDir:        outDir,
		TenantStrings: []string{"tenant-42.example-host.net"},
	})
	if err == nil {
		t.Fatal("Build accepted a Kit whose URLs leak the tenant string")
	}
	if _, statErr := os.Stat(missingParent); !os.IsNotExist(statErr) {
		t.Fatalf("rejected Build left parent directory residue at %s (stat err: %v)", missingParent, statErr)
	}
	entries, readErr := os.ReadDir(root)
	if readErr != nil {
		t.Fatalf("reading output root: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("rejected Build left entries in output root: %v", entries)
	}
}

// A trailing separator must not weaken the fresh-rejection contract: a
// forbidden build leaves the normalized OutDir absent and no staging residue.
func TestForbiddenBuildWithTrailingSeparatorOutDirLeavesNoPartialKit(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	root := t.TempDir()
	outDir := filepath.Join(root, "kit") + string(filepath.Separator)

	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://tenant-42.example-host.net",
		OutDir:        outDir,
		TenantStrings: []string{"tenant-42.example-host.net"},
	})
	if err == nil {
		t.Fatal("Build accepted a Kit whose URLs leak the tenant string")
	}
	if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
		t.Fatalf("rejected Build left partial output at %s (stat err: %v)", outDir, statErr)
	}
	entries, readErr := os.ReadDir(root)
	if readErr != nil {
		t.Fatalf("reading output parent: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("rejected Build left artifacts in output parent: %v", entries)
	}
}

// A regular file at OutDir must be rejected as a non-directory without being
// moved, replaced, or deleted by a staged commit.
func TestBuildRejectsRegularFileOutDirWithoutReplacingIt(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	root := t.TempDir()
	outDir := filepath.Join(root, "kit")
	if err := os.WriteFile(outDir, []byte("existing-file"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        outDir,
	})
	if err == nil {
		t.Fatal("Build accepted an existing regular file at OutDir")
	}
	if !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("error %q does not explain the non-directory OutDir", err)
	}
	data, readErr := os.ReadFile(outDir)
	if readErr != nil || string(data) != "existing-file" {
		t.Errorf("Build did not preserve the existing file at OutDir: data=%q err=%v", data, readErr)
	}
	info, statErr := os.Lstat(outDir)
	if statErr != nil || !info.Mode().IsRegular() {
		t.Errorf("OutDir is no longer a regular file: info=%v err=%v", info, statErr)
	}
}

// Empty OutDir is required to be rejected before staging starts; prior builds
// must fail clearly instead of succeeding with artifacts written into cwd.
func TestEmptyOutDirIsRejectedClearly(t *testing.T) {
	msiPath, _ := fakeMSI(t)
	_, err := kit.Build(kit.Request{
		PayloadPath:   msiPath,
		Persona:       "adobe",
		ServerBaseURL: "https://updates.example-host.net",
		OutDir:        "",
	})
	if err == nil {
		t.Fatal("Build accepted empty OutDir")
	}
	if !strings.Contains(err.Error(), "OutDir is required") {
		t.Errorf("error %q does not clearly name the missing OutDir input", err)
	}
}

func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if d.IsDir() {
			snap[rel+"/"] = "dir"
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		snap[rel] = string(data)
		return nil
	}); err != nil {
		t.Fatalf("snapshotting %s: %v", root, err)
	}
	return snap
}
