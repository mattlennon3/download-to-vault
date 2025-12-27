package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const pollInterval = 500 * time.Millisecond

type processedKey struct {
	name    string
	modTime time.Time
}

func main() {
	sourceDir := os.Getenv("BOOKMARKS_SOURCE")
	if sourceDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting home directory: %v\n", err)
			os.Exit(1)
		}
		sourceDir = filepath.Join(home, "Downloads", "bookmarks")
	}

	destDir := os.Getenv("BOOKMARKS_DEST")
	if destDir == "" {
		fmt.Fprintln(os.Stderr, "BOOKMARKS_DEST environment variable is required")
		os.Exit(1)
	}

	// Expand ~ in paths
	sourceDir = expandPath(sourceDir)
	destDir = expandPath(destDir)

	// Ensure destination exists
	if err := os.MkdirAll(destDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating destination directory: %v\n", err)
		os.Exit(1)
	}

	processed := make(map[processedKey]struct{})

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	fmt.Printf("Watching %s -> %s\n", sourceDir, destDir)

	for {
		select {
		case <-sigChan:
			fmt.Println("\nShutting down...")
			return
		case <-ticker.C:
			processSourceDir(sourceDir, destDir, processed)
		}
	}
}

func expandPath(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func processSourceDir(sourceDir, destDir string, processed map[processedKey]struct{}) {
	// Create source directory if it doesn't exist
	if _, err := os.Stat(sourceDir); os.IsNotExist(err) {
		if err := os.MkdirAll(sourceDir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating source directory: %v\n", err)
		}
		return
	}

	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading source directory: %v\n", err)
		return
	}

	for _, entry := range entries {
		name := entry.Name()
		srcPath := filepath.Join(sourceDir, name)

		info, err := entry.Info()
		if err != nil {
			continue
		}

		key := processedKey{name: name, modTime: info.ModTime()}
		if _, ok := processed[key]; ok {
			continue
		}

		if entry.IsDir() {
			// Move folder (page assets from MarkDownload)
			if err := moveEntry(srcPath, filepath.Join(destDir, name)); err != nil {
				fmt.Fprintf(os.Stderr, "Error moving folder %s: %v\n", name, err)
			} else {
				showNotification("Bookmark saved", name)
				processed[key] = struct{}{}
			}
		} else {
			// Process file
			if !strings.HasSuffix(strings.ToLower(name), ".md") {
				showNotification("Invalid file type", name)
				continue
			}

			// Validate frontmatter
			hasFrontmatter, err := checkFrontmatter(srcPath)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error reading file %s: %v\n", name, err)
				continue
			}

			if !hasFrontmatter {
				showNotification("Missing frontmatter", name)
			}

			// Move the file regardless of frontmatter status
			if err := moveEntry(srcPath, filepath.Join(destDir, name)); err != nil {
				fmt.Fprintf(os.Stderr, "Error moving file %s: %v\n", name, err)
			} else {
				if hasFrontmatter {
					showNotification("Bookmark saved", name)
				}
				processed[key] = struct{}{}
			}
		}
	}
}

func checkFrontmatter(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()

	// Read enough to check frontmatter
	buf := make([]byte, 8192)
	n, err := f.Read(buf)
	if err != nil && err != io.EOF {
		return false, err
	}

	content := buf[:n]

	// Must start with "---\n"
	if !bytes.HasPrefix(content, []byte("---\n")) {
		return false, nil
	}

	// Find closing "---"
	rest := content[4:]
	idx := bytes.Index(rest, []byte("\n---"))
	if idx == -1 {
		return false, nil
	}

	// Check there's something between the delimiters
	between := rest[:idx]
	if len(bytes.TrimSpace(between)) == 0 {
		return false, nil
	}

	return true, nil
}

func moveEntry(src, dst string) error {
	// Remove destination if it exists (overwrite)
	if _, err := os.Stat(dst); err == nil {
		if err := os.RemoveAll(dst); err != nil {
			return fmt.Errorf("removing existing destination: %w", err)
		}
	}

	// Try rename first (fastest if same filesystem)
	if err := os.Rename(src, dst); err == nil {
		return nil
	}

	// Fall back to copy + delete
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}

	if srcInfo.IsDir() {
		return copyDir(src, dst)
	}
	return copyFile(src, dst)
}

func copyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return err
	}

	dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, srcInfo.Mode())
	if err != nil {
		return err
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return err
	}

	if err := dstFile.Close(); err != nil {
		return err
	}

	return os.Remove(src)
}

func copyDir(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dst, srcInfo.Mode()); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		if entry.IsDir() {
			if err := copyDir(srcPath, dstPath); err != nil {
				return err
			}
		} else {
			if err := copyFile(srcPath, dstPath); err != nil {
				return err
			}
		}
	}

	return os.RemoveAll(src)
}

func showNotification(title, filename string) {
	script := fmt.Sprintf(`display notification "%s" with title "%s"`, filename, title)
	cmd := exec.Command("osascript", "-e", script)
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Notification error: %v\n", err)
	}
}
