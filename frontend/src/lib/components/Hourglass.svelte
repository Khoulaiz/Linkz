<script lang="ts">
	import Icon from '@iconify/svelte';
	import hourglassIcon from '@iconify-icons/lucide/hourglass';

	// Marks a bookmark that expires, or a folder whose new bookmarks do.
	let { text, class: className = '' }: { text: string; class?: string } = $props();
</script>

<!-- As wide as an icon button, to be in line with them. -->
<span class="flex w-6 shrink-0 justify-center text-warning-700-300 {className}" title={text}>
	<Icon icon={hourglassIcon} class="size-4.5" aria-hidden="true" />
	<span class="sr-only">{text}</span>
</span>
