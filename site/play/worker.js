// Web Worker du playground : exécute zix (WebAssembly) hors du fil de la page ;
// la page peut l'arrêter à tout moment (boucle infinie) avec terminate().
"use strict";
importScripts("wasm_exec.js", "zixrun.js");

// Entrée interactive : le programme demande une ligne (« input »), la page
// la renvoie (« stdin »).
let pendingInput = null;
const askInput = () => new Promise((resolve) => {
	pendingInput = resolve;
	self.postMessage({ type: "input" });
});

self.onmessage = async (e) => {
	if (e.data.type === "stdin") {
		const r = pendingInput;
		pendingInput = null;
		if (r) r(e.data.text);
		return;
	}
	const { module, args, src, stdin, files, interactive } = e.data;
	const t0 = performance.now();
	try {
		const all = Object.assign({}, files || {}, { "/play/main.zix": src });
		const code = await runZix(module, args, { files: all, stdin, askInput: interactive ? askInput : null },
			(fd, text) => self.postMessage({ type: "out", fd, text }));
		self.postMessage({ type: "done", code, ms: performance.now() - t0 });
	} catch (err) {
		self.postMessage({ type: "out", fd: 2, text: "internal error: " + err + "\n" });
		self.postMessage({ type: "done", code: 2, ms: performance.now() - t0 });
	}
};
