<script lang="ts">
	import Icon from '@iconify/svelte';
	import check from '@iconify-icons/lucide/check';
	import moon from '@iconify-icons/lucide/moon';
	import palette from '@iconify-icons/lucide/palette';
	import sun from '@iconify-icons/lucide/sun';
	import { Menu, Portal } from '@skeletonlabs/skeleton-svelte';
	import {
		currentMode,
		setMode,
		setTheme,
		themes,
		type Mode,
		type Theme
	} from '#lib/appearance.ts';
	import { appearance } from '#lib/data.svelte.ts';

	const mode = $derived(appearance.mode);
	// Also repairs an unknown theme name the early script in app.html applied.
	let theme = $state<Theme>(setMode(currentMode()));

	const otherMode = $derived<Mode>(mode === 'dark' ? 'light' : 'dark');

	function toggleMode() {
		appearance.mode = otherMode;
		theme = setMode(appearance.mode);
	}

	function pickTheme(name: Theme) {
		theme = name;
		setTheme(mode, name);
	}

	function title(name: string): string {
		return name.charAt(0).toUpperCase() + name.slice(1);
	}
</script>

<div class="flex items-center gap-1">
	<!-- Shows the current mode; a click switches to the other one. -->
	<button
		type="button"
		class="btn-icon hover:preset-tonal"
		onclick={toggleMode}
		aria-label="Switch to {otherMode} mode"
		title="Switch to {otherMode} mode"
	>
		<Icon icon={mode === 'dark' ? moon : sun} class="size-5" aria-hidden="true" />
	</button>

	<Menu>
		<Menu.Trigger
			class="btn-icon hover:preset-tonal"
			aria-label="Choose theme for {mode} mode"
			title="Choose theme for {mode} mode"
		>
			<Icon icon={palette} class="size-5" aria-hidden="true" />
		</Menu.Trigger>
		<Portal>
			<!-- Above the sticky header (z-20), which would otherwise cover the top edge. -->
			<Menu.Positioner class="z-50">
				<Menu.Content class="max-h-[70vh] w-40 overflow-y-auto text-sm">
					{#each themes as name (name)}
						<Menu.OptionItem
							class="py-1"
							type="radio"
							value={name}
							checked={name === theme}
							onCheckedChange={() => pickTheme(name)}
						>
							<Menu.ItemText>{title(name)}</Menu.ItemText>
							<Menu.ItemIndicator class="ml-auto">
								<Icon icon={check} class="size-4" aria-hidden="true" />
							</Menu.ItemIndicator>
						</Menu.OptionItem>
					{/each}
				</Menu.Content>
			</Menu.Positioner>
		</Portal>
	</Menu>
</div>
