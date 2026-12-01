// challenges.js — onglet « Défis » du playground : 30 défis présentés par des
// personnages, vérifiés en exécutant le programme (challenges-data.js).
// Progression et brouillons gardés dans le navigateur (localStorage).
"use strict";
(function () {
	const L = window.ZIX_LANG === "en" ? "en" : "fr";
	const T = (fr, en) => (L === "en" ? en : fr);
	const CH = window.ZIX_CHALLENGES || [];
	const $ = (id) => document.getElementById(id);
	const panel = $("defis"), output = $("output"), tabOut = $("tab-out"), tabDefis = $("tab-defis");
	const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
	const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;

	// st.done : défis réussis ; st.codes : brouillons ; st.solutions : code de
	// la première réussite et des suivantes ({ code, date }), jamais effacé
	// par « Recommencer ». Tout reste dans ce navigateur (localStorage).
	const fresh = () => ({ done: {}, codes: {}, solutions: {} });
	let st = fresh();
	try { st = Object.assign(st, JSON.parse(localStorage.getItem("zix-defis") || "{}")); } catch (e) { /* neuf */ }
	const save = () => { try { localStorage.setItem("zix-defis", JSON.stringify(st)); } catch (e) { /* privé */ } };
	let current = -1, freeCode = null, hints = 0, checking = false;

	// ------------------------------------------------------------ onglets
	function showTab(which) {
		const d = which === "defis";
		panel.hidden = !d;
		output.hidden = d;
		tabOut.classList.toggle("on", !d);
		tabDefis.classList.toggle("on", d);
		tabOut.setAttribute("aria-selected", String(!d));
		tabDefis.setAttribute("aria-selected", String(d));
		$("timing").hidden = d;
	}
	tabOut.onclick = () => showTab("out");
	tabDefis.onclick = () => { showTab("defis"); if (current < 0) renderList(); };
	window.ZixPlay.onRun = () => showTab("out");
	const doneCount = () => CH.filter((c) => st.done[c.id]).length;
	const updateCount = () => { $("defis-count").textContent = `${doneCount()}/${CH.length}`; };

	// ------------------------------------------------------------ liste
	function renderList() {
		const n = doneCount();
		let html = `<div class="defis-head"><h3>${T("30 défis, 30 personnages", "30 challenges, 30 characters")}</h3>
			<p class="muted">${T("Chaque personnage a un problème. Toi seul peux le résoudre (avec un peu de Zix).", "Each character has a problem. Only you can solve it (with a bit of Zix).")}</p>
			<div class="progress" role="progressbar" aria-valuemin="0" aria-valuemax="${CH.length}" aria-valuenow="${n}"><span style="width:${(100 * n) / CH.length}%"></span></div>
			<p class="muted small">${n}/${CH.length} ${T("réussis", "completed")}</p></div>`;
		if (n === CH.length) {
			html += `<div class="all-done">🏆 ${T("Tous les défis relevés ! Yao est fier de toi. Les autres aussi, mais ils le disent moins fort.", "All challenges completed! Yao is proud of you. So are the others, they just say it more quietly.")}</div>`;
		}
		html += `<div class="defis-grid">`;
		CH.forEach((c, i) => {
			const t = c[L];
			html += `<button class="defi-card${st.done[c.id] ? " done" : ""}" data-i="${i}" type="button">
				<span class="avatar" style="--c:${c.color}">${c.emoji}</span>
				<span class="meta"><span class="num">${T("Défi", "Challenge")} ${i + 1}${st.done[c.id] ? " · ✓" : ""}</span>
				<b>${esc(t.title)}</b><span class="who">${esc(t.who)}</span></span></button>`;
		});
		html += `</div>`;
		html += `<div class="save-box"><p class="small">💾 ${T("Ta progression et tes solutions sont sauvegardées <b>dans ce navigateur</b>, rien n'est envoyé. Pour les retrouver ailleurs, exporte-les puis importe le fichier.", "Your progress and solutions are saved <b>in this browser</b>; nothing is sent anywhere. To get them elsewhere, export them and import the file.")}</p>
			<div class="save-actions"><button class="btn export" type="button">⬇ ${T("Exporter ma progression", "Export my progress")}</button>
			<button class="btn import" type="button">⬆ ${T("Importer", "Import")}</button>
			<input type="file" accept="application/json,.json" class="import-file" hidden>
			${n > 0 ? `<button class="link reset-all" type="button">${T("Effacer ma progression", "Reset my progress")}</button>` : ""}</div></div>`;
		panel.innerHTML = html;
		panel.querySelector(".export").onclick = exportProgress;
		const file = panel.querySelector(".import-file");
		panel.querySelector(".import").onclick = () => file.click();
		file.onchange = () => { if (file.files[0]) importProgress(file.files[0]); };
		panel.querySelectorAll(".defi-card").forEach((b) => (b.onclick = () => open(+b.dataset.i)));
		const ra = panel.querySelector(".reset-all");
		if (ra) ra.onclick = () => {
			if (!confirm(T("Effacer la progression, les solutions et les brouillons des défis ?", "Erase your progress, solutions and challenge drafts?"))) return;
			st = fresh();
			save();
			updateCount();
			renderList();
		};
		panel.scrollTop = 0;
	}

	// ------------------------------------------------------------ sauvegarde
	function exportProgress() {
		const data = JSON.stringify({ zix: "defis", version: 1, date: new Date().toISOString(), ...st }, null, 1);
		const a = document.createElement("a");
		a.href = URL.createObjectURL(new Blob([data], { type: "application/json" }));
		a.download = "zix-defis-" + new Date().toISOString().slice(0, 10) + ".json";
		document.body.appendChild(a);
		a.click();
		a.remove();
		setTimeout(() => URL.revokeObjectURL(a.href), 1000);
	}
	// Fusionne un export : rien de ce qui est déjà ici n'est perdu.
	async function importProgress(f) {
		let d;
		try { d = JSON.parse(await f.text()); } catch (e) { d = null; }
		if (!d || d.zix !== "defis" || typeof d.done !== "object") {
			alert(T("Ce fichier n'est pas un export de progression Zix.", "This file is not a Zix progress export."));
			return;
		}
		const ids = new Set(CH.map((c) => c.id));
		let added = 0;
		for (const id of Object.keys(d.done || {})) if (ids.has(id) && d.done[id] && !st.done[id]) { st.done[id] = true; added++; }
		for (const [id, s] of Object.entries(d.solutions || {})) {
			if (ids.has(id) && s && typeof s.code === "string" && (!st.solutions[id] || (s.date || "") > (st.solutions[id].date || ""))) st.solutions[id] = { code: s.code, date: String(s.date || "") };
		}
		for (const [id, code] of Object.entries(d.codes || {})) if (ids.has(id) && typeof code === "string" && st.codes[id] == null) st.codes[id] = code;
		save();
		updateCount();
		renderList();
		alert(T(`Import terminé : ${added} défi(s) réussi(s) ajouté(s).`, `Import done: ${added} completed challenge(s) added.`));
	}
	const fmtDate = (iso) => { try { return new Date(iso).toLocaleDateString(L === "en" ? "en-GB" : "fr-FR", { day: "numeric", month: "long", year: "numeric" }); } catch (e) { return ""; } };

	// ------------------------------------------------------------ un défi
	function open(i) {
		if (current < 0) freeCode = window.ZixPlay.getCode();
		current = i;
		hints = 0;
		const c = CH[i];
		window.ZixPlay.saveHook = (code) => { st.codes[c.id] = code; save(); };
		window.ZixPlay.setCode(st.codes[c.id] != null ? st.codes[c.id] : c[L].starter);
		const u = new URL(location.href);
		u.searchParams.set("defi", c.id);
		history.replaceState(null, "", u.pathname + u.search);
		renderDetail();
		showTab("defis");
	}
	function quit() {
		current = -1;
		window.ZixPlay.saveHook = null;
		if (freeCode != null) window.ZixPlay.setCode(freeCode);
		freeCode = null;
		const u = new URL(location.href);
		u.searchParams.delete("defi");
		history.replaceState(null, "", u.pathname + u.search);
		renderList();
	}

	function renderDetail() {
		const c = CH[current], t = c[L];
		const stdin = t.runs[0].stdin;
		panel.innerHTML = `<div class="defi">
			<div class="defi-nav"><button class="link back" type="button">← ${T("Tous les défis", "All challenges")}</button>
				<span class="muted small">${T("Défi", "Challenge")} ${current + 1}/${CH.length}${st.done[c.id] ? " · ✓ " + T("réussi", "done") : ""}</span></div>
			<div class="perso"><span class="avatar big" style="--c:${c.color}">${c.emoji}</span>
				<div><div class="who">${esc(t.who)}</div><h3>${esc(t.title)}</h3></div></div>
			<div class="bubble">${esc(t.story)}</div>
			<div class="goal"><b>${T("Objectif", "Goal")}</b> ${esc(t.goal)}</div>
			<details class="expected"><summary>${T("Sortie attendue", "Expected output")}${stdin ? " " + T("(avec l'entrée", "(with input") + " « " + esc(stdin.trim()) + " »)" : ""}</summary><pre>${esc(t.runs[0].out)}</pre></details>
			<div class="defi-actions">
				<button class="btn primary verify" type="button">✔ ${T("Vérifier ma solution", "Check my solution")}</button>
				<button class="btn hint" type="button">💡 ${T("Indice", "Hint")}</button>
				<button class="btn restart" type="button" title="${T("Remettre le code de départ", "Restore the starting code")}">↺ ${T("Recommencer", "Start over")}</button>
			</div>
			<div class="hints"></div>
			<div class="result" aria-live="polite"></div>
			${mySolution(c)}
		</div>`;
		const q = (s) => panel.querySelector(s);
		bindSolution(c);
		q(".back").onclick = quit;
		q(".verify").onclick = verify;
		q(".hint").onclick = () => {
			if (hints < t.hints.length) hints++;
			q(".hints").innerHTML = t.hints.slice(0, hints).map((h, k) => `<p>💡 <b>${T("Indice", "Hint")} ${k + 1}</b> — ${esc(h)}</p>`).join("");
			if (hints >= t.hints.length) q(".hint").disabled = true;
		};
		q(".restart").onclick = () => {
			if (!confirm(T("Remettre le code de départ ? Ton brouillon sera perdu.", "Restore the starting code? Your draft will be lost."))) return;
			window.ZixPlay.setCode(t.starter);
			st.codes[c.id] = t.starter;
			save();
			q(".result").innerHTML = "";
		};
		panel.scrollTop = 0;
	}

	// Bloc « Ma solution » d'un défi réussi.
	function mySolution(c) {
		const s = st.solutions[c.id];
		if (!s) return st.done[c.id] ? `<p class="muted small my-sol-none">${T("Réussi avant la sauvegarde des solutions : vérifie-le à nouveau pour garder ta solution.", "Solved before solutions were saved: check it again to keep your solution.")}</p>` : "";
		return `<details class="my-sol"><summary>📜 ${T("Ma solution", "My solution")}${s.date ? " · " + T("réussie le", "solved on") + " " + esc(fmtDate(s.date)) : ""}</summary>
			<pre>${window.zixHighlight ? window.zixHighlight(s.code) : esc(s.code)}</pre>
			<button class="btn load-sol" type="button">${T("Remettre ma solution dans l'éditeur", "Put my solution back in the editor")}</button></details>`;
	}
	function bindSolution(c) {
		const b = panel.querySelector(".load-sol");
		if (b) b.onclick = () => {
			const s = st.solutions[c.id];
			if (!s) return;
			if (window.ZixPlay.getCode() !== s.code && !confirm(T("Remplacer le code de l'éditeur par ta solution ?", "Replace the editor code with your solution?"))) return;
			window.ZixPlay.setCode(s.code);
			st.codes[c.id] = s.code;
			save();
		};
	}
	function refreshSolution(c) {
		const old = panel.querySelector(".my-sol, .my-sol-none");
		const html = mySolution(c);
		if (old) old.outerHTML = html || "";
		else if (html) panel.querySelector(".defi").insertAdjacentHTML("beforeend", html);
		bindSolution(c);
	}

	// Exécute le programme dans un Web Worker à part (sortie capturée).
	function runCapture(src, stdin) {
		return new Promise((resolve) => {
			const w = new Worker("worker.js");
			let out = "", err = "";
			const timer = setTimeout(() => {
				w.terminate();
				resolve({ code: 124, out, err: err + T("\n[arrêté : plus de 8 secondes — une boucle infinie ?]", "\n[stopped: more than 8 seconds — an infinite loop?]") });
			}, 8000);
			w.onmessage = (e) => {
				const m = e.data;
				if (m.type === "out") { if (m.fd === 2) err += m.text; else out += m.text; }
				else if (m.type === "done") { clearTimeout(timer); w.terminate(); resolve({ code: m.code, out, err }); }
			};
			w.postMessage({ module: window.ZixPlay.module(), args: [], src, stdin });
		});
	}

	async function verify() {
		if (checking || !window.ZixPlay.module()) return;
		checking = true;
		const c = CH[current], t = c[L];
		const res = panel.querySelector(".result");
		const btn = panel.querySelector(".verify");
		btn.disabled = true;
		res.innerHTML = `<p class="muted">${c.emoji} ${T("Je regarde ça…", "Let me look at that…")}</p>`;
		let r;
		const code = window.ZixPlay.getCode();
		try { r = await window.zixCheckChallenge(t, code, runCapture); }
		finally { checking = false; btn.disabled = false; }
		if (current < 0 || CH[current] !== c) return;
		if (r.ok) {
			const first = !st.done[c.id];
			st.done[c.id] = true;
			st.solutions[c.id] = { code, date: new Date().toISOString() };
			save();
			refreshSolution(c);
			updateCount();
			const next = CH.findIndex((x, k) => k > current && !st.done[x.id]);
			const nextAny = next >= 0 ? next : CH.findIndex((x) => !st.done[x.id]);
			res.innerHTML = `<div class="win"><span class="avatar big" style="--c:${c.color}">${c.emoji}</span>
				<div><b>${T("Réussi !", "Solved!")}</b><p>${esc(t.win)}</p>
				${nextAny >= 0 ? `<button class="btn primary next" type="button">${T("Défi suivant", "Next challenge")} →</button>` : `<p>🏆 <b>${T("30/30 : tu as tout relevé !", "30/30: you did them all!")}</b></p>`}</div></div>`;
			const nb = res.querySelector(".next");
			if (nb) nb.onclick = () => open(nextAny);
			if (first) {
				confetti(c.emoji);
				// Statistiques anonymes (si activées) : défi réussi pour la première fois.
				if (window.goatcounter && window.goatcounter.count) {
					try { window.goatcounter.count({ path: "defi-reussi/" + c.id, title: "Défi réussi : " + c[L].who, event: true }); } catch (e) { /* bloqué */ }
				}
			}
			return;
		}
		let html;
		if (r.kind === "rule") {
			html = `<p><span class="avatar small" style="--c:${c.color}">${c.emoji}</span> ${esc(r.msg)}</p>`;
		} else if (r.kind === "error") {
			html = `<p><span class="avatar small" style="--c:${c.color}">${c.emoji}</span> ${T("Aïe, le programme ne passe pas :", "Ouch, the program doesn't get through:")}</p><pre class="err">${esc(r.err.trim())}</pre>
				<p class="muted small">${T("Lis le message (la ligne est indiquée), ou demande un indice.", "Read the message (the line is given), or ask for a hint.")}</p>`;
		} else {
			html = `<p><span class="avatar small" style="--c:${c.color}">${c.emoji}</span> ${T("Presque ! Ligne", "Almost! Output line")} ${r.line}${T(" de la sortie", "")}${r.stdin ? " " + T("(avec l'entrée", "(with input") + " « " + esc(r.stdin.trim()) + " »)" : ""} :</p>
				<table class="diff"><tr><th>${T("attendu", "expected")}</th><td><code>${esc(r.expected) || "<i>" + T("(rien)", "(nothing)") + "</i>"}</code></td></tr>
				<tr><th>${T("obtenu", "got")}</th><td><code>${esc(r.got) || "<i>" + T("(rien)", "(nothing)") + "</i>"}</code></td></tr></table>`;
		}
		res.innerHTML = `<div class="fail">${html}</div>`;
	}

	function confetti(emoji) {
		if (reduce) return;
		const box = document.createElement("div");
		box.className = "confetti";
		const set = ["🎉", "✨", "⭐", "🎊", emoji];
		for (let k = 0; k < 36; k++) {
			const s = document.createElement("span");
			s.textContent = set[k % set.length];
			s.style.left = Math.random() * 100 + "vw";
			s.style.animationDelay = Math.random() * 0.5 + "s";
			s.style.fontSize = 16 + Math.random() * 18 + "px";
			box.appendChild(s);
		}
		document.body.appendChild(box);
		setTimeout(() => box.remove(), 2600);
	}

	// ------------------------------------------------------------ démarrage
	updateCount();
	const p = new URLSearchParams(location.search);
	const wanted = CH.findIndex((c) => c.id === p.get("defi"));
	const start = () => {
		if (wanted >= 0) open(wanted);
		else if (p.has("defis")) { showTab("defis"); renderList(); }
	};
	if (window.ZixPlay.module()) start(); else window.ZixPlay.ready = start;
})();
