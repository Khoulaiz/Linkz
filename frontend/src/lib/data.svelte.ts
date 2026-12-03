// The linkz file, loaded once in the browser and shared by all routes.
import { addTag, loadLinkz, parseQuery, type LinkzFile } from './linkz.ts';

class LinkzData {
	file = $state<LinkzFile>();
	error = $state<string>();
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
