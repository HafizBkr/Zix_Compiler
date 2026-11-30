// challenges-data.js — les 10 défis du playground (français et anglais).
// Chaque défi : un personnage, une histoire, un code de départ, des exécutions
// attendues (entrée -> sortie exacte), des règles sur le code (must / mustNot :
// [expression régulière, message]) et des indices. Les solutions de référence
// sont dans challenges.test.js (non publié).
"use strict";
(function (root) {
	const C = [
		{
			id: "miaou", emoji: "🐱", color: "#f4a261",
			fr: {
				who: "Félix le chat", title: "Premier miaou",
				story: "Miaou ! Je suis Félix. Les humains disent « Hello world » ; nous, les chats, on a plus de classe. Fais-moi parler !",
				goal: "Affiche exactement la phrase de Félix.",
				starter: "// Fais dire à Félix : Miaou, le monde !\nprint(\"...\");\n",
				runs: [{ out: "Miaou, le monde !" }],
				hints: ["Remplace les trois points entre les guillemets.", "Attention aux espaces et à la ponctuation : « Miaou, le monde ! »."],
				win: "Ronronnement de satisfaction. Tu parles déjà le chat !",
			},
			en: {
				who: "Felix the cat", title: "First meow",
				story: "Meow! I'm Felix. Humans say \"Hello world\"; we cats have more style. Make me talk!",
				goal: "Print Felix's sentence exactly.",
				starter: "// Make Felix say: Meow, world!\nprint(\"...\");\n",
				runs: [{ out: "Meow, world!" }],
				hints: ["Replace the three dots between the quotes.", "Mind the spaces and punctuation: \"Meow, world!\"."],
				win: "Purr of satisfaction. You already speak cat!",
			},
		},
		{
			id: "pizza", emoji: "🍕", color: "#e76f51",
			fr: {
				who: "Luigi le pizzaïolo", title: "L'addition, per favore",
				story: "Mamma mia ! Trois pizzas à 12 pièces et une limonade à 3 pièces… et ma calculatrice est tombée dans la sauce tomate.",
				goal: "Calcule le total à partir des variables (pas en écrivant le résultat !).",
				starter: "var pizzas = 3;\nvar prix_pizza = 12;\nvar limonade = 3;\nvar total = 0;   // à toi de calculer !\nprint(\"Total :\", total, \"pièces\");\n",
				runs: [{ out: "Total : 39 pièces" }],
				mustNot: [["\\b39\\b", "Luigi veut un vrai calcul, pas un nombre recopié !"]],
				hints: ["Le prix des pizzas, c'est pizzas * prix_pizza.", "total = pizzas * prix_pizza + limonade;"],
				win: "Perfetto ! Luigi t'offre une part (virtuelle).",
			},
			en: {
				who: "Luigi the pizza chef", title: "The bill, per favore",
				story: "Mamma mia! Three pizzas at 12 coins and a lemonade at 3 coins… and my calculator fell into the tomato sauce.",
				goal: "Compute the total from the variables (not by typing the result!).",
				starter: "var pizzas = 3;\nvar pizza_price = 12;\nvar lemonade = 3;\nvar total = 0;   // your turn to compute!\nprint(\"Total:\", total, \"coins\");\n",
				runs: [{ out: "Total: 39 coins" }],
				mustNot: [["\\b39\\b", "Luigi wants a real computation, not a copied number!"]],
				hints: ["The pizzas cost pizzas * pizza_price.", "total = pizzas * pizza_price + lemonade;"],
				win: "Perfetto! Luigi offers you a (virtual) slice.",
			},
		},
		{
			id: "pont", emoji: "🛡️", color: "#8d99ae",
			fr: {
				who: "Le gardien du pont", title: "Halte !",
				story: "HALTE ! Nul ne traverse mon pont sans dire son nom. Lis-le avec input(). Et ne triche pas : je vérifie avec plusieurs voyageurs.",
				goal: "Lis le nom avec input() et accueille le voyageur.",
				starter: "var nom = \"\";   // lis le nom avec input()\nprint(\"Halte, \" + nom + \" ! Réponds d'abord à mes trois questions.\");\n",
				runs: [
					{ stdin: "Arthur\n", out: "Halte, Arthur ! Réponds d'abord à mes trois questions." },
					{ stdin: "Lancelot\n", out: "Halte, Lancelot ! Réponds d'abord à mes trois questions." },
				],
				hints: ["input() renvoie la ligne tapée par l'utilisateur.", "var nom = input();"],
				win: "Le gardien s'écarte. « Passe, voyageur… et méfie-toi des lapins. »",
			},
			en: {
				who: "The bridge keeper", title: "Halt!",
				story: "HALT! None shall cross my bridge without saying their name. Read it with input(). And no cheating: I check with several travellers.",
				goal: "Read the name with input() and greet the traveller.",
				starter: "var name = \"\";   // read the name with input()\nprint(\"Halt, \" + name + \"! First answer my three questions.\");\n",
				runs: [
					{ stdin: "Arthur\n", out: "Halt, Arthur! First answer my three questions." },
					{ stdin: "Lancelot\n", out: "Halt, Lancelot! First answer my three questions." },
				],
				hints: ["input() returns the line typed by the user.", "var name = input();"],
				win: "The keeper steps aside. \"Go on, traveller… and beware of rabbits.\"",
			},
		},
		{
			id: "dragon", emoji: "🐉", color: "#2a9d8f",
			fr: {
				who: "Gérard le dragon", title: "Le trésor",
				story: "Je suis Gérard, dragon depuis 800 ans, et je ne sais toujours pas compter mon or. Mes coffres sont dans un tableau, aide-moi avec une boucle.",
				goal: "Additionne tous les coffres avec une boucle for.",
				starter: "var coffres = [120, 45, 300, 15];\nvar total = 0;\n// additionne tous les coffres avec une boucle for\nprint(\"Gérard possède\", total, \"pièces d'or\");\n",
				runs: [{ out: "Gérard possède 480 pièces d'or" }],
				must: [["\\bfor\\b", "Gérard insiste : une boucle for, comme les grands dragons."]],
				mustNot: [["\\b480\\b", "Gérard sent l'arnaque : calcule, ne recopie pas !"]],
				hints: ["for c in coffres { … } parcourt chaque coffre.", "for c in coffres { total += c; }"],
				win: "Gérard crache une petite flamme de joie. Attention aux sourcils.",
			},
			en: {
				who: "Gerard the dragon", title: "The treasure",
				story: "I'm Gerard, a dragon for 800 years, and I still can't count my gold. My chests are in an array; help me with a loop.",
				goal: "Add up all the chests with a for loop.",
				starter: "var chests = [120, 45, 300, 15];\nvar total = 0;\n// add up all the chests with a for loop\nprint(\"Gerard owns\", total, \"gold coins\");\n",
				runs: [{ out: "Gerard owns 480 gold coins" }],
				must: [["\\bfor\\b", "Gerard insists: a for loop, like grown-up dragons."]],
				mustNot: [["\\b480\\b", "Gerard smells a scam: compute it, don't copy it!"]],
				hints: ["for c in chests { … } goes through each chest.", "for c in chests { total += c; }"],
				win: "Gerard breathes a small flame of joy. Mind your eyebrows.",
			},
		},
		{
			id: "robot", emoji: "🤖", color: "#457b9d",
			fr: {
				who: "Zixou le robot", title: "Bip Boop",
				story: "BIP. Je suis Zixou. Je compte de 1 à 15, mais mes circuits ont des manies : multiple de 3 → Bip, de 5 → Boop, des deux → BipBoop. BOOP.",
				goal: "Pour chaque nombre de 1 à 15, affiche Bip, Boop, BipBoop ou le nombre.",
				starter: "for i in range(1, 16) {\n    // multiple de 3 et de 5 : BipBoop ; de 3 : Bip ; de 5 : Boop ; sinon le nombre\n    print(i);\n}\n",
				runs: [{ out: "1\n2\nBip\n4\nBoop\nBip\n7\n8\nBip\nBoop\n11\nBip\n13\n14\nBipBoop" }],
				must: [["%", "Zixou calcule avec le reste de la division : l'opérateur %."]],
				hints: ["i % 3 == 0 veut dire « i est un multiple de 3 ».", "Teste d'abord le cas « multiple de 3 ET de 5 » (i % 15 == 0), sinon Bip gagne toujours."],
				win: "BIP BOOP BIP. Traduction : « merci, humain ».",
			},
			en: {
				who: "Zixou the robot", title: "Beep Boop",
				story: "BEEP. I'm Zixou. I count from 1 to 15, but my circuits have quirks: multiple of 3 → Bip, of 5 → Boop, of both → BipBoop. BOOP.",
				goal: "For each number from 1 to 15, print Bip, Boop, BipBoop or the number.",
				starter: "for i in range(1, 16) {\n    // multiple of 3 and 5: BipBoop; of 3: Bip; of 5: Boop; otherwise the number\n    print(i);\n}\n",
				runs: [{ out: "1\n2\nBip\n4\nBoop\nBip\n7\n8\nBip\nBoop\n11\nBip\n13\n14\nBipBoop" }],
				must: [["%", "Zixou computes with the remainder of a division: the % operator."]],
				hints: ["i % 3 == 0 means \"i is a multiple of 3\".", "Test the \"multiple of 3 AND 5\" case first (i % 15 == 0), otherwise Bip always wins."],
				win: "BEEP BOOP BEEP. Translation: \"thank you, human\".",
			},
		},
		{
			id: "mamie", emoji: "👵", color: "#c77dff",
			fr: {
				who: "Mamie Octet", title: "Les fournées",
				story: "Mon petit, chaque fournée fait 12 cookies. Écris-moi une fonction, je n'ai plus l'âge de recompter. Et mets ton gilet.",
				goal: "Complète la fonction cookies pour qu'elle renvoie le bon nombre.",
				starter: "func cookies(fournees int) int {\n    return 0;   // 12 cookies par fournée\n}\nprint(\"1 fournée :\", cookies(1));\nprint(\"3 fournées :\", cookies(3));\nprint(\"10 fournées :\", cookies(10));\n",
				runs: [{ out: "1 fournée : 12\n3 fournées : 36\n10 fournées : 120" }],
				must: [["func\\s+cookies", "Mamie veut sa fonction cookies, pas autre chose !"]],
				hints: ["Une fonction renvoie sa valeur avec return.", "return fournees * 12;"],
				win: "Mamie te pince la joue et te glisse un cookie. Encore chaud.",
			},
			en: {
				who: "Granny Byte", title: "The batches",
				story: "Dear, each batch makes 12 cookies. Write me a function, I'm too old to count them again. And put your cardigan on.",
				goal: "Complete the cookies function so it returns the right number.",
				starter: "func cookies(batches int) int {\n    return 0;   // 12 cookies per batch\n}\nprint(\"1 batch:\", cookies(1));\nprint(\"3 batches:\", cookies(3));\nprint(\"10 batches:\", cookies(10));\n",
				runs: [{ out: "1 batch: 12\n3 batches: 36\n10 batches: 120" }],
				must: [["func\\s+cookies", "Granny wants her cookies function, nothing else!"]],
				hints: ["A function gives back its value with return.", "return batches * 12;"],
				win: "Granny pinches your cheek and slips you a cookie. Still warm.",
			},
		},
		{
			id: "escargot", emoji: "🐌", color: "#90be6d",
			fr: {
				who: "Turbo l'escargot", title: "Les mots à l'envers",
				story: "Je vais si lentement que j'ai le temps de lire les mots dans les deux sens. Un palindrome se lit pareil à l'endroit et à l'envers : kayak, radar… Aide-moi à les repérer.",
				goal: "Complète palindrome pour qu'elle dise si un mot se lit pareil dans les deux sens.",
				starter: "func palindrome(mot string) bool {\n    return false;   // compare le mot avec son envers\n}\nfor mot in [\"kayak\", \"turbo\", \"radar\", \"zix\"] {\n    if palindrome(mot) { print(mot, \": palindrome\"); } else { print(mot, \": pas un palindrome\"); }\n}\n",
				runs: [{ out: "kayak : palindrome\nturbo : pas un palindrome\nradar : palindrome\nzix : pas un palindrome" }],
				must: [["return\\s+(?!false\\b|true\\b)", "Turbo veut que la fonction calcule vraiment la réponse, pas un simple return false."]],
				hints: ["reverse(\"abc\") donne \"cba\".", "return reverse(mot) == mot;"],
				win: "Turbo est arrivé au bout de la page. Il ne lui a fallu que trois jours.",
			},
			en: {
				who: "Turbo the snail", title: "Backwards words",
				story: "I'm so slow I have time to read words both ways. A palindrome reads the same forwards and backwards: kayak, radar… Help me spot them.",
				goal: "Complete palindrome so it tells whether a word reads the same both ways.",
				starter: "func palindrome(word string) bool {\n    return false;   // compare the word with its reverse\n}\nfor word in [\"kayak\", \"turbo\", \"radar\", \"zix\"] {\n    if palindrome(word) { print(word + \":\", \"palindrome\"); } else { print(word + \":\", \"not a palindrome\"); }\n}\n",
				runs: [{ out: "kayak: palindrome\nturbo: not a palindrome\nradar: palindrome\nzix: not a palindrome" }],
				must: [["return\\s+(?!false\\b|true\\b)", "Turbo wants the function to really compute the answer, not just return false."]],
				hints: ["reverse(\"abc\") gives \"cba\".", "return reverse(word) == word;"],
				win: "Turbo reached the end of the page. It only took him three days.",
			},
		},
		{
			id: "facteur", emoji: "📦", color: "#e9c46a",
			fr: {
				who: "Colis le facteur", title: "Le colis déplacé",
				story: "Je dois livrer la même liste de courses à deux maisons, mais Zix refuse : il paraît qu'une liste n'a qu'un seul propriétaire. Répare ma tournée, sans supprimer de livraison !",
				goal: "Fais compiler le programme : les deux maisons doivent recevoir leur liste.",
				starter: "func livrer(maison string, liste array) {\n    print(maison, \"reçoit\", len(liste), \"articles\");\n}\nvar courses = [\"pain\", \"lait\", \"chocolat\"];\nvar copie = courses;\nlivrer(\"Maison bleue\", copie);\nlivrer(\"Maison rouge\", courses);\n",
				runs: [{ out: "Maison bleue reçoit 3 articles\nMaison rouge reçoit 3 articles" }],
				must: [["livrer\\(\"Maison bleue\"", "La maison bleue attend toujours son colis !"], ["livrer\\(\"Maison rouge\"", "La maison rouge attend toujours son colis !"]],
				hints: ["« var copie = courses » donne la liste à copie : courses n'est plus utilisable ensuite.", "clone(courses) fait une vraie copie. Ou passe directement courses aux deux livraisons : livrer ne fait que la lire."],
				win: "Ding dong ! Deux maisons livrées, zéro liste perdue. Prime de fin d'année assurée.",
			},
			en: {
				who: "Parcel the mail carrier", title: "The moved parcel",
				story: "I have to deliver the same shopping list to two houses, but Zix refuses: apparently a list has only one owner. Fix my round without dropping a delivery!",
				goal: "Make the program compile: both houses must get their list.",
				starter: "func deliver(house string, list array) {\n    print(house, \"gets\", len(list), \"items\");\n}\nvar groceries = [\"bread\", \"milk\", \"chocolate\"];\nvar copy = groceries;\ndeliver(\"Blue house\", copy);\ndeliver(\"Red house\", groceries);\n",
				runs: [{ out: "Blue house gets 3 items\nRed house gets 3 items" }],
				must: [["deliver\\(\"Blue house\"", "The blue house is still waiting for its parcel!"], ["deliver\\(\"Red house\"", "The red house is still waiting for its parcel!"]],
				hints: ["\"var copy = groceries\" gives the list to copy: groceries can't be used afterwards.", "clone(groceries) makes a real copy. Or pass groceries to both deliveries directly: deliver only reads it."],
				win: "Ding dong! Two houses delivered, zero lists lost. Year-end bonus secured.",
			},
		},
		{
			id: "sorciere", emoji: "🧙‍♀️", color: "#7b2cbf",
			fr: {
				who: "Margot la sorcière", title: "L'inventaire",
				story: "Mon chaudron a débordé et mes ingrédients sont en vrac. Compte combien j'ai de chaque, sinon ma potion d'invisibilité va encore rater (et ça se voit).",
				goal: "Remplis la map compte : combien de fois apparaît chaque ingrédient.",
				starter: "var ingredients = [\"crapaud\", \"ortie\", \"crapaud\", \"lune\", \"ortie\", \"crapaud\"];\nvar compte = map();\n// compte chaque ingrédient dans la map\nfor nom in sort(keys(compte)) {\n    print(nom, \":\", compte[nom]);\n}\n",
				runs: [{ out: "crapaud : 3\nlune : 1\nortie : 2" }],
				must: [["for\\s+\\w+\\s+in\\s+ingredients", "Margot veut que tu parcoures les ingrédients avec une boucle."]],
				hints: ["has(compte, x) dit si la clé x existe déjà.", "for i in ingredients { if has(compte, i) { compte[i] += 1; } else { compte[i] = 1; } }"],
				win: "Pouf ! Margot a disparu… La potion marche. Enfin, on suppose.",
			},
			en: {
				who: "Margot the witch", title: "The inventory",
				story: "My cauldron boiled over and my ingredients are all over the place. Count how many of each I have, or my invisibility potion will fail again (and it shows).",
				goal: "Fill the count map: how many times each ingredient appears.",
				starter: "var ingredients = [\"toad\", \"nettle\", \"toad\", \"moon\", \"nettle\", \"toad\"];\nvar count = map();\n// count each ingredient in the map\nfor name in sort(keys(count)) {\n    print(name + \":\", count[name]);\n}\n",
				runs: [{ out: "moon: 1\nnettle: 2\ntoad: 3" }],
				must: [["for\\s+\\w+\\s+in\\s+ingredients", "Margot wants you to go through the ingredients with a loop."]],
				hints: ["has(count, x) tells whether the key x already exists.", "for i in ingredients { if has(count, i) { count[i] += 1; } else { count[i] = 1; } }"],
				win: "Poof! Margot vanished… The potion works. Well, we assume.",
			},
		},
		{
			id: "trex", emoji: "🦖", color: "#2d6a4f",
			fr: {
				who: "Rex le T-Rex", title: "L'escalier (boss final)",
				story: "RAAAH ! Avec mes petits bras, je monte les marches une par une ou deux par deux. De combien de façons puis-je monter un escalier de 10 marches ? Je veux une fonction, pas une réponse trouvée sur Internet.",
				goal: "Écris facons(n) : le nombre de façons de monter n marches.",
				starter: "func facons(n int) int {\n    // 1 marche : 1 façon ; 2 marches : 2 façons\n    return 0;\n}\nprint(\"Rex peut monter 10 marches de\", facons(10), \"façons\");\n",
				runs: [{ out: "Rex peut monter 10 marches de 89 façons" }],
				mustNot: [["\\b89\\b", "Rex a de petits bras, mais il voit très bien que tu as recopié la réponse."]],
				hints: ["Pour arriver à la marche n, le dernier pas fait 1 ou 2 marches.", "if n <= 2 { return n; } return facons(n - 1) + facons(n - 2);"],
				win: "RAAAAAH ! (C'est un rugissement de fierté.) Tu as relevé les 10 défis !",
			},
			en: {
				who: "Rex the T-Rex", title: "The staircase (final boss)",
				story: "RAAAH! With my tiny arms I climb stairs one or two steps at a time. In how many ways can I climb a 10-step staircase? I want a function, not an answer found online.",
				goal: "Write ways(n): the number of ways to climb n steps.",
				starter: "func ways(n int) int {\n    // 1 step: 1 way; 2 steps: 2 ways\n    return 0;\n}\nprint(\"Rex can climb 10 steps in\", ways(10), \"ways\");\n",
				runs: [{ out: "Rex can climb 10 steps in 89 ways" }],
				mustNot: [["\\b89\\b", "Rex has tiny arms, but he can clearly see you copied the answer."]],
				hints: ["To reach step n, the last move is 1 or 2 steps.", "if n <= 2 { return n; } return ways(n - 1) + ways(n - 2);"],
				win: "RAAAAAH! (That's a proud roar.) You beat all 10 challenges!",
			},
		},
	];
	// Vérifie une solution. run(src, stdin) -> Promise<{code, out, err}>.
	// Renvoie {ok, kind: "rule"|"error"|"output", msg, expected, got, line}.
	async function check(t, src, run) {
		const strip = (s) => s.replace(/\/\/[^\n]*/g, ""); // les commentaires ne comptent pas
		for (const [re, msg] of t.must || []) if (!new RegExp(re).test(strip(src))) return { ok: false, kind: "rule", msg };
		for (const [re, msg] of t.mustNot || []) if (new RegExp(re).test(strip(src))) return { ok: false, kind: "rule", msg };
		for (const r of t.runs) {
			const res = await run(src, r.stdin || "");
			if (res.code !== 0) return { ok: false, kind: "error", err: res.err || res.out };
			const norm = (s) => s.replace(/\r/g, "").split("\n").map((l) => l.replace(/\s+$/, "")).join("\n").replace(/\n+$/, "");
			const want = norm(r.out), got = norm(res.out);
			if (want !== got) {
				const w = want.split("\n"), g = got.split("\n");
				let i = 0;
				while (i < w.length && w[i] === g[i]) i++;
				return { ok: false, kind: "output", expected: w[i] ?? "", got: g[i] ?? "", line: i + 1, stdin: r.stdin };
			}
		}
		return { ok: true };
	}
	root.ZIX_CHALLENGES = C;
	root.zixCheckChallenge = check;
	if (typeof module !== "undefined") module.exports = { challenges: C, check };
})(typeof window !== "undefined" ? window : globalThis);
