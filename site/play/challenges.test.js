// Test des défis (non publié) : node site/play/challenges.test.js chemin/zix.wasm
// Pour chaque défi et chaque langue : la solution de référence réussit, le
// code de départ échoue, les règles anti-triche refusent la réponse recopiée.
const fs = require("fs");
require("./wasm_exec.js");
require("./zixrun.js");
const { challenges, check } = require("./challenges-data.js");

const SOL = {
	miaou: { fr: 'print("Miaou, le monde !");', en: 'print("Meow, world!");' },
	pizza: { fr: 'var pizzas = 3;\nvar prix_pizza = 12;\nvar limonade = 3;\nvar total = pizzas * prix_pizza + limonade;\nprint("Total :", total, "pièces");',
		en: 'var pizzas = 3;\nvar pizza_price = 12;\nvar lemonade = 3;\nvar total = pizzas * pizza_price + lemonade;\nprint("Total:", total, "coins");' },
	pont: { fr: 'var nom = input();\nprint("Halte, " + nom + " ! Réponds d\'abord à mes trois questions.");',
		en: 'var name = input();\nprint("Halt, " + name + "! First answer my three questions.");' },
	dragon: { fr: 'var coffres = [120, 45, 300, 15];\nvar total = 0;\nfor c in coffres { total += c; }\nprint("Gérard possède", total, "pièces d\'or");',
		en: 'var chests = [120, 45, 300, 15];\nvar total = 0;\nfor c in chests { total += c; }\nprint("Gerard owns", total, "gold coins");' },
	robot: { fr: 'for i in range(1, 16) {\n    if i % 15 == 0 { print("BipBoop"); } else if i % 3 == 0 { print("Bip"); } else if i % 5 == 0 { print("Boop"); } else { print(i); }\n}' },
	mamie: { fr: 'func cookies(fournees int) int { return fournees * 12; }\nprint("1 fournée :", cookies(1));\nprint("3 fournées :", cookies(3));\nprint("10 fournées :", cookies(10));',
		en: 'func cookies(batches int) int { return batches * 12; }\nprint("1 batch:", cookies(1));\nprint("3 batches:", cookies(3));\nprint("10 batches:", cookies(10));' },
	escargot: { fr: 'func palindrome(mot string) bool { return reverse(mot) == mot; }\nfor mot in ["kayak", "turbo", "radar", "zix"] {\n    if palindrome(mot) { print(mot, ": palindrome"); } else { print(mot, ": pas un palindrome"); }\n}',
		en: 'func palindrome(word string) bool { return reverse(word) == word; }\nfor word in ["kayak", "turbo", "radar", "zix"] {\n    if palindrome(word) { print(word + ":", "palindrome"); } else { print(word + ":", "not a palindrome"); }\n}' },
	facteur: { fr: 'func livrer(maison string, liste array) {\n    print(maison, "reçoit", len(liste), "articles");\n}\nvar courses = ["pain", "lait", "chocolat"];\nvar copie = clone(courses);\nlivrer("Maison bleue", copie);\nlivrer("Maison rouge", courses);',
		en: 'func deliver(house string, list array) {\n    print(house, "gets", len(list), "items");\n}\nvar groceries = ["bread", "milk", "chocolate"];\ndeliver("Blue house", groceries);\ndeliver("Red house", groceries);' },
	sorciere: { fr: 'var ingredients = ["crapaud", "ortie", "crapaud", "lune", "ortie", "crapaud"];\nvar compte = map();\nfor i in ingredients { if has(compte, i) { compte[i] += 1; } else { compte[i] = 1; } }\nfor nom in sort(keys(compte)) {\n    print(nom, ":", compte[nom]);\n}',
		en: 'var ingredients = ["toad", "nettle", "toad", "moon", "nettle", "toad"];\nvar count = map();\nfor i in ingredients { if has(count, i) { count[i] += 1; } else { count[i] = 1; } }\nfor name in sort(keys(count)) {\n    print(name + ":", count[name]);\n}' },
	trex: { fr: 'func facons(n int) int {\n    if n <= 2 { return n; }\n    return facons(n - 1) + facons(n - 2);\n}\nprint("Rex peut monter 10 marches de", facons(10), "façons");',
		en: 'func ways(n int) int {\n    if n <= 2 { return n; }\n    return ways(n - 1) + ways(n - 2);\n}\nprint("Rex can climb 10 steps in", ways(10), "ways");' },
};
SOL.robot.en = SOL.robot.fr;

(async () => {
	const mod = await WebAssembly.compile(fs.readFileSync(process.argv[2]));
	const run = async (src, stdin) => {
		let out = "", err = "";
		const code = await runZix(mod, [], { files: { "/play/main.zix": src }, stdin }, (fd, t) => { if (fd === 2) err += t; else out += t; });
		return { code, out, err };
	};
	let fails = 0;
	for (const c of challenges) {
		for (const lang of ["fr", "en"]) {
			const t = c[lang];
			const good = await check(t, SOL[c.id][lang], run);
			const start = await check(t, t.starter, run);
			// triche : la sortie attendue recopiée dans des print
			const cheat = await check(t, t.runs[0].out.split("\n").map((l) => "print(" + JSON.stringify(l) + ");").join("\n"), run);
			const ok = good.ok && !start.ok;
			if (!ok) fails++;
			console.log(`${ok ? "ok  " : "ÉCHEC"} ${c.id}/${lang}  solution:${good.ok ? "✓" : "✗ " + JSON.stringify(good)}  départ:${start.ok ? "✗ réussit !" : start.kind}  triche:${cheat.ok ? "acceptée" : "refusée (" + cheat.kind + ")"}`);
		}
	}
	process.exit(fails ? 1 : 0);
})();
