import { pbkdf2Async } from '@noble/hashes/pbkdf2.js';
import { hmac } from '@noble/hashes/hmac.js';
import { sha256 } from '@noble/hashes/sha2.js';
import { type Access, loadAccess } from './linkz.ts';

export const releases = 'https://github.com/Khoulaiz/Linkz/releases';
export const stableTag = /^v\d+\.\d+\.\d+$/;

export interface Release {
	tag: string;
	archive?: string;
}

/** A proxy can make remote requests look local. Require explicit permission away from localhost. */
export function upgradeInstallation(access: Access | undefined, hostname: string) {
	if (!access?.write) return;
	if (
		access.installation?.remoteUpdates ||
		['localhost', '127.0.0.1', '[::1]'].includes(hostname)
	) {
		return access.installation;
	}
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
	fetchFn: typeof fetch = fetch,
	adminPassword = ''
): Promise<string> {
	const headers: Record<string, string> = { 'X-Linkz-Upgrade': '1', 'X-Linkz-Release': tag };
	if (adminPassword) {
		// The page may be older than the challenge. Get a fresh one only on submission.
		const access = await loadAccess((url) =>
			fetchFn(url, { cache: 'no-store', redirect: 'error' })
		);
		const challenge = access.installation?.adminChallenge;
		if (!challenge) throw new Error('Upgrade permissions changed. Reload Linkz and try again.');
		const utf8 = new TextEncoder();
		const salt = access.installation?.adminSalt;
		const key = salt
			? await pbkdf2Async(sha256, utf8.encode(adminPassword), utf8.encode(salt), {
					c: 600_000,
					dkLen: 32
				})
			: utf8.encode(adminPassword);
		const proof = hmac(sha256, key, utf8.encode(`Linkz upgrade\n${challenge}\n${tag}`));
		key.fill(0);
		headers['X-Linkz-Challenge'] = challenge;
		headers['X-Linkz-Proof'] = btoa(String.fromCharCode(...proof))
			.replaceAll('+', '-')
			.replaceAll('/', '_')
			.replace(/=+$/, '');
	}
	const response = await fetchFn('/upgrade', {
		method: 'POST',
		headers,
		redirect: 'error',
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
