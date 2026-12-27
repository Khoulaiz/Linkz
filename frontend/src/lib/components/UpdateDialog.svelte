<script lang="ts">
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import { onMount, untrack } from 'svelte';
	import { load, store } from '#lib/appearance.ts';
	import {
		isNewer,
		latestRelease,
		releases,
		stableTag,
		upgradeLinkz,
		type Release
	} from '#lib/updates.ts';
	import type { Access } from '#lib/linkz.ts';

	let {
		version,
		installation,
		open = $bindable(false)
	}: {
		version: string;
		installation: Access['installation'];
		open: boolean;
	} = $props();

	const brew = 'brew update && brew upgrade --cask linkz';
	const autoKey = 'linkz-update-checks';
	const lastKey = 'linkz-last-update-check';
	const day = 86400000;
	const development = $derived(installation?.kind === 'development');
	let automatic = $state(false);
	let latest = $state<Release>();
	let busy = $state(false);
	let error = $state('');
	let upgrading = $state(false);
	let upgraded = $state('');
	let upgradeError = $state('');
	let adminPassword = $state('');
	const needsAdmin = $derived(!!installation?.adminChallenge);
	let copyStatus = $state('');
	let checkedAt = 0;
	const available = $derived(!upgraded && latest && !development && isNewer(latest.tag, version));

	$effect(() => {
		if (open) void untrack(check);
		else adminPassword = '';
	});

	async function check() {
		if (busy || upgrading || upgraded) return;
		busy = true;
		error = '';
		upgradeError = '';
		checkedAt = Date.now();
		if (automatic) store(lastKey, JSON.stringify({ time: checkedAt, ...latest }));
		try {
			latest = await latestRelease(installation?.archive);
			if (automatic) store(lastKey, JSON.stringify({ time: checkedAt, ...latest }));
		} catch (e) {
			error = e instanceof Error ? e.message : 'Could not reach GitHub.';
		} finally {
			busy = false;
		}
	}

	// New tabs share the last check. Record the attempt before fetching so an
	// offline browser won't retry on every new tab.
	let timer: ReturnType<typeof setTimeout>;
	function schedule() {
		clearTimeout(timer);
		automatic = load(autoKey) === 'true';
		if (!automatic || development || upgraded) return;
		try {
			const cached = JSON.parse(load(lastKey) ?? 'null');
			if (
				Number.isSafeInteger(cached?.time) &&
				cached.time >= checkedAt &&
				cached.time <= Date.now()
			) {
				checkedAt = cached.time;
				if (typeof cached.tag === 'string' && stableTag.test(cached.tag)) {
					latest = {
						tag: cached.tag,
						archive: cached.archive === installation?.archive ? installation?.archive : undefined
					};
				}
			}
		} catch {
			// Ignore damaged browser storage.
		}
		if (Date.now() - checkedAt >= day) void check();
		timer = setTimeout(schedule, Math.max(60_000, checkedAt + day - Date.now()));
	}
	onMount(() => {
		schedule();
		return () => clearTimeout(timer);
	});

	async function upgrade() {
		if (busy || upgrading || upgraded || !available || !latest || (needsAdmin && !adminPassword))
			return;
		const password = needsAdmin ? adminPassword : '';
		adminPassword = '';
		upgrading = true;
		upgradeError = '';
		try {
			upgraded = await upgradeLinkz(version, latest.tag, fetch, password);
		} catch (e) {
			upgradeError = e instanceof Error ? e.message : 'Upgrade failed.';
		} finally {
			upgrading = false;
		}
	}

	async function copy() {
		try {
			await navigator.clipboard.writeText(brew);
			copyStatus = 'Copied';
		} catch {
			copyStatus = 'Select the command and copy it manually.';
		}
	}
</script>

<svelte:window
	onstorage={(e) => {
		if (e.key === autoKey || e.key === lastKey || e.key === null) schedule();
	}}
/>

<Dialog
	{open}
	onOpenChange={(e) => {
		open = e.open;
		copyStatus = '';
	}}
