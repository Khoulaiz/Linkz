package cli

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"

	"linkz/internal/linkz"
	"linkz/internal/server"
)

// summaryTimeLayout is how the linkz file's modification time is printed.
const summaryTimeLayout = "2006-01-02 15:04:05 MST"

// writeSummary prints the version of Linkz, where the served data comes from,
// how many bookmarks it holds and where the web UI will be. configFile is
// empty when no config file was read. The web UI link stands apart at the end,
// highlighted when w is a terminal.
func writeSummary(w io.Writer, version, configFile string, loaded *loadedFile, ui string) error {
	if configFile == "" {
		configFile = "(none)"
	}
	links, folders := countBookmarks(loaded.File.Bookmarks)
	repaired := ""
	if loaded.File.NeedsUpgrade() {
		repaired = fmt.Sprintf("  Read-only:    Please upgrade Linkz to edit this file (requires writer version %d).\n", loaded.File.MinWriterVersion)
	}
	if n := loaded.Repaired; n > 0 {
		result := "file rewritten"
		if loaded.RewriteErr != nil {
			result = "file NOT rewritten, new ids last until restart"
		}
		repaired = fmt.Sprintf("  Repaired:     %s (ids, tags); %s\n", plural(n, "bookmark"), result)
	}
	encryption := "no"
	switch {
	case loaded.Encrypted && loaded.RewriteErr != nil:
		encryption = "no, could NOT write the encrypted file"
	case loaded.Encrypted:
		encryption = "yes, encrypted now (AES-256)"
	case loaded.Key != nil:
		encryption = "yes (AES-256)"
	}
	if isTerminal(w) {
		ui = "\x1b[1;4;36m" + ui + "\x1b[0m" // bold, underlined, cyan
	}
	_, err := fmt.Fprintf(w, `linkz file loaded
  Version:      %s
  Config file:  %s
  Linkz file:   %s
  Modified:     %s
  Encrypted:    %s
  Bookmarks:    %d in %s
%s
  ➜  Web UI:  %s

`, version, configFile, loaded.Path, loaded.ModTime.Format(summaryTimeLayout), encryption, links, plural(folders, "folder"), repaired, ui)
	if err != nil {
		return fmt.Errorf("write summary: %w", err)
	}
	return nil
}

// plural returns n with noun, adding an "s" unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// isTerminal reports whether w is a terminal that may show colors; NO_COLOR
// (https://no-color.org) turns them off.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// uiURL returns the address of the web UI on the local machine. It uses
// localhost even with -bindExtern, which also listens there.
func uiURL(port uint16) string {
	return "http://" + net.JoinHostPort("localhost", strconv.Itoa(int(port))) + server.UIPath + "/"
}

// countBookmarks counts entries with a URL as links and folders, also empty
// ones, as folders, at every depth.
func countBookmarks(bs []linkz.Bookmark) (links, folders int) {
	for _, b := range bs {
		if b.URL != "" {
			links++
		}
		if b.IsFolder() {
			folders++
			l, f := countBookmarks(b.Children)
			links += l
			folders += f
		}
	}
	return links, folders
}
