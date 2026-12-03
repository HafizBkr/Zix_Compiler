// zixhl.js — coloration syntaxique de Zix (playground et documentation).
"use strict";
(function (root) {
	const KEYWORDS = new Set(["var", "func", "return", "if", "else", "while", "for", "in", "struct",
		"enum", "import", "as", "break", "continue", "try", "catch", "switch", "case", "default",
		"ref", "mut", "interface"]);
	const CONSTS = new Set(["true", "false", "null"]);
	const TYPES = new Set(["int", "float", "string", "bool", "array", "map", "chan", "func"]);
	const BUILTINS = new Set(["print", "len", "push", "slice", "put", "get", "has", "keys", "str",
		"upper", "lower", "trim", "split", "join", "contains", "replace", "read_file", "write_file",
		"read_lines", "input", "cli_args", "abs", "min", "max", "range", "reverse", "sort", "repeat",
		"ord", "chr", "sqrt", "floor", "ceil", "round", "pow", "random", "random_int", "now", "getenv",
		"exit", "format", "equal", "json_parse", "json_str", "json_pretty", "exists", "list_dir", "match",
		"find_all", "matches", "http_get", "type_of", "type_name", "spawn", "channel", "send", "recv",
		"close", "yield", "select", "parallel_map", "clone", "try_int", "try_float", "starts_with", "ends_with", "is_dir",
		"exec", "date", "date_format", "sleep", "raise", "path_join", "path_base", "path_dir",
		"path_ext", "mkdir", "remove", "parse_flags", "implements"]);

	const esc = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
	const span = (cls, s) => `<span class="${cls}">${esc(s)}</span>`;

	// highlight(source) -> HTML (texte échappé, jetons dans des <span>).
	function highlight(src) {
		let out = "";
		let i = 0;
		const n = src.length;
		while (i < n) {
			const c = src[i];
			if (c === "/" && src[i + 1] === "/") {
				let j = src.indexOf("\n", i);
				if (j < 0) j = n;
				out += span("c", src.slice(i, j));
				i = j;
			} else if (c === "/" && src[i + 1] === "*") { // commentaire /* … */
				let j = src.indexOf("*/", i + 2);
				j = j < 0 ? n : j + 2;
				out += span("c", src.slice(i, j));
				i = j;
			} else if (c === '"') {
				let j = i + 1;
				while (j < n && src[j] !== '"' && src[j] !== "\n") j += src[j] === "\\" ? 2 : 1;
				j = Math.min(n, j + 1);
				out += span("s", src.slice(i, j));
				i = j;
			} else if (/[0-9]/.test(c)) {
				const m = /^[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?/.exec(src.slice(i));
				out += span("n", m[0]);
				i += m[0].length;
			} else if (/[A-Za-z_]/.test(c)) {
				const m = /^[A-Za-z_][A-Za-z0-9_]*/.exec(src.slice(i));
				const w = m[0];
				const next = src.slice(i + w.length).match(/^\s*\(/);
				if (KEYWORDS.has(w)) out += span("k", w);
				else if (CONSTS.has(w)) out += span("n", w);
				else if (TYPES.has(w)) out += span("t", w);
				else if (BUILTINS.has(w) && next) out += span("b", w);
				else if (/^[A-Z]/.test(w)) out += span("t", w);
				else if (next) out += span("f", w);
				else out += esc(w);
				i += w.length;
			} else {
				out += esc(c);
				i++;
			}
		}
		return out;
	}
	root.zixHighlight = highlight;
})(typeof self !== "undefined" ? self : globalThis);
