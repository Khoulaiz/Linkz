// Types and helpers for the linkz file served by the Go server under /data.
// See internal/schema/linkz_file.json. created_at and updated_at are left
// out on purpose: the UI does not show them.

export interface Bookmark {
	guid?: string;
	title?: string;
	url?: string;
	notes?: string;
	tags?: string[];
	children?: Bookmark[];
}

export interface LinkzFile {
	bookmarks: Bookmark[];
}

/** isFolder reports whether b groups other bookmarks. */
export function isFolder(b: Bookmark): boolean {
	return (b.children?.length ?? 0) > 0;
}

/** countBookmarks counts links (entries with a URL) and folders at every depth. */
export function countBookmarks(bookmarks: Bookmark[]): { links: number; folders: number } {
	let links = 0;
	let folders = 0;
	for (const b of bookmarks) {
		if (b.url) links++;
		if (isFolder(b)) {
			folders++;
			const sub = countBookmarks(b.children!);
			links += sub.links;
			folders += sub.folders;
		}
	}
	return { links, folders };
}

/** hostname returns the host of url without "www.", or url itself if it does not parse. */
export function hostname(url: string): string {
	try {
		return new URL(url).hostname.replace(/^www\./, '');
	} catch {
		return url;
	}
}

/** loadLinkz fetches the linkz file from the server. */
export async function loadLinkz(fetchFn: typeof fetch = fetch): Promise<LinkzFile> {
	const res = await fetchFn('/data');
	if (!res.ok) {
		throw new Error(`loading /data failed: ${res.status} ${res.statusText}`);
	}
	return (await res.json()) as LinkzFile;
}

/** bookmarkKey identifies b among its siblings; parentKey is the key of its folder. */
export function bookmarkKey(b: Bookmark, parentKey: string, index: number): string {
	return b.guid || `${parentKey}/${index}`;
}

/** FolderNode is a folder in the sidebar tree; leaf bookmarks are left out. */
export interface FolderNode {
	id: string;
	title: string;
	notes?: string;
	/** count is the number of links in the folder, at every depth. */
	count: number;
	children?: FolderNode[];
}

/** folderTree returns the folder hierarchy of bookmarks, without the links. */
export function folderTree(bookmarks: Bookmark[], parentKey = 'root'): FolderNode[] {
	return bookmarks.flatMap((b, i) => {
		if (!isFolder(b)) return [];
		const id = bookmarkKey(b, parentKey, i);
		const children = folderTree(b.children!, id);
		const node: FolderNode = {
			id,
			title: b.title || 'Untitled folder',
			count: countBookmarks(b.children!).links
		};
		if (b.notes) node.notes = b.notes;
		if (children.length) node.children = children;
		return [node];
	});
}

/** findFolder returns the folder with key, at any depth, or undefined. */
export function findFolder(
	bookmarks: Bookmark[],
	key: string,
	parentKey = 'root'
): Bookmark | undefined {
	for (const [i, b] of bookmarks.entries()) {
		if (!isFolder(b)) continue;
		const k = bookmarkKey(b, parentKey, i);
		if (k === key) return b;
		const found = findFolder(b.children!, key, k);
		if (found) return found;
	}
	return undefined;
}
