import { loadAccess } from './linkz.ts';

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

/** A restart can disconnect the POST. Never replay it, only check the running server. */
export async function upgradeLinkz(
	version: string,
	tag: string,
	fetchFn: typeof fetch = fetch
): Promise<string> {
	const response = await fetchFn('/upgrade', {
		method: 'POST',
		headers: { 'X-Linkz-Upgrade': '1', 'X-Linkz-Release': tag },
		signal: AbortSignal.timeout(16 * 60_000)
	}).catch(() => undefined);
	if (response && !response.ok) {
		const body = await response.json().catch(() => null);
		throw new Error(body?.error || `Upgrade failed (HTTP ${response.status}).`);
	}

	const deadline = Date.now() + 90_000;
	do {
		try {
			const access = await loadAccess((url) =>
				fetchFn(url, { cache: 'no-store', signal: AbortSignal.timeout(3000) })
			);
			const running = 'v' + access.version.split(' ')[0].replace(/^v/, '');
			if (isNewer(running, version) && !isNewer(tag, running)) return running;
			if (response?.status === 200) break;
		} catch {
			// Linkz may still be restarting.
		}
		await new Promise((resolve) => setTimeout(resolve, 2000));
	} while (Date.now() < deadline);
	throw new Error(
		'Could not confirm a newer version. Check the server log and restart Linkz if needed.'
	);
}
