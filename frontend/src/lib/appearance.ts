// Light/dark mode and Skeleton theme. Both live on <html> (data-mode and
// data-theme); an inline script in app.html applies the stored values before
// the first paint to avoid a flash. Each mode remembers its own theme.

export type Mode = 'light' | 'dark';

/** themes are the Skeleton themes imported in routes/layout.css. */
export const themes = [
	'catppuccin',
	'cerberus',
	'concord',
	'crimson',
	'dracula',
	'fennec',
	'hamlindigo',
	'legacy',
	'mint',
	'modern',
	'mona',
	'nosh',
	'nouveau',
	'pine',
	'reign',
	'rocket',
	'rose',
	'rosepine',
	'sahara',
	'seafoam',
	'terminus',
	'vintage',
	'vox',
	'wintry'
] as const;

export type Theme = (typeof themes)[number];

export const defaultTheme: Theme = 'cerberus';

// Keep these keys in sync with the inline script in app.html.
const modeKey = 'linkz-mode';
const themeKey = (mode: Mode) => `linkz-theme-${mode}`;

function isTheme(name: string | null | undefined): name is Theme {
	return themes.includes(name as Theme);
}

function load(key: string): string | null {
	try {
		return localStorage.getItem(key);
	} catch {
		return null; // Storage can be blocked (private mode).
	}
}

function store(key: string, value: string): void {
	try {
		localStorage.setItem(key, value);
	} catch {
		// Storage can be blocked (private mode); the value then lasts for this page only.
	}
}

/** currentMode returns the mode set on the document. */
export function currentMode(): Mode {
	return document.documentElement.dataset.mode === 'dark' ? 'dark' : 'light';
}

/** storedTheme returns the theme remembered for mode, or the default. */
export function storedTheme(mode: Mode): Theme {
	const name = load(themeKey(mode));
	return isTheme(name) ? name : defaultTheme;
}

/** setMode applies mode with its remembered theme and stores the mode. */
export function setMode(mode: Mode): Theme {
	const theme = storedTheme(mode);
	document.documentElement.dataset.mode = mode;
	document.documentElement.dataset.theme = theme;
	store(modeKey, mode);
	return theme;
}

/** setTheme applies theme and remembers it for mode. */
export function setTheme(mode: Mode, theme: Theme): void {
	document.documentElement.dataset.theme = theme;
	store(themeKey(mode), theme);
}
