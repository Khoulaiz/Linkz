package cli

import (
	"fmt"
	"io"

	"linkz/internal/linkz"
)

// summaryTimeLayout is how the linkz file's modification time is printed.
const summaryTimeLayout = "2006-01-02 15:04:05 MST"

// writeSummary prints where the served data comes from and how many
// bookmarks it holds. configFile is empty when no config file was read.
func writeSummary(w io.Writer, configFile string, loaded *loadedFile) error {
	if configFile == "" {
		configFile = "(none)"
	}
	links, folders := countBookmarks(loaded.File.Bookmarks)
	_, err := fmt.Fprintf(w, `linkz file loaded
  Config file:  %s
  Linkz file:   %s
  Modified:     %s
  Bookmarks:    %d in %d folders
`, configFile, loaded.Path, loaded.ModTime.Format(summaryTimeLayout), links, folders)
	if err != nil {
		return fmt.Errorf("write summary: %w", err)
	}
	return nil
}

// countBookmarks counts entries with a URL as links and entries with
// children as folders, at every depth.
func countBookmarks(bs []linkz.Bookmark) (links, folders int) {
	for _, b := range bs {
		if b.URL != "" {
			links++
		}
		if len(b.Children) > 0 {
			folders++
			l, f := countBookmarks(b.Children)
			links += l
			folders += f
		}
	}
	return links, folders
}
