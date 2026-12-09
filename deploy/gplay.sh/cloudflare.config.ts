import { bindings, defineConfig } from "cf/config";

export default defineConfig({
	worker: {
		name: "gplay-site",
		compatibilityDate: "2026-05-01",
		entrypoint: "worker.js",
		workersDev: false,
		observability: {
			enabled: true,
		},
		assets: {
			htmlHandling: "auto-trailing-slash",
			notFoundHandling: "404-page",
			runWorkerFirst: true,
		},
		env: {
			ASSETS: bindings.assets(),
		},
	},
});
