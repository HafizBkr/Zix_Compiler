// Web Worker du playground : exécute zix (WebAssembly) hors du fil de la page ;
// la page peut l'arrêter à tout moment (boucle infinie) avec terminate().
"use strict";
importScripts("wasm_exec.js", "zixrun.js");

self.onmessage = async (e) => {
	const { module, args, src, stdin, files } = e.data;
	const t0 = performance.now();
	try {
		const all = Object.assign({}, files || {}, { "/play/main.zix": src });
		const code = await runZix(module, args, { files: all, stdin },
			(fd, text) => self.postMessage({ type: "out", fd, text }));
		self.postMessage({ type: "done", code, ms: performance.now() - t0 });
	} catch (err) {
		self.postMessage({ type: "out", fd: 2, text: "internal error: " + err + "\n" });
		self.postMessage({ type: "done", code: 2, ms: performance.now() - t0 });
	}
};
