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
	dragon: { fr: 'var coffres = [120, 45, 300, 15];\nvar total = 0;\nfor c in coffres { total += c; }\nprint("Kodjo possède", total, "pièces d\'or");',
		en: 'var chests = [120, 45, 300, 15];\nvar total = 0;\nfor c in chests { total += c; }\nprint("Kodjo owns", total, "gold coins");' },
	robot: { fr: 'for i in range(1, 16) {\n    if i % 15 == 0 { print("BipBoop"); } else if i % 3 == 0 { print("Bip"); } else if i % 5 == 0 { print("Boop"); } else { print(i); }\n}' },
	mamie: { fr: 'func cookies(fournees int) int { return fournees * 12; }\nprint("1 fournée :", cookies(1));\nprint("3 fournées :", cookies(3));\nprint("10 fournées :", cookies(10));',
		en: 'func cookies(batches int) int { return batches * 12; }\nprint("1 batch:", cookies(1));\nprint("3 batches:", cookies(3));\nprint("10 batches:", cookies(10));' },
	escargot: { fr: 'func palindrome(mot string) bool { return reverse(mot) == mot; }\nfor mot in ["kayak", "kokou", "radar", "zix"] {\n    if palindrome(mot) { print(mot, ": palindrome"); } else { print(mot, ": pas un palindrome"); }\n}',
		en: 'func palindrome(word string) bool { return reverse(word) == word; }\nfor word in ["kayak", "kokou", "radar", "zix"] {\n    if palindrome(word) { print(word + ":", "palindrome"); } else { print(word + ":", "not a palindrome"); }\n}' },
	facteur: { fr: 'func livrer(maison string, liste array) {\n    print(maison, "reçoit", len(liste), "articles");\n}\nvar courses = ["pain", "lait", "chocolat"];\nvar copie = clone(courses);\nlivrer("Maison bleue", copie);\nlivrer("Maison rouge", courses);',
		en: 'func deliver(house string, list array) {\n    print(house, "gets", len(list), "items");\n}\nvar groceries = ["bread", "milk", "chocolate"];\ndeliver("Blue house", groceries);\ndeliver("Red house", groceries);' },
	sorciere: { fr: 'var ingredients = ["crapaud", "ortie", "crapaud", "lune", "ortie", "crapaud"];\nvar compte = map();\nfor i in ingredients { if has(compte, i) { compte[i] += 1; } else { compte[i] = 1; } }\nfor nom in sort(keys(compte)) {\n    print(nom, ":", compte[nom]);\n}',
		en: 'var ingredients = ["toad", "nettle", "toad", "moon", "nettle", "toad"];\nvar count = map();\nfor i in ingredients { if has(count, i) { count[i] += 1; } else { count[i] = 1; } }\nfor name in sort(keys(count)) {\n    print(name + ":", count[name]);\n}' },
	trex: { fr: 'func facons(n int) int {\n    if n <= 2 { return n; }\n    return facons(n - 1) + facons(n - 2);\n}\nprint("Yao peut monter 10 marches de", facons(10), "façons");',
		en: 'func ways(n int) int {\n    if n <= 2 { return n; }\n    return ways(n - 1) + ways(n - 2);\n}\nprint("Yao can climb 10 steps in", ways(10), "ways");' },
	chouette: { fr: "var n = 10;\nwhile n > 0 {\n    print(n);\n    n -= 1;\n}\nprint(\"Hou hou !\");", en: "var n = 10;\nwhile n > 0 {\n    print(n);\n    n -= 1;\n}\nprint(\"Hoo hoo!\");" },
	manchot: { fr: "func fahrenheit(c int) int {\n    return c * 9 / 5 + 32;\n}\nfor c in [-40, 0, 25, 100] {\n    print(c, \"°C =\", fahrenheit(c), \"°F\");\n}", en: "func fahrenheit(c int) int {\n    return c * 9 / 5 + 32;\n}\nfor c in [-40, 0, 25, 100] {\n    print(c, \"°C =\", fahrenheit(c), \"°F\");\n}" },
	abeille: { fr: "var noms = [\"Essi\", \"Dzifa\", \"Sena\"];\nvar fleurs = [12, 7, 30];\nfor i in range(len(noms)) {\n    print(f\"{noms[i]} a butiné {fleurs[i]} fleurs\");\n}", en: "var names = [\"Essi\", \"Dzifa\", \"Sena\"];\nvar flowers = [12, 7, 30];\nfor i in range(len(names)) {\n    print(f\"{names[i]} visited {flowers[i]} flowers\");\n}" },
	vampire: { fr: "var nom = input();\nprint(upper(nom) + \" !!!\");", en: "var name = input();\nprint(upper(name) + \"!!!\");" },
	perroquet: { fr: "var mot = input();\nprint(join([mot, mot, mot], \"-\"));", en: "var word = input();\nprint(join([word, word, word], \"-\"));" },
	inspecteur: { fr: "var gateaux = [3, 17, 8, 42, 15, 9];\nvar record = 0;\nfor g in gateaux {\n    if g > record { record = g; }\n}\nprint(\"Le coupable a mangé\", record, \"gâteaux\");", en: "var cakes = [3, 17, 8, 42, 15, 9];\nvar record = 0;\nfor c in cakes {\n    if c > record { record = c; }\n}\nprint(\"The culprit ate\", record, \"cakes\");" },
	pieuvre: { fr: "var mot = input();\nvar n = 0;\nfor c in mot {\n    if contains(\"aeiouy\", c) { n += 1; }\n}\nprint(mot, \":\", n, \"voyelles\");", en: "var word = input();\nvar n = 0;\nfor c in word {\n    if contains(\"aeiouy\", c) { n += 1; }\n}\nprint(word + \":\", n, \"vowels\");" },
	zombie: { fr: "struct Zombie { nom string, cerveaux int }\nfunc (z ref mut Zombie) manger() { z.cerveaux += 1; }\nvar kpatcha = Zombie{nom: \"Kpatcha\", cerveaux: 0};\nkpatcha.manger();\nkpatcha.manger();\nkpatcha.manger();\nprint(kpatcha.nom, \"a mangé\", kpatcha.cerveaux, \"cerveaux\");", en: "struct Zombie { name string, brains int }\nfunc (z ref mut Zombie) eat() { z.brains += 1; }\nvar kpatcha = Zombie{name: \"Kpatcha\", brains: 0};\nkpatcha.eat();\nkpatcha.eat();\nkpatcha.eat();\nprint(kpatcha.name, \"ate\", kpatcha.brains, \"brains\");" },
	meteo: { fr: "enum Temps { Soleil, Pluie(mm int), Neige }\nfunc bulletin(t Temps) string {\n    match t {\n        Soleil => return \"grand soleil\",\n        Pluie(mm) => return f\"pluie : {mm} mm\",\n        Neige => return \"sortez les luges\",\n    }\n    return \"?\";\n}\nfor t in [Soleil, Pluie(12), Neige, Pluie(3)] {\n    print(bulletin(t));\n}", en: "enum Weather { Sun, Rain(mm int), Snow }\nfunc forecast(w Weather) string {\n    match w {\n        Sun => return \"bright sunshine\",\n        Rain(mm) => return f\"rain: {mm} mm\",\n        Snow => return \"get the sledges out\",\n    }\n    return \"?\";\n}\nfor w in [Sun, Rain(12), Snow, Rain(3)] {\n    print(forecast(w));\n}" },
	champignon: { fr: "var stock map[string, int] = map();\nstock[\"myrtilles\"] = 12;\nstock[\"noisettes\"] = 40;\nfor produit in [\"myrtilles\", \"truffes\", \"noisettes\"] {\n    match lookup(stock, produit) {\n        Some(n) => print(produit, \":\", n),\n        None => print(produit, \": rupture\"),\n    }\n}", en: "var stock map[string, int] = map();\nstock[\"blueberries\"] = 12;\nstock[\"hazelnuts\"] = 40;\nfor item in [\"blueberries\", \"truffles\", \"hazelnuts\"] {\n    match lookup(stock, item) {\n        Some(n) => print(item + \":\", n),\n        None => print(item + \": out of stock\"),\n    }\n}" },
	genie: { fr: "var ligne = input();\nmatch parse_int(ligne) {\n    Ok(n) => print(\"Vœu exaucé :\", n * 2),\n    Err(e) => print(\"Ce n'est pas un nombre\"),\n}", en: "var line = input();\nmatch parse_int(line) {\n    Ok(n) => print(\"Wish granted:\", n * 2),\n    Err(e) => print(\"That's not a number\"),\n}" },
	tortue: { fr: "var coureurs = [\"Lièvre\", \"Escargot\", \"Guépard\", \"Autruche\"];\nprint(join(sort(coureurs), \", \"));", en: "var runners = [\"Hare\", \"Snail\", \"Cheetah\", \"Ostrich\"];\nprint(join(sort(runners), \", \"));" },
	licorne: { fr: "func fabrique_compteur() {\n    var n = 0;\n    return func() int { n += 1; return n; };\n}\nvar voeu = fabrique_compteur();\nprint(\"Vœu n°\", voeu());\nprint(\"Vœu n°\", voeu());\nprint(\"Vœu n°\", voeu());", en: "func make_counter() {\n    var n = 0;\n    return func() int { n += 1; return n; };\n}\nvar wish = make_counter();\nprint(\"Wish #\", wish());\nprint(\"Wish #\", wish());\nprint(\"Wish #\", wish());" },
	alien: { fr: "var phrase = input();\nvar mots = split(phrase, \" \");\nvar long = \"\";\nfor m in mots {\n    if len(m) > len(long) { long = m; }\n}\nprint(\"mots :\", len(mots));\nprint(\"plus long :\", long);", en: "var sentence = input();\nvar words = split(sentence, \" \");\nvar best = \"\";\nfor w in words {\n    if len(w) > len(best) { best = w; }\n}\nprint(\"words:\", len(words));\nprint(\"longest:\", best);" },
	ecureuil: { fr: "var noisettes = 30;\nfor amis in [3, 0, 5] {\n    try {\n        print(\"chacun reçoit\", noisettes / amis);\n    } catch e {\n        print(\"personne avec qui partager\");\n    }\n}", en: "var nuts = 30;\nfor friends in [3, 0, 5] {\n    try {\n        print(\"each gets\", nuts / friends);\n    } catch e {\n        print(\"nobody to share with\");\n    }\n}" },
	patissier: { fr: "for i in range(1, 6) {\n    print(repeat(\" \", 5 - i) + repeat(\"* \", i));\n}", en: "for i in range(1, 6) {\n    print(repeat(\" \", 5 - i) + repeat(\"* \", i));\n}" },
	ours: { fr: "var miel map[string, int] = map();\nmiel[\"acacia\"] = 4;\nmiel[\"lavande\"] = 9;\nmiel[\"châtaignier\"] = 2;\nmiel[\"tilleul\"] = 6;\nvar total = 0;\nvar prefere = \"\";\nvar record = 0;\nfor p in keys(miel) {\n    total += miel[p];\n    if miel[p] > record { record = miel[p]; prefere = p; }\n}\nprint(\"total :\", total, \"pots\");\nprint(\"préféré :\", prefere);", en: "var honey map[string, int] = map();\nhoney[\"acacia\"] = 4;\nhoney[\"lavender\"] = 9;\nhoney[\"chestnut\"] = 2;\nhoney[\"linden\"] = 6;\nvar total = 0;\nvar favourite = \"\";\nvar record = 0;\nfor f in keys(honey) {\n    total += honey[f];\n    if honey[f] > record { record = honey[f]; favourite = f; }\n}\nprint(\"total:\", total, \"jars\");\nprint(\"favourite:\", favourite);" },
	grenouille: { fr: "func premier(n int) bool {\n    for d in range(2, n) {\n        if n % d == 0 { return false; }\n    }\n    return true;\n}\nvar sauts = [];\nfor n in range(2, 31) {\n    if premier(n) { sauts = push(sauts, str(n)); }\n}\nprint(join(sauts, \" \"));", en: "func prime(n int) bool {\n    for d in range(2, n) {\n        if n % d == 0 { return false; }\n    }\n    return true;\n}\nvar jumps = [];\nfor n in range(2, 31) {\n    if prime(n) { jumps = push(jumps, str(n)); }\n}\nprint(join(jumps, \" \"));" },
	araignee: { fr: "var tailles = [3, 5, 2, 4];\nvar fils = channel(4);\nfor t in tailles {\n    spawn(func(t int) { send(fils, t * t); }, t);\n}\nvar total = 0;\nfor i in range(4) { total += recv(fils); }\nprint(\"fils tissés :\", total);", en: "var sizes = [3, 5, 2, 4];\nvar threads = channel(4);\nfor s in sizes {\n    spawn(func(s int) { send(threads, s * s); }, s);\n}\nvar total = 0;\nfor i in range(4) { total += recv(threads); }\nprint(\"threads woven:\", total);" },
	fantome: { fr: "var n = int(input());\nvar binaire = \"\";\nwhile n > 0 {\n    binaire = str(n % 2) + binaire;\n    n = n / 2;\n}\nprint(binaire);", en: "var n = int(input());\nvar binary = \"\";\nwhile n > 0 {\n    binary = str(n % 2) + binary;\n    n = n / 2;\n}\nprint(binary);" },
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
