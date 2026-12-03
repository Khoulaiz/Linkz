// The linkz file, loaded once in the browser and shared by all routes.
import {
	addTag,
	loadAccess,
	loadLinkz,
	moveBookmark,
	parseQuery,
	type Bookmark,
	type LinkzFile
} from './linkz.ts';

class LinkzData {
	file = $state<LinkzFile>();
	error = $state<string>();
	/** write tells whether the user may change bookmarks; unset until the server answers. */
	write = $state<boolean>();
}

/** linkzData is filled by loadOnce; both fields stay unset while loading. */
export const linkzData = new LinkzData();

let started = false;

/** loadOnce fetches /data the first time it is called. */
export function loadOnce(): void {
	if (started) return;
	started = true;
	loadLinkz()
		.then((f) => (linkzData.file = f))
		.catch((e: unknown) => (linkzData.error = e instanceof Error ? e.message : String(e)));
	// Without an answer the UI stays read-only, which is safe.
	loadAccess()
		.then((w) => (linkzData.write = w))
		.catch((e: unknown) => console.error(e));
}

class Search {
	/** text is what the search field shows. */
	text = $state('');
	/** query is the search text in effect, set after the user stops typing. */
	query = $state('');
	terms = $derived(parseQuery(this.query));
	/** focusField puts the cursor into the search field; the field sets it. */
	focusField = () => {};

	/** addTag adds "#tag" to the search and applies it at once. */
	addTag(tag: string): void {
		this.text = addTag(this.text, tag);
		this.query = this.text;
		this.focusField();
	}
}

/** search filters the shown bookmarks; it lasts across routes. */
export const search = new Search();

class Drag {
	/** guid is the bookmark being dragged, if any. */
	guid = $state<string>();
}

/** drag tells drop targets that a card is being dragged. */
export const drag = new Drag();

class Editing {
	/** bookmark is the bookmark or folder in the edit dialog; the dialog is open while it is set. */
	bookmark = $state<Bookmark>();
	/** returnFocus gets the focus back when the dialog closes. */
	returnFocus = $state<HTMLElement>();

	open(bookmark: Bookmark, returnFocus: HTMLElement): void {
		this.returnFocus = returnFocus;
		this.bookmark = bookmark;
	}
}

/** editing tells the edit dialog (see EditDialog) what to edit. */
export const editing = new Editing();

/** moveTo moves the bookmark with guid into folder ("" for the top level). */
export async function moveTo(guid: string, folder: string): Promise<void> {
	linkzData.file = await moveBookmark(guid, folder);
}
