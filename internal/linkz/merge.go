package linkz

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"time"
)

// Merge combines two copies of a linkz file that were changed apart from each
// other, for example on two computers that share the file: ours, the copy
// linkz serves, and theirs, the copy now on disk. base is the copy linkz last
// read from disk, which tells what changed on our side; nil means none.
// Merge changes none of them.
//
// Bookmarks are matched by GUID:
//   - In both copies, keep the change if only one side differs from base.
//     For competing edits or moves, the newer UpdatedAt wins. On equal times
//     theirs wins: an edit by hand leaves UpdatedAt alone.
//   - New in one copy: kept.
//   - In base but missing in theirs: deleted there, so it goes, even if ours
//     changed it, as that change may be old and known to who deleted it.
//   - In base but missing in ours: deleted here, so it goes, unless theirs
//     changed it since; a deleted bookmark can come back that way, as the
//     file keeps no record of deletions.
//
// Folders get the children of both copies, in theirs' order first. A
// bookmark whose folder is gone moves to the top level. When theirs already
// holds everything, the result equals theirs.
func Merge(base, ours, theirs *File) *File {
	b, o, t := flatten(base), flatten(ours), flatten(theirs)
	picks := make(map[string]node, len(t.nodes))
	for g, tn := range t.nodes {
		on, ok := o.nodes[g]
		switch {
		case ok && wins(b, on, tn):
			picks[g] = on
		case ok || !unchanged(b, tn):
			picks[g] = tn
		} // else deleted on our side
	}
	for g, on := range o.nodes {
		// shortcut: without tombstones, a local addition deleted elsewhere can return.
		// Revisit if deletions must always propagate across devices.
		_, inTheirs := t.nodes[g]
		_, inBase := b.nodes[g]
		if !inTheirs && !inBase {
			picks[g] = on
		} // else in theirs, or deleted on their side
	}

	// Theirs' order first, then ours', so a merged copy merges into itself.
	var order []string
	inOrder := make(map[string]bool, len(picks))
	for _, g := range append(t.order, o.order...) {
		if _, ok := picks[g]; ok && !inOrder[g] {
			inOrder[g] = true
			order = append(order, g)
		}
	}
	parent := make(map[string]string, len(picks))
	for _, g := range order {
		p := picks[g].parent
		if pn, ok := picks[p]; !ok || !pn.b.IsFolder() {
			p = ""
		}
		parent[g] = p
	}
	breakCycles(parent, picks)

	kids := make(map[string][]string)
	for _, g := range order {
		kids[parent[g]] = append(kids[parent[g]], g)
	}
	var build func(p string) []Bookmark
	build = func(p string) []Bookmark {
		out := make([]Bookmark, 0, len(kids[p]))
		for _, g := range kids[p] {
			bm := picks[g].b
			if bm.IsFolder() {
				bm.Children = build(g)
			}
			out = append(out, bm)
		}
		return out
	}
	return &File{MinWriterVersion: theirs.MinWriterVersion, Bookmarks: build(""), Unknown: theirs.Unknown}
}

// node is a bookmark without its children (a folder keeps an empty, non-nil
// Children), with the GUID of the folder it is in, "" for the top level.
type node struct {
	b      Bookmark
	parent string
	// key is b and parent as JSON; equal keys mean an unchanged bookmark.
	key []byte
}

type flatTree struct {
	nodes map[string]node
	order []string // GUIDs, depth first
}

func flatten(f *File) flatTree {
	t := flatTree{nodes: make(map[string]node)}
	if f == nil {
		return t
	}
	var walk func(bs []Bookmark, parent string)
	walk = func(bs []Bookmark, parent string) {
		for _, bm := range bs {
			children := bm.Children
			if bm.IsFolder() {
				bm.Children = []Bookmark{}
			}
			// Marshal cannot fail for a Bookmark: it holds no maps, channels
			// or funcs, and Unknown was valid JSON when it was read.
			key, _ := jsonv2.Marshal(struct {
				B      Bookmark `json:"b"`
				Parent string   `json:"p"`
			}{bm, parent}, lenient)
			t.nodes[bm.GUID] = node{b: bm, parent: parent, key: key}
			t.order = append(t.order, bm.GUID)
			walk(children, bm.GUID)
		}
	}
	walk(f.Bookmarks, "")
	return t
}

// unchanged reports whether n is in base as it is.
func unchanged(base flatTree, n node) bool {
	bn, ok := base.nodes[n.b.GUID]
	return ok && bytes.Equal(bn.key, n.key)
}

// wins reports whether ours replaces theirs. A manual edit may leave UpdatedAt alone.
func wins(base flatTree, ours, theirs node) bool {
	if unchanged(base, ours) {
		return false
	}
	if unchanged(base, theirs) {
		return true
	}
	return stamp(ours.b).After(stamp(theirs.b))
}

// stamp is when b last changed: UpdatedAt, else CreatedAt.
func stamp(b Bookmark) time.Time {
	if b.UpdatedAt.IsZero() {
		return b.CreatedAt
	}
	return b.UpdatedAt
}

// breakCycles moves the least recently changed folder in each cycle to the
// top level. The lowest GUID breaks ties so both computers agree.
func breakCycles(parent map[string]string, picks map[string]node) {
	for g := range parent {
		seen := map[string]bool{}
		for p := g; p != ""; p = parent[p] {
			if seen[p] {
				oldest := p
				for q := parent[p]; q != p; q = parent[q] {
					c := stamp(picks[q].b).Compare(stamp(picks[oldest].b))
					if c < 0 || (c == 0 && q < oldest) {
						oldest = q
					}
				}
				parent[oldest] = ""
				break
			}
			seen[p] = true
		}
	}
}
