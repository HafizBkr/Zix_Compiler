// tour.js — visite guidée sans dépendance : un projecteur sur l'élément
// présenté et une bulle qui le pointe (Précédent / Suivant / Passer).
//
//   ZixTour.setup("accueil", steps, { auto: true, done: {label, href} })
//   steps : [{ el: "#sélecteur" (optionnel), title, text, side: "bottom"|"top"|"left"|"right" }]
//
// La visite démarre seule à la première visite (localStorage), ou avec ?visite
// dans l'adresse ; un bouton « ? » la relance.
"use strict";
(function (root) {
	const tr = (fr, en) => (root.t ? root.t(fr, en) : fr);
	const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
	let state = null;

	function el(tag, cls, html) {
		const e = document.createElement(tag);
		if (cls) e.className = cls;
		if (html != null) e.innerHTML = html;
		return e;
	}

	function start(name, steps, opts) {
		stop(false);
		const spot = el("div", "tour-spot");
		const shade = el("div", "tour-shade"); // bloque les clics hors de la bulle
		const pop = el("div", "tour-pop");
		pop.setAttribute("role", "dialog");
		pop.setAttribute("aria-modal", "true");
		pop.setAttribute("aria-labelledby", "tour-title");
		document.body.append(shade, spot, pop);
		state = { name, steps, opts: opts || {}, i: 0, spot, shade, pop };
		shade.addEventListener("click", (e) => e.stopPropagation()); // pas de fermeture par accident
		window.addEventListener("resize", place);
		window.addEventListener("scroll", place, true);
		document.addEventListener("keydown", onKey, true);
		show(0);
	}

	function stop(seen) {
		if (!state) return;
		state.spot.remove();
		state.shade.remove();
		state.pop.remove();
		window.removeEventListener("resize", place);
		window.removeEventListener("scroll", place, true);
		document.removeEventListener("keydown", onKey, true);
		if (seen) { try { localStorage.setItem("zix-tour-" + state.name, "1"); } catch (e) { /* privé */ } }
		state = null;
	}

	function onKey(e) {
		if (!state) return;
		if (e.key === "Escape") { e.preventDefault(); stop(true); }
		else if (e.key === "ArrowRight" || (e.key === "Enter" && e.target === document.body)) { e.preventDefault(); next(); }
		else if (e.key === "ArrowLeft") { e.preventDefault(); if (state.i > 0) show(state.i - 1); }
	}

	function next() {
		if (!state) return;
		if (state.i < state.steps.length - 1) show(state.i + 1);
		else finish();
	}

	function finish() {
		const done = state.opts.done;
		stop(true);
		if (done && done.href) location.href = done.href;
	}

	function show(i) {
		state.i = i;
		const s = state.steps[i];
		const last = i === state.steps.length - 1;
		const done = state.opts.done;
		const nextLabel = last ? (done ? done.label : tr("Terminer", "Done")) : tr("Suivant →", "Next →");
		state.pop.innerHTML =
			`<div class="tour-step">${i + 1} / ${state.steps.length}</div>` +
			`<h3 id="tour-title">${s.title}</h3><p>${s.text}</p>` +
			`<div class="tour-btns">` +
			(last ? "" : `<button class="tour-skip" type="button">${tr("Passer la visite", "Skip the tour")}</button>`) +
			`<span></span>` +
			(i > 0 ? `<button class="tour-prev" type="button">${tr("← Précédent", "← Back")}</button>` : "") +
			`<button class="tour-next" type="button">${nextLabel}</button></div>` +
			`<div class="tour-arrow"></div>`;
		const q = (c) => state.pop.querySelector(c);
		q(".tour-next").onclick = last ? finish : next;
		if (q(".tour-prev")) q(".tour-prev").onclick = () => show(i - 1);
		if (q(".tour-skip")) q(".tour-skip").onclick = () => stop(true);
		const target = s.el && document.querySelector(s.el);
		if (target) {
			const r = target.getBoundingClientRect();
			if (r.top < 70 || r.bottom > innerHeight - 40) target.scrollIntoView({ block: "center", behavior: reduce ? "auto" : "smooth" });
		}
		place();
		setTimeout(place, reduce ? 0 : 350); // après le défilement
		q(".tour-next").focus({ preventScroll: true });
		if (s.onShow) s.onShow();
	}

	// Projecteur sur la cible, bulle du côté demandé (ou celui qui a la place).
	function place() {
		if (!state) return;
		const s = state.steps[state.i];
		const { spot, pop } = state;
		const target = s.el && document.querySelector(s.el);
		const pad = 6, gap = 14;
		pop.classList.remove("tour-top", "tour-bottom", "tour-left", "tour-right", "tour-center");
		if (!target) {
			spot.style.cssText = "left:50%;top:50%;width:0;height:0";
			pop.classList.add("tour-center");
			pop.style.left = Math.max(12, (innerWidth - pop.offsetWidth) / 2) + "px";
			pop.style.top = Math.max(12, (innerHeight - pop.offsetHeight) / 2) + "px";
			return;
		}
		const r = target.getBoundingClientRect();
		spot.style.cssText = `left:${r.left - pad}px;top:${r.top - pad}px;width:${r.width + 2 * pad}px;height:${r.height + 2 * pad}px`;
		const pw = pop.offsetWidth, ph = pop.offsetHeight;
		const room = { bottom: innerHeight - r.bottom, top: r.top, right: innerWidth - r.right, left: r.left };
		const need = { bottom: ph + gap + pad, top: ph + gap + pad, right: pw + gap + pad, left: pw + gap + pad };
		let side = s.side || "bottom";
		if (room[side] < need[side]) side = ["bottom", "top", "right", "left"].find((k) => room[k] >= need[k]) || "center";
		let x, y;
		if (side === "bottom" || side === "top") {
			x = r.left + r.width / 2 - pw / 2;
			y = side === "bottom" ? r.bottom + pad + gap : r.top - pad - gap - ph;
		} else if (side === "left" || side === "right") {
			x = side === "right" ? r.right + pad + gap : r.left - pad - gap - pw;
			y = r.top + r.height / 2 - ph / 2;
		} else { // pas de place autour : bulle au centre, cible toujours éclairée
			x = (innerWidth - pw) / 2;
			y = Math.min(innerHeight - ph - 12, r.bottom + pad + gap);
		}
		const cx = Math.min(Math.max(12, x), innerWidth - pw - 12);
		const cy = Math.min(Math.max(12, y), innerHeight - ph - 12);
		pop.style.left = cx + "px";
		pop.style.top = cy + "px";
		pop.classList.add("tour-" + side);
		const arrow = pop.querySelector(".tour-arrow");
		if (side === "bottom" || side === "top") arrow.style.cssText = `left:${Math.min(pw - 22, Math.max(14, r.left + r.width / 2 - cx - 7))}px`;
		else if (side === "left" || side === "right") arrow.style.cssText = `top:${Math.min(ph - 22, Math.max(14, r.top + r.height / 2 - cy - 7))}px`;
	}

	// Bouton « ? » et démarrage automatique à la première visite.
	function setup(name, steps, opts) {
		opts = opts || {};
		const btn = el("button", "tour-help", "?");
		btn.type = "button";
		btn.title = tr("Visite guidée", "Guided tour");
		btn.setAttribute("aria-label", tr("Lancer la visite guidée", "Start the guided tour"));
		btn.onclick = () => start(name, steps, opts);
		document.body.appendChild(btn);
		let seen = false;
		try { seen = localStorage.getItem("zix-tour-" + name) === "1"; } catch (e) { /* privé */ }
		const asked = /[?&]visite\b/.test(location.search);
		// Les nouveautés (news.js) passent d'abord : la visite attend leur fermeture.
		const go = () => start(name, steps, opts);
		if (asked || (opts.auto && !seen)) setTimeout(() => (root.ZixNews ? root.ZixNews.after(go) : go()), opts.delay || 600);
	}

	root.ZixTour = { setup, start, stop };
})(window);
