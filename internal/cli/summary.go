package cli

import (
	"fmt"
	"io"
	"net"
	"strconv"

	"linkz/internal/linkz"
	"linkz/internal/server"
)

// summaryTimeLayout is how the linkz file's modification time is printed.
const summaryTimeLayout = "2006-01-02 15:04:05 MST"

// writeSummary prints where the served data comes from, how many bookmarks
// it holds and where the web UI will be. configFile is empty when no config
// file was read.
func writeSummary(w io.Writer, configFile string, loaded *loadedFile, ui string) error {
	if configFile == "" {
		configFile = "(none)"
	}
	links, folders := countBookmarks(loaded.File.Bookmarks)
	repaired := ""
	if loaded.Repaired > 0 {
		repaired = fmt.Sprintf("  Repaired:     %d bookmarks (ids, tags); file rewritten\n", loaded.Repaired)
	}
	_, err := fmt.Fprintf(w, `linkz file loaded
  Config file:  %s
  Linkz file:   %s
  Modified:     %s
  Bookmarks:    %d in %d folders
%s  Web UI:       %s
`, configFile, loaded.Path, loaded.ModTime.Format(summaryTimeLayout), links, folders, repaired, ui)
	if err != nil {
		return fmt.Errorf("write summary: %w", err)
	}
	return nil
}

// uiURL returns the address of the web UI on the local machine. It uses
// localhost even with -bindExtern, which also listens there.
func uiURL(port uint16) string {
	return "http://" + net.JoinHostPort("localhost", strconv.Itoa(int(port))) + server.UIPath + "/"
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
