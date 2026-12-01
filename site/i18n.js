// i18n.js — français / anglais sur tout le site. À charger dans <head>.
//
// Langue : ?lang=en|fr dans l'adresse, sinon le choix mémorisé, sinon celle du
// navigateur (français si elle commence par « fr », anglais sinon).
//   - <x data-l="fr">…</x><x data-l="en">…</x> : blocs traduits (CSS, sans flash) ;
//   - data-en="texte" : texte remplacé en anglais (boutons, options, liens) ;
//   - data-en-placeholder / data-en-title / data-en-aria-label : attributs ;
//   - t(fr, en) : chaîne dans les scripts.
"use strict";
(function (root) {
	let lang = null;
	const q = new URLSearchParams(location.search).get("lang");
	if (q === "fr" || q === "en") {
		lang = q;
		try { localStorage.setItem("zix-lang", q); } catch (e) { /* privé */ }
	}
	if (!lang) { try { lang = localStorage.getItem("zix-lang"); } catch (e) { /* privé */ } }
	if (lang !== "fr" && lang !== "en") lang = /^fr\b/i.test(navigator.language || "") ? "fr" : "en";
	const html = document.documentElement;
	html.lang = lang;
	html.dataset.lang = lang;
	root.ZIX_LANG = lang;
	root.t = (fr, en) => (lang === "en" ? en : fr);

	function apply() {
		if (lang === "en") {
			document.querySelectorAll("[data-en]").forEach((e) => { e.textContent = e.dataset.en; });
			for (const attr of ["placeholder", "title", "aria-label", "content"]) {
				document.querySelectorAll(`[data-en-${attr}]`).forEach((e) => e.setAttribute(attr, e.getAttribute(`data-en-${attr}`)));
			}
			const tt = document.querySelector("title[data-en]");
			if (tt) document.title = tt.dataset.en;
		}
		// Sélecteur de langue dans l'en-tête.
		const top = document.querySelector(".top");
		if (top && !top.querySelector(".lang-switch")) {
			const box = document.createElement("div");
			box.className = "lang-switch";
			box.setAttribute("role", "group");
			box.setAttribute("aria-label", lang === "en" ? "Language" : "Langue");
			for (const l of ["fr", "en"]) {
				const b = document.createElement("button");
				b.type = "button";
				b.textContent = l.toUpperCase();
				b.lang = l;
				b.title = l === "fr" ? "Français" : "English";
				b.setAttribute("aria-pressed", String(l === lang));
				if (l === lang) b.className = "on";
				b.onclick = () => {
					if (l === lang) return;
					try { localStorage.setItem("zix-lang", l); } catch (e) { /* privé */ }
					let u = new URL(location.href);
					u.searchParams.delete("lang");
					// Une page peut adapter l'adresse (ex. la doc : le document dans l'autre langue).
					if (typeof root.ZIX_LANG_URL === "function") u = root.ZIX_LANG_URL(u, l) || u;
					// Même adresse à l'ancre près : le navigateur ne recharge pas, on force.
					if (u.href.split("#")[0] === location.href.split("#")[0]) location.reload();
					else location.href = u.href;
				};
				box.appendChild(b);
			}
			const anchor = top.querySelector(".spacer");
			if (anchor) anchor.after(box); else top.appendChild(box);
		}
		// Hauteur de l'en-tête fixe (CSS --top-h) : ancres et sommaire de la doc se placent dessous.
		if (top) {
			const setH = () => html.style.setProperty("--top-h", top.offsetHeight + "px");
			setH();
			if (window.ResizeObserver) new ResizeObserver(setH).observe(top);
		}
	}
	if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", apply);
	else apply();
})(window);
