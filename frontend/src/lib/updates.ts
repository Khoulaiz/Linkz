export const releases = 'https://github.com/Khoulaiz/Linkz/releases';
export const stableTag = /^v\d+\.\d+\.\d+$/;

export interface Release {
	tag: string;
	archive?: string;
}

/** Compare numeric release components, ignoring the commit shown after the version. */
export function isNewer(tag: string, version: string): boolean {
	const installed = version.split(' ')[0].replace(/^v/, '');
	const [base, pre] = installed.split('-');
	if (!stableTag.test(tag) || !stableTag.test('v' + base)) return false;
	const order = tag.slice(1).localeCompare(base, 'en', { numeric: true });
	return order > 0 || (order === 0 && !!pre);
}

export async function latestRelease(
	archive?: string,
	fetchFn: typeof fetch = fetch
): Promise<Release> {
	const response = await fetchFn('https://api.github.com/repos/Khoulaiz/Linkz/releases/latest', {
		credentials: 'omit',
		referrerPolicy: 'no-referrer',
		cache: 'no-cache',
		signal: AbortSignal.timeout(10000)
	});
	if (!response.ok) throw new Error(`GitHub returned ${response.status}.`);
	const release = await response.json();
	if (
		!release ||
		release.draft ||
		release.prerelease ||
		typeof release.tag_name !== 'string' ||
		!stableTag.test(release.tag_name)
	) {
		throw new Error('GitHub did not return a stable Linkz release.');
	}
	const found =
		archive &&
		Array.isArray(release.assets) &&
		release.assets.some((asset: { name: string }) => asset?.name === archive);
	return { tag: release.tag_name, archive: found ? archive : undefined };
}
