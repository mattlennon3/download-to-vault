package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Each junk file must notify exactly once, no matter how many polls run.
func TestNoRepeatNotifications(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()

	var notes []string
	orig := showNotification
	showNotification = func(title, filename string) { notes = append(notes, title+":"+filename) }
	defer func() { showNotification = orig }()

	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(".DS_Store", "junk")    // dotfile: never notifies
	write("notes.txt", "junk")    // wrong type: notifies once
	write("bare.md", "no matter") // missing frontmatter: notifies once, gets moved

	processed := make(map[processedKey]struct{})
	retries := make(map[processedKey]retry)
	for i := 0; i < 5; i++ {
		processSourceDir(src, dst, processed, retries)
	}

	// ReadDir sorts by name: bare.md before notes.txt
	want := []string{"Missing frontmatter:bare.md", "Invalid file type:notes.txt"}
	if len(notes) != len(want) {
		t.Fatalf("got %d notifications %v, want %d %v", len(notes), notes, len(want), want)
	}
	for i, w := range want {
		if notes[i] != w {
			t.Errorf("notification %d = %q, want %q", i, notes[i], w)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, "bare.md")); err != nil {
		t.Errorf("bare.md should have been moved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(src, "notes.txt")); err != nil {
		t.Errorf("notes.txt should have been left in place: %v", err)
	}
}

// A file that can never be moved retries on a schedule, then gives up once.
func TestMoveFailureBacksOffThenGivesUp(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()

	// Zero delays so the test does not actually wait out the real schedule.
	origSched := retrySchedule
	retrySchedule = []time.Duration{0, 0, 0}
	defer func() { retrySchedule = origSched }()

	var notes []string
	orig := showNotification
	showNotification = func(title, filename string) { notes = append(notes, title+":"+filename) }
	defer func() { showNotification = orig }()

	if err := os.WriteFile(filepath.Join(src, "stuck.md"), []byte("---\ntitle: x\n---\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// Read-only destination: rename and copy both fail.
	if err := os.Chmod(dst, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dst, 0700)

	processed := make(map[processedKey]struct{})
	retries := make(map[processedKey]retry)

	// len(retrySchedule) retries are scheduled; the next failure gives up.
	for i := 0; i < len(retrySchedule); i++ {
		processSourceDir(src, dst, processed, retries)
		if len(notes) != 0 {
			t.Fatalf("gave up early after %d attempts: %v", i+1, notes)
		}
		if retries[keyFor(t, src, "stuck.md")].attempts != i+1 {
			t.Fatalf("attempt %d not recorded: %+v", i+1, retries)
		}
	}

	// Give-up attempt, then many more polls that must stay silent.
	for i := 0; i < 10; i++ {
		processSourceDir(src, dst, processed, retries)
	}
	want := []string{"Giving up after repeated failures:stuck.md"}
	if len(notes) != 1 || notes[0] != want[0] {
		t.Fatalf("got %v, want exactly %v", notes, want)
	}
	if len(retries) != 0 {
		t.Errorf("retry state not cleaned up: %+v", retries)
	}
}

// A backoff that has not elapsed blocks the next attempt.
func TestBackoffBlocksUntilDue(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()

	origSched := retrySchedule
	retrySchedule = []time.Duration{time.Hour}
	defer func() { retrySchedule = origSched }()

	orig := showNotification
	showNotification = func(string, string) {}
	defer func() { showNotification = orig }()

	if err := os.WriteFile(filepath.Join(src, "stuck.md"), []byte("---\ntitle: x\n---\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dst, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dst, 0700)

	processed := make(map[processedKey]struct{})
	retries := make(map[processedKey]retry)
	for i := 0; i < 5; i++ {
		processSourceDir(src, dst, processed, retries)
	}
	if got := retries[keyFor(t, src, "stuck.md")].attempts; got != 1 {
		t.Errorf("attempts = %d, want 1 (backoff should have blocked the rest)", got)
	}
}

func keyFor(t *testing.T, dir, name string) processedKey {
	t.Helper()
	info, err := os.Stat(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return processedKey{name: name, modTime: info.ModTime()}
}
