// news.js — fenêtre « Nouveautés » : la dernière entrée des notes de version
// (RELEASE_NOTES.md, extraite par cmd/zix-site dans news-data.js).
//
// Elle s'ouvre une fois par entrée : l'identifiant de la dernière entrée lue est
// gardé dans le navigateur (localStorage), donc elle revient seulement quand les
// notes changent. ?nouveautes (ou ?news) dans l'adresse l'ouvre toujours ; le
// lien « Nouveautés » de l'en-tête la rouvre. Elle passe avant tout : en haut
// de l'écran, au-dessus du reste, et la visite guidée attend qu'elle soit fermée
// (ZixNews.after).
"use strict";
(function (root) {
	const KEY = "zix-news";
	const tr = (fr, en) => (root.t ? root.t(fr, en) : fr);
	const base = (document.currentScript && document.currentScript.src || location.href).replace(/[^/]*$/, "");
	let open = null;
	let pending = false;   // ouverte, ou sur le point de s'ouvrir
	const waiting = [];    // appelés à la fermeture (visite guidée)

	// Styles ici plutôt que dans style.css : la fenêtre reste une fenêtre même
	// si le navigateur sert une ancienne style.css de son cache.
	const style = document.createElement("style");
	style.textContent = `
.news-shade { position: fixed; inset: 0; z-index: 5000; background: rgba(10, 12, 11, 0.58); display: flex; align-items: flex-start; justify-content: center; padding: calc(var(--top-h, 58px) + 16px) 16px 16px; }
.news-pop { width: min(680px, 100%); max-height: calc(100vh - var(--top-h, 58px) - 32px); display: flex; flex-direction: column; background: var(--panel); color: var(--text); border: 1px solid var(--line); border-radius: 10px; box-shadow: 0 18px 50px rgba(0, 0, 0, 0.3); font: 15px/1.55 var(--sans); }
.news-head { display: flex; align-items: flex-start; gap: 12px; padding: 16px 20px 10px; border-bottom: 1px solid var(--line); }
.news-head > div { flex: 1; min-width: 0; }
.news-kicker { font-size: 12px; color: var(--accent); font-weight: 700; letter-spacing: 0.04em; text-transform: uppercase; }
.news-kicker span { color: var(--muted); font-weight: 400; text-transform: none; }
.news-head h2 { margin: 2px 0 0; font-size: 19px; border: 0; padding: 0; }
.news-x { border: 0; background: none; color: var(--muted); font-size: 24px; line-height: 1; cursor: pointer; padding: 0 4px; }
.news-x:hover { color: var(--text); }
.news-body { overflow: auto; padding: 4px 20px 8px; }
.news-body { scrollbar-width: thin; scrollbar-color: color-mix(in srgb, var(--muted) 45%, transparent) transparent; }
.news-body::-webkit-scrollbar { width: 10px; }
.news-body::-webkit-scrollbar-thumb { background: color-mix(in srgb, var(--muted) 45%, transparent); border-radius: 10px; border: 3px solid transparent; background-clip: padding-box; }
.news-body::-webkit-scrollbar-thumb:hover { background-color: color-mix(in srgb, var(--muted) 75%, transparent); }
.news-body p { margin: 12px 0 4px; }
.news-body ul { margin: 4px 0 8px; padding-left: 20px; }
.news-body li { margin: 4px 0; }
.news-body code { font-size: 0.88em; }
.news-update { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; padding: 10px 20px; border-top: 1px solid var(--line); background: color-mix(in srgb, var(--accent) 7%, var(--panel)); font-size: 14px; }
.news-update code { font-size: 0.95em; padding: 3px 8px; }
.news-update .copy { border: 1px solid var(--accent); background: var(--accent); color: var(--accent-ink); border-radius: 6px; padding: 3px 10px; font: 500 13px var(--sans); cursor: pointer; }
.news-foot { display: flex; align-items: center; gap: 12px; padding: 12px 20px; border-top: 1px solid var(--line); }
.news-foot a { flex: 1; color: var(--accent); font-size: 14px; }
.news-ok { border: 1px solid var(--accent); background: var(--accent); color: var(--accent-ink); border-radius: 6px; padding: 7px 16px; font: 500 14px var(--sans); cursor: pointer; }
.top nav a.news-link.new::after { content: ""; display: inline-block; width: 7px; height: 7px; margin-left: 5px; border-radius: 50%; background: var(--accent); vertical-align: 2px; }
@media (max-width: 700px) { .news-head, .news-body, .news-foot { padding-left: 14px; padding-right: 14px; } .news-pop { max-height: 88vh; } }
`;
	document.head.appendChild(style);

	const seen = () => { try { return localStorage.getItem(KEY); } catch (e) { return null; } };
	const markSeen = (id) => { try { localStorage.setItem(KEY, id); } catch (e) { /* privé */ } };

	// md.js (rendu Markdown) n'est chargé que par la page de documentation.
	function withMarkdown(cb) {
		if (root.renderMarkdown) return cb();
		const s = document.createElement("script");
		s.src = base + "docs/md.js";
		s.onload = cb;
		document.head.appendChild(s);
	}

	function close() {
		if (!open) return;
		markSeen(root.ZIX_NEWS.id);
		open.remove();
		document.removeEventListener("keydown", onKey, true);
		if (open.back) open.back.focus();
		open = null;
		pending = false;
		waiting.splice(0).forEach((f) => f());
	}

	function onKey(e) {
		if (e.key === "Escape") { e.preventDefault(); close(); }
	}

	function show() {
		const n = root.ZIX_NEWS;
		if (!n || open) return;
		pending = true;
		withMarkdown(() => {
			const shade = document.createElement("div");
			shade.className = "news-shade";
			shade.innerHTML = `<div class="news-pop" role="dialog" aria-modal="true" aria-labelledby="news-title">
	<div class="news-head">
		<div><div class="news-kicker">${tr("Nouveautés", "What's new")}</div>
		<h2 id="news-title"></h2></div>
		<button type="button" class="news-x" aria-label="${tr("Fermer", "Close")}">×</button>
	</div>
	<div class="news-body"></div>
	<div class="news-update"><b>${tr("Mettre à jour", "Update")}</b> <code>zix -update</code>
		<button type="button" class="copy" data-copy="zix -update">${tr("Copier", "Copy")}</button>
		<span>${tr("(ou relancer la commande d'installation)", "(or run the install command again)")}</span></div>
	<div class="news-foot">
		<a href="${base}docs/?doc=${tr("RELEASE_NOTES", "RELEASE_NOTES.en")}">${tr("Toutes les notes de version", "All release notes")}</a>
		<button type="button" class="news-ok">${tr("Compris", "Got it")}</button>
	</div>
</div>`;
			const en = root.ZIX_LANG === "en" && n.md_en;
			shade.querySelector("#news-title").textContent = en ? n.title_en : n.title;
			shade.querySelector(".news-body").innerHTML = root.renderMarkdown(en ? n.md_en : n.md, (u) => u).html;
			shade.addEventListener("click", (e) => { if (e.target === shade) close(); });
			shade.querySelector(".news-x").onclick = close;
			shade.querySelector(".news-ok").onclick = close;
			shade.back = document.activeElement;
			document.body.appendChild(shade);
			document.addEventListener("keydown", onKey, true);
			open = shade;
			shade.querySelector(".news-ok").focus();
		});
	}

	function setup() {
		const n = root.ZIX_NEWS;
		if (!n) return;
		const nav = document.querySelector(".top nav");
		if (nav) {
			const a = document.createElement("a");
			a.href = "#";
			a.className = "news-link" + (seen() === n.id ? "" : " new");
			a.textContent = tr("Nouveautés", "What's new");
			a.onclick = (e) => { e.preventDefault(); a.classList.remove("new"); show(); };
			nav.insertBefore(a, nav.querySelector(".gh"));
		}
		const asked = /[?&](nouveautes|news)\b/.test(location.search);
		if (asked || seen() !== n.id) show();
	}

	// Boutons « Copier » (data-copy="texte") : accueil et fenêtre Nouveautés.
	document.addEventListener("click", (e) => {
		const b = e.target.closest && e.target.closest("[data-copy]");
		if (!b) return;
		const text = b.getAttribute("data-copy");
		const done = () => {
			const label = b.textContent;
			b.textContent = tr("Copié !", "Copied!");
			setTimeout(() => { b.textContent = label; }, 1500);
		};
		const fallback = () => { // http://, ancien navigateur
			const ta = document.createElement("textarea");
			ta.value = text;
			document.body.appendChild(ta);
			ta.select();
			try { document.execCommand("copy"); done(); } catch (_) {}
			ta.remove();
		};
		if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(text).then(done, fallback);
		else fallback();
	});

	if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", setup);
	else setup();
	// after(f) : f tout de suite, ou à la fermeture de la fenêtre si elle est là.
	const after = (f) => { if (pending) waiting.push(f); else f(); };
	root.ZixNews = { show, close, after };
})(window);
