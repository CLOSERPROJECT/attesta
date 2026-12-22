import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { paraglideVitePlugin } from '@inlang/paraglide-js';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vitest/config';
import { playwright } from '@vitest/browser-playwright';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

const orgFixturesDir = path.resolve(
	path.dirname(fileURLToPath(import.meta.url)),
	'../server/internal/org/fixtures'
);

// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
const runes = ({ filename }: { filename: string }) =>
	filename.split(/[/\\]/).includes('node_modules') ? undefined : true;

const paraglide = () =>
	paraglideVitePlugin({
		project: './project.inlang',
		outdir: './src/lib/paraglide',
		emitTsDeclarations: true,
		// Same order as the Go server's localeFromRequest (ADR-0017).
		strategy: ['cookie', 'globalVariable', 'preferredLanguage', 'baseLocale']
	});

const alias = {
	// Single Feragame plant fixture (Go //go:embed); SPA tests import via ?raw.
	'$org-fixtures': orgFixturesDir
};

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: { runes },
			adapter: adapter({
				pages: 'build',
				assets: 'build',
				fallback: 'index.html',
				strict: true
			}),
			paths: {
				base: '/app'
			}
		}),

		paraglide()
	],
	resolve: { alias },
	server: {
		host: true,
		port: Number(process.env.APP_PORT) || 5180,
		strictPort: true,
		hmr: {
			host: process.env.VITE_HMR_HOST || 'localhost'
		},
		fs: {
			allow: [orgFixturesDir]
		}
	},
	preview: {
		host: true,
		port: Number(process.env.APP_PORT) || 5180,
		strictPort: true
	},
	test: {
		expect: { requireAssertions: true },
		projects: [
			{
				// Not `extends`: SvelteKit's own plugin cannot serve Vitest's browser tester page.
				plugins: [tailwindcss(), svelte({ compilerOptions: { runes } }), paraglide()],
				resolve: { alias },
				test: {
					name: 'client',
					// Projects without `extends` do not inherit the root's test options.
					expect: { requireAssertions: true },
					browser: {
						enabled: true,
						provider: playwright(),
						instances: [{ browser: 'chromium', headless: true }]
					},
					include: ['src/**/*.svelte.{test,spec}.{js,ts}']
				}
			},

			{
				extends: './vite.config.ts',
				test: {
					name: 'server',
					environment: 'node',
					include: ['src/**/*.{test,spec}.{js,ts}'],
					exclude: ['src/**/*.svelte.{test,spec}.{js,ts}']
				}
			}
		]
	}
});