>
	<Dialog.Trigger
		class="inline-flex cursor-pointer items-center gap-1 text-xs hover:underline max-md:leading-none {available
			? 'font-semibold text-primary-700-300'
			: 'text-surface-600-400'}"
		title="Linkz {version} · Check for updates"
		aria-label={available
			? `Linkz ${latest?.tag} available. View update`
			: `Linkz ${version}. Check for updates`}
	>
		{upgraded || version.split(' ')[0]}
		{#if available}<span class="badge preset-filled-primary-500">Update</span>{/if}
	</Dialog.Trigger>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<Dialog.Content
				class="max-h-[90dvh] w-full max-w-md space-y-4 overflow-y-auto card bg-surface-100-900 p-6 shadow-xl"
			>
				<Dialog.Title class="h4">Linkz updates</Dialog.Title>
				<Dialog.Description class="text-sm">
					Server version {upgraded || version}
				</Dialog.Description>
				<div class="space-y-2 text-sm" role="status">
					{#if upgraded}
						<p>Linkz {upgraded} is running.</p>
						<button class="btn preset-filled-primary-500" onclick={() => location.reload()}>
							Reload Linkz
						</button>
					{:else if upgrading}
						{#if installation?.kind === 'homebrew'}
							<p>Updating Homebrew and upgrading Linkz. The server may restart.</p>
						{:else}
							<p>Downloading and verifying Linkz. The server will restart.</p>
						{/if}
					{:else if latest}
						<p class="font-semibold">
							{available
								? `Linkz ${latest.tag} is available`
								: development
									? `Latest release ${latest.tag}`
									: 'No newer stable release found.'}
						</p>
						<a class="anchor" href="{releases}/tag/{latest.tag}" target="_blank" rel="noreferrer">
							Release notes for {latest.tag}
						</a>
					{/if}
					{#if error}<p class="text-error-700-300" role="alert">
							Could not check for updates. {error}
						</p>{/if}
				</div>
				{#if upgradeError}<p class="text-error-700-300" role="alert">{upgradeError}</p>{/if}
				{#if available && !upgrading}
					<div class="space-y-2 rounded-container bg-surface-200-800 p-4 text-sm">
						{#if needsAdmin && (installation?.kind === 'homebrew' || (installation?.kind === 'standalone' && latest?.archive))}
							<label class="label">
								<span>Admin password</span>
								<input
									class="input"
									type="password"
									autocomplete="off"
									bind:value={adminPassword}
									required
								/>
							</label>
						{/if}
						{#if !installation}
							<p>
								Log in to the server running Linkz. For a standalone installation, run
								<code class="select-all">Linkz -update</code> there. For Homebrew, run
								<code class="select-all">{brew}</code> there.
							</p>
						{:else if installation.kind === 'homebrew'}
							<p>
								This updates Homebrew on the server, then upgrades Linkz. The server may restart.
							</p>
							<button
								type="button"
								class="btn preset-filled-primary-500"
								disabled={busy ||
									!!error ||
									window.top !== window.self ||
									(needsAdmin && !adminPassword)}
								onclick={upgrade}
							>
								Upgrade with Homebrew
							</button>
							<p>Or run this command in a terminal on the server.</p>
							<div class="flex flex-wrap items-center justify-between gap-2">
								<code class="select-all">{brew}</code>
								<button type="button" class="btn preset-tonal btn-sm" onclick={copy}>
									Copy command
								</button>
							</div>
							{#if copyStatus}<p role="status">{copyStatus}</p>{/if}
						{:else if installation.kind === 'standalone'}
							{#if latest?.archive}
								<p>
									Linkz will verify the download, replace the server executable and restart. Your
									bookmarks and settings stay in place.
								</p>
								<button
									type="button"
									class="btn preset-filled-primary-500"
									disabled={busy ||
										!!error ||
										window.top !== window.self ||
										(needsAdmin && !adminPassword)}
									onclick={upgrade}
								>
									Upgrade to {latest.tag}
								</button>
								<a
									class="block anchor"
									href="{releases}/download/{latest.tag}/{latest.archive}"
									rel="noreferrer"
								>
									Download {latest.archive} for manual installation
								</a>
							{:else}
								<p>No matching archive is available for this server.</p>
							{/if}
						{:else}
							<p>On the server, use the same method you used to install Linkz.</p>
						{/if}
					</div>
				{/if}
				<a class="block anchor" href={releases} target="_blank" rel="noreferrer">
					All releases on GitHub
				</a>
				{#if !development}
					<label class="flex items-center gap-2 text-sm">
						<input
							type="checkbox"
							class="checkbox"
							checked={automatic}
							onchange={(e) => {
								if (e.currentTarget.checked && latest)
									store(lastKey, JSON.stringify({ time: checkedAt, ...latest }));
								store(autoKey, String(e.currentTarget.checked));
								schedule();
								e.currentTarget.checked = automatic;
								if (!automatic && load(autoKey) === null) error = 'Browser storage is unavailable.';
							}}
						/>
						Check GitHub daily in this browser
					</label>
				{/if}
				<p class="text-xs text-surface-600-400">
					Checks contact GitHub for public release information. Your bookmarks stay on this server.
					Nothing installs automatically.
				</p>
				<footer class="flex flex-wrap justify-end gap-2">
					<Dialog.CloseTrigger class="btn preset-tonal">Close</Dialog.CloseTrigger>
					<button
						type="button"
						class="btn preset-filled-primary-500"
						disabled={busy || upgrading || !!upgraded}
						onclick={check}
					>
						{busy ? 'Checking…' : 'Check again'}
					</button>
				</footer>
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>
