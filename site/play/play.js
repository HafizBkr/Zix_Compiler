// Playground Zix : éditeur, exécution dans un Web Worker, partage par lien.
"use strict";
(function () {
	const $ = (id) => document.getElementById(id);
	const src = $("src"), hl = $("hl").firstChild, gutter = $("gutter");
	const output = $("output"), status = $("status"), timing = $("timing");
	const runBtn = $("run"), stopBtn = $("stop"), fmtBtn = $("fmt"), modeSel = $("mode");

	const DEFAULT_EN = `// Welcome to Zix: one value, one owner, no shared custody.
struct Person { name string, age int }

func introduce(p Person) {          // only reads p: it is borrowed
    print("I am", p.name, "and I am", p.age, "years old");
}

var alice = Person{name: "Alice", age: 30};
introduce(alice);
alice.age += 1;
introduce(alice);

var squares = [];
for i in range(1, 6) { squares = push(squares, i * i); }
print("squares:", squares);
`;
	const DEFAULT_FR = `// Bienvenue dans Zix : une valeur, un propriétaire, zéro garde alternée.
struct Personne { nom string, age int }

func presente(p Personne) {          // ne fait que lire p : il est emprunté
    print("Je suis", p.nom, "et j'ai", p.age, "ans");
}

var alice = Personne{nom: "Alice", age: 30};
presente(alice);
alice.age += 1;
presente(alice);

var carres = [];
for i in range(1, 6) { carres = push(carres, i * i); }
print("carrés :", carres);
`;

	// ---------------------------------------------------------- éditeur
	let badLines = new Set();
	function render() {
		const text = src.value;
		const lines = text.split("\n");
		let html = zixHighlight(text + (text.endsWith("\n") ? " " : ""));
		if (badLines.size) {
			html = html.split("\n").map((l, i) => (badLines.has(i + 1) ? `<span class="badline">${l || " "}</span>` : l)).join("\n");
		}
		hl.innerHTML = html;
		let g = "";
		for (let i = 1; i <= lines.length; i++) g += `<div${badLines.has(i) ? ' class="bad" data-line="' + i + '"' : ""}>${i}</div>`;
		gutter.innerHTML = g;
		src.style.height = "auto";
		src.style.height = src.scrollHeight + "px";
		src.style.width = "100%";
		if (src.scrollWidth > src.clientWidth) src.style.width = src.scrollWidth + 24 + "px";
	}
	// Garde le curseur visible dans l'éditeur. Le navigateur s'en charge mal :
	// il fait défiler avant que render() agrandisse le textarea (la ligne tapée
	// reste sous le bord) et ignore la gouttière collante qui cache le début
	// des lignes.
	const ed = $("editor");
	const measure = document.createElement("canvas").getContext("2d");
	function revealCaret() {
		if (document.activeElement !== src) return;
		const pos = src.selectionDirection === "backward" ? src.selectionStart : src.selectionEnd;
		const before = src.value.slice(0, pos);
		const row = before.split("\n").length - 1;
		let col = "";
		for (const ch of before.slice(before.lastIndexOf("\n") + 1)) col += ch === "\t" ? " ".repeat(4 - (col.length % 4)) : ch;
		const cs = getComputedStyle(src);
		measure.font = `${cs.fontStyle} ${cs.fontWeight} ${cs.fontSize} ${cs.fontFamily}`;
		const lh = parseFloat(cs.lineHeight), pt = parseFloat(cs.paddingTop), pl = parseFloat(cs.paddingLeft);
		const code = src.parentNode;
		const top = code.offsetTop + pt + row * lh, bottom = top + lh;
		const x = code.offsetLeft + pl + measure.measureText(col).width;
		const g = gutter.offsetWidth;
		if (row === 0 || top - pt < ed.scrollTop) ed.scrollTop = row === 0 ? 0 : top - pt;
		else if (bottom + pt > ed.scrollTop + ed.clientHeight) ed.scrollTop = bottom + pt - ed.clientHeight;
		const m = 3 * measure.measureText("0").width; // marge de quelques caractères
		if (!col || x - m < ed.scrollLeft + g) ed.scrollLeft = col ? Math.max(0, x - m - g) : 0;
		else if (x + m > ed.scrollLeft + ed.clientWidth) ed.scrollLeft = x + m - ed.clientWidth;
	}
	function setCode(text) {
		src.value = text;
		badLines = new Set();
		render();
		src.focus();
		src.setSelectionRange(0, 0);
		ed.scrollTop = ed.scrollLeft = 0;
	}
	function goToLine(n) {
		const lines = src.value.split("\n");
		let pos = 0;
		for (let i = 0; i < n - 1 && i < lines.length; i++) pos += lines[i].length + 1;
		src.focus();
		src.setSelectionRange(pos, pos + (lines[n - 1] || "").length);
		ed.scrollTop = Math.max(0, (n - 4) * 21);
		ed.scrollLeft = 0;
	}
	src.addEventListener("input", () => { badLines = new Set(); render(); revealCaret(); saveLocal(); });
	src.addEventListener("keydown", (e) => {
		if (/^(Arrow|Page|Home|End)/.test(e.key)) setTimeout(revealCaret); // après le défilement natif
		if (e.isComposing) return;
		if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
			e.preventDefault();
			run();
			return;
		}
		if (e.key === "Tab") {
			e.preventDefault();
			document.execCommand("insertText", false, "    ");
			return;
		}
		if (e.key === "Enter") { // garde l'indentation de la ligne
			const before = src.value.slice(0, src.selectionStart);
			const line = before.slice(before.lastIndexOf("\n") + 1);
			let ind = line.match(/^\s*/)[0];
			if (/\{\s*$/.test(line)) ind += "    ";
			e.preventDefault();
			document.execCommand("insertText", false, "\n" + ind);
			return;
		}
		// « } » en début de ligne indentée : retire un niveau d'indentation.
		if (e.key === "}" && !e.ctrlKey && !e.metaKey && !e.altKey && src.selectionStart === src.selectionEnd) {
			const pos = src.selectionStart;
			const lead = src.value.slice(src.value.lastIndexOf("\n", pos - 1) + 1, pos);
			if (/^ +$/.test(lead)) {
				e.preventDefault();
				src.setSelectionRange(pos - Math.min(4, lead.length), pos);
				document.execCommand("insertText", false, "}");
			}
		}
	});
	gutter.addEventListener("click", (e) => {
		const l = e.target.dataset && e.target.dataset.line;
		if (l) goToLine(+l);
	});

	// ---------------------------------------------------------- sortie
	function esc(s) { return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;"); }
	let outText = { 1: "", 2: "" }, outOrder = [];
	function showOutput() {
		let html = "";
		for (const [fd, text] of outOrder) {
			if (fd === 1) { html += esc(text); continue; }
			if (fd === 0) { html += `<span class="in">${esc(text)}</span>`; continue; } // réponse tapée
			html += esc(text).replace(/^(.*)$/gm, (l) => {
				if (/^\s*(hint:|\(former shared)/.test(l) || /^ {6}\S/.test(l)) return `<span class="hint">${l}</span>`;
				return `<span class="err">${l.replace(/line (\d+)/g, '<a class="line" data-line="$1">line $1</a>')}</span>`;
			});
		}
		const focused = inputEl && document.activeElement === inputEl;
		output.innerHTML = html || (inputEl ? "" : `<span class="muted">${t("(aucune sortie)", "(no output)")}</span>`);
		if (inputEl) {
			output.appendChild(inputEl);
			if (focused) inputEl.focus({ preventScroll: true });
		}
	}
	// input() sans entrée préremplie : un champ dans la sortie, Entrée envoie la ligne.
	let inputEl = null;
	function askLine() {
		inputEl = document.createElement("input");
		inputEl.type = "text";
		inputEl.className = "ask";
		inputEl.autocomplete = "off";
		inputEl.spellcheck = false;
		inputEl.placeholder = t("ta réponse, puis Entrée", "your answer, then Enter");
		inputEl.setAttribute("aria-label", t("Réponse au programme", "Answer to the program"));
		inputEl.addEventListener("keydown", (e) => {
			if (e.key !== "Enter" || e.isComposing) return;
			e.preventDefault();
			const line = inputEl.value;
			inputEl = null;
			outOrder.push([0, line + "\n"]);
			showOutput();
			worker.postMessage({ type: "stdin", text: line + "\n" });
		});
		showOutput();
		inputEl.focus();
	}
	output.addEventListener("click", (e) => {
		if (e.target.classList.contains("line")) goToLine(+e.target.dataset.line);
	});

	// ---------------------------------------------------------- exécution
	let module = null, worker = null, running = false, stopTimer = null, onDone = null;
	let extraFiles = {}; // modules importés par l'exemple chargé (ex. formes.zix)
	function newWorker() {
		worker = new Worker("worker.js");
		worker.onmessage = (e) => {
			const m = e.data;
			if (m.type === "out") {
				const last = outOrder[outOrder.length - 1];
				if (last && last[0] === m.fd) last[1] += m.text; else outOrder.push([m.fd, m.text]);
				showOutput();
			} else if (m.type === "input") {
				askLine();
			} else if (m.type === "done") {
				finish(m.code, m.ms);
			}
		};
	}
	function finish(code, ms) {
		running = false;
		if (inputEl) { inputEl.remove(); inputEl = null; } // arrêté pendant une question
		clearTimeout(stopTimer);
		stopBtn.hidden = true;
		runBtn.disabled = fmtBtn.disabled = false;
		// Worker neuf : une minuterie ou une goroutine du programme terminé ne
		// doit pas se réveiller pendant le suivant.
		worker.terminate();
		newWorker();
		const errText = outOrder.filter((o) => o[0] === 2).map((o) => o[1]).join("");
		badLines = new Set([...errText.matchAll(/line (\d+)/g)].map((m) => +m[1]));
		render();
		if (onDone) { const f = onDone; onDone = null; f(code); return; }
		if (!outOrder.length) showOutput();
		timing.textContent = ms != null ? `${code === 0 ? t("terminé", "done") : t("erreur", "error")} ${t("en", "in")} ${ms < 1000 ? Math.round(ms) + " ms" : (ms / 1000).toFixed(2) + " s"}` : "";
	}
	function start(args, title) {
		if (!module || running) return false;
		if (api.onRun) api.onRun();
		running = true;
		outOrder = [];
		output.innerHTML = '<span class="muted">…</span>';
		$("out-title").textContent = title;
		timing.textContent = "";
		runBtn.disabled = fmtBtn.disabled = true;
		stopTimer = setTimeout(() => { stopBtn.hidden = false; }, 400);
		onDone = null;
		// Dernière réponse préremplie sans retour à la ligne : c'est quand même une ligne complète.
		const stdin = $("stdin").value.replace(/([^\n])$/, "$1\n");
		worker.postMessage({ module, args, src: src.value, stdin, files: extraFiles, interactive: true });
		return true;
	}
	function run() {
		const mode = modeSel.value;
		const titles = { "": t("Sortie", "Output"), "-vm": t("Sortie (machine virtuelle)", "Output (virtual machine)"),
			"-check": t("Vérification", "Check"), "-c": t("C généré", "Generated C"), "-go": t("Go généré", "Generated Go") };
		if (!start(mode ? [mode] : [], titles[mode])) return;
		if (mode === "-c" || mode === "-go") {
			onDone = (code) => {
				const text = outOrder.map((o) => o[1]).join("");
				output.innerHTML = code === 0 ? esc(text) : "";
				if (code !== 0) showOutput();
				timing.textContent = code === 0 ? `${text.split("\n").length} ${t("lignes", "lines")}` : t("erreur", "error");
			};
		} else if (mode === "-check") {
			onDone = (code) => {
				if (code === 0) output.innerHTML = `<span class="ok">${t("✓ Programme valide : types et ownership vérifiés.", "✓ Valid program: types and ownership checked.")}</span>`;
				else showOutput();
				timing.textContent = "";
			};
		}
	}
	runBtn.onclick = run;
	stopBtn.onclick = () => {
		onDone = null; // finish() remplace le worker arrêté
		outOrder.push([2, t("\n[arrêté]\n", "\n[stopped]\n")]);
		showOutput();
		finish(130);
		timing.textContent = t("arrêté", "stopped");
	};
	fmtBtn.onclick = () => {
		if (!start(["-fmt"], t("Formatage", "Formatting"))) return;
		onDone = (code) => {
			const text = outOrder.filter((o) => o[0] === 1).map((o) => o[1]).join("");
			if (code === 0 && text) {
				src.select();
				document.execCommand("insertText", false, text); // annulable (Ctrl+Z)
				output.innerHTML = `<span class="ok">${t("✓ Code reformaté.", "✓ Code reformatted.")}</span>`;
			} else showOutput();
		};
	};

	// ---------------------------------------------------------- exemples
	const exSel = $("examples");
	for (const ex of window.ZIX_EXAMPLES || []) {
		const o = document.createElement("option");
		o.value = ex.file;
		o.textContent = window.ZIX_LANG === "en" && ex.title_en ? ex.title_en : ex.title;
		exSel.appendChild(o);
	}
	exSel.onchange = () => {
		const ex = (window.ZIX_EXAMPLES || []).find((x) => x.file === exSel.value);
		if (ex) {
			extraFiles = ex.files || {};
			setCode(ex.code);
			history.replaceState(null, "", location.pathname);
		}
		exSel.value = "";
	};

	// ---------------------------------------------------------- partage
	const b64u = (bytes) => btoa(String.fromCharCode(...bytes)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
	const unb64u = (s) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
	async function pipe(bytes, stream) {
		return new Uint8Array(await new Response(new Blob([bytes]).stream().pipeThrough(stream)).arrayBuffer());
	}
	async function encode(text) {
		const raw = new TextEncoder().encode(text);
		if (typeof CompressionStream !== "undefined") return "z=" + b64u(await pipe(raw, new CompressionStream("deflate-raw")));
		return "s=" + b64u(raw);
	}
	async function decode(hash) {
		const [k, v] = [hash.slice(0, 2), hash.slice(2)];
		if (k === "z=") return new TextDecoder().decode(await pipe(unb64u(v), new DecompressionStream("deflate-raw")));
		if (k === "s=") return new TextDecoder().decode(unb64u(v));
		return null;
	}
	function toast(msg) {
		const t = document.createElement("div");
		t.className = "toast";
		t.textContent = msg;
		document.body.appendChild(t);
		setTimeout(() => t.remove(), 2200);
	}
	$("share").onclick = async () => {
		const url = location.origin + location.pathname + "#" + (await encode(src.value));
		history.replaceState(null, "", url);
		try { await navigator.clipboard.writeText(url); toast(t("Lien copié dans le presse-papiers", "Link copied to the clipboard")); }
		catch (e) { toast(t("Lien dans la barre d'adresse", "Link is in the address bar")); }
	};
	function saveLocal() {
		if (api.saveHook) { api.saveHook(src.value); return; } // défi en cours : son propre brouillon
		try { localStorage.setItem("zix-play", src.value); } catch (e) { /* privé */ }
	}
	// API pour les défis (challenges.js).
	const api = window.ZixPlay = {
		getCode: () => src.value,
		setCode: (text) => setCode(text),
		module: () => module,
		saveHook: null,
		onRun: null,
		ready: null,
	};

	// ---------------------------------------------------------- démarrage
	(async () => {
		let initial = null;
		if (location.hash.length > 3) {
			try { initial = await decode(location.hash.slice(1)); } catch (e) { initial = null; }
		}
		if (initial == null) { try { initial = localStorage.getItem("zix-play"); } catch (e) { /* privé */ } }
		setCode(initial || (window.ZIX_LANG === "en" ? DEFAULT_EN : DEFAULT_FR));
		try {
			const resp = await fetch("zix.wasm");
			if (!resp.ok) throw new Error("zix.wasm : " + resp.status);
			module = WebAssembly.compileStreaming && resp.headers.get("content-type") === "application/wasm"
				? await WebAssembly.compileStreaming(resp)
				: await WebAssembly.compile(await resp.arrayBuffer());
			newWorker();
			runBtn.disabled = fmtBtn.disabled = false;
			if (api.ready) api.ready();
			status.textContent = window.ZIX_VERSION ? "zix " + window.ZIX_VERSION : t("Prêt", "Ready");
		} catch (e) {
			status.textContent = t("Impossible de charger Zix : ", "Could not load Zix: ") + e.message;
			status.classList.add("err");
		}
	})();
})();
