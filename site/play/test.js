// Test Node du moteur du playground : node site/play/test.js chemin/zix.wasm
const fs = require("fs");
require("./wasm_exec.js");
require("./zixrun.js");
const run = async (mod, args, src, stdin) => {
	let out = "";
	const code = await runZix(mod, args, { files: { "/play/main.zix": src }, stdin }, (fd, t) => { out += (fd === 2 ? "[err] " : "") + t; });
	return [code, out];
};
(async () => {
	const mod = await WebAssembly.compile(fs.readFileSync(process.argv[2]));
	const cases = [
		[[], 'print("bonjour", 1 + 2);'],
		[["-vm"], 'var t = [1, 2, 3];\nvar s = 0;\nfor x in t { s += x; }\nprint(s);'],
		[[], 'var nom = input();\nprint("salut", nom);', "Ada\n"],
		[[], 'var a = [1];\nvar b = a;\nprint(a);'],
		[[], 'write_file("x.txt", "abc");\nprint(read_file("x.txt"), exists("x.txt"));'],
		[["-c"], 'print(1);'],
		[["-fmt"], 'var   x=1;print( x )'],
		[[], 'var t = [1];\nprint(t[3]);'],
	];
	for (const [args, src, stdin] of cases) {
		const [code, out] = await run(mod, args, src, stdin);
		console.log("== " + JSON.stringify(args) + " code=" + code + "\n" + (args[0] === "-c" ? out.slice(-60) : out));
	}
})();
