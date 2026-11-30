// md.js — rendu Markdown minimal pour la documentation de Zix (titres, listes,
// tableaux, blocs de code colorés, citations, liens, gras, italique, code).
"use strict";
(function (root) {
	const esc = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
	const slug = (s) => s.toLowerCase().replace(/<[^>]+>/g, "").replace(/[^\p{L}\p{N}]+/gu, "-").replace(/^-|-$/g, "");

	function inline(s, link) {
		const codes = [];
		s = s.replace(/`([^`]+)`/g, (m, c) => { codes.push(c); return "\u0000" + (codes.length - 1) + "\u0000"; });
		s = esc(s);
		s = s.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (m, t, u) => `<a href="${link(u)}">${t}</a>`);
		s = s.replace(/(^|[\s(])(https?:\/\/[^\s<)]+[^\s<).,;:])/g, '$1<a href="$2">$2</a>');
		s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
		s = s.replace(/(^|[\s(])\*([^*\s][^*]*)\*/g, "$1<em>$2</em>");
		s = s.replace(/(^|[\s(])_([^_\s][^_]*)_(?=[\s.,;:)]|$)/g, "$1<em>$2</em>");
		return s.replace(/\u0000(\d+)\u0000/g, (m, i) => `<code>${esc(codes[+i])}</code>`);
	}

	// render(markdown, link) -> {html, toc}. link(url) réécrit les liens.
	function render(md, link) {
		link = link || ((u) => u);
		const lines = md.replace(/\r/g, "").split("\n");
		let html = "";
		const toc = [];
		let i = 0;
		const para = [];
		const flush = () => {
			if (para.length) html += `<p>${inline(para.join(" "), link)}</p>\n`;
			para.length = 0;
		};
		while (i < lines.length) {
			const l = lines[i];
			let m;
			if ((m = /^```(\w*)/.exec(l))) {
				flush();
				const lang = m[1];
				const body = [];
				for (i++; i < lines.length && !/^```/.test(lines[i]); i++) body.push(lines[i]);
				i++;
				const code = body.join("\n");
				const hi = (lang === "zix" || lang === "") && root.zixHighlight ? root.zixHighlight(code) : esc(code);
				html += `<pre><code>${hi}</code></pre>\n`;
				continue;
			}
			if ((m = /^(#{1,4})\s+(.*)/.exec(l))) {
				flush();
				const lvl = m[1].length, text = inline(m[2], link), id = slug(m[2]);
				if (lvl === 2 || lvl === 3) toc.push({ lvl, text, id });
				html += `<h${lvl} id="${id}">${text}</h${lvl}>\n`;
				i++;
				continue;
			}
			if (/^\s*(---|\*\*\*)\s*$/.test(l)) { flush(); html += "<hr>\n"; i++; continue; }
			if (/^\|/.test(l) && i + 1 < lines.length && /^\|?\s*:?-+/.test(lines[i + 1])) {
				flush();
				const cells = (r) => r.replace(/^\||\|$/g, "").split("|").map((c) => inline(c.trim(), link));
				html += "<table><thead><tr>" + cells(l).map((c) => `<th>${c}</th>`).join("") + "</tr></thead><tbody>";
				for (i += 2; i < lines.length && /^\|/.test(lines[i]); i++) {
					html += "<tr>" + cells(lines[i]).map((c) => `<td>${c}</td>`).join("") + "</tr>";
				}
				html += "</tbody></table>\n";
				continue;
			}
			if (/^>/.test(l)) {
				flush();
				const q = [];
				for (; i < lines.length && /^>/.test(lines[i]); i++) q.push(lines[i].replace(/^>\s?/, ""));
				html += `<blockquote>${render(q.join("\n"), link).html}</blockquote>\n`;
				continue;
			}
			if ((m = /^(\s*)([-*]|\d+\.)\s+(.*)/.exec(l))) {
				flush();
				const ordered = /\d/.test(m[2]);
				const items = [];
				while (i < lines.length) {
					const mm = /^(\s*)([-*]|\d+\.)\s+(.*)/.exec(lines[i]);
					if (mm && mm[1].length <= 1) { items.push([mm[3]]); i++; continue; }
					if (items.length && /^\s{2,}\S/.test(lines[i])) { items[items.length - 1].push(lines[i]); i++; continue; }
					break;
				}
				const tag = ordered ? "ol" : "ul";
				html += `<${tag}>` + items.map((it) => {
					const [first, ...rest] = it;
					const sub = rest.length ? render(rest.map((x) => x.replace(/^\s{2,4}/, "")).join("\n"), link).html : "";
					return `<li>${inline(first, link)}${sub}</li>`;
				}).join("") + `</${tag}>\n`;
				continue;
			}
			if (/^\s*$/.test(l)) { flush(); i++; continue; }
			para.push(l.trim());
			i++;
		}
		flush();
		return { html, toc };
	}
	root.renderMarkdown = render;
})(typeof self !== "undefined" ? self : globalThis);
