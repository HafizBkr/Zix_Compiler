// challenges-data.js — les 30 défis du playground (français et anglais).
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
				who: "Kossi le chat", title: "Premier miaou",
				story: "Miaou ! Je suis Kossi. Les humains disent « Hello world » ; nous, les chats, on a plus de classe. Fais-moi parler !",
				goal: "Affiche exactement la phrase de Kossi.",
				starter: "// Fais dire à Kossi : Miaou, le monde !\nprint(\"...\");\n",
				runs: [{ out: "Miaou, le monde !" }],
				hints: ["Remplace les trois points entre les guillemets.", "Attention aux espaces et à la ponctuation : « Miaou, le monde ! »."],
				win: "Ronronnement de satisfaction. Tu parles déjà le chat !",
			},
			en: {
				who: "Kossi the cat", title: "First meow",
				story: "Meow! I'm Kossi. Humans say \"Hello world\"; we cats have more style. Make me talk!",
				goal: "Print Kossi's sentence exactly.",
				starter: "// Make Kossi say: Meow, world!\nprint(\"...\");\n",
				runs: [{ out: "Meow, world!" }],
				hints: ["Replace the three dots between the quotes.", "Mind the spaces and punctuation: \"Meow, world!\"."],
				win: "Purr of satisfaction. You already speak cat!",
			},
		},
		{
			id: "pizza", emoji: "🍕", color: "#e76f51",
			fr: {
				who: "Komlan le pizzaïolo", title: "L'addition, per favore",
				story: "Mamma mia ! Trois pizzas à 12 pièces et une limonade à 3 pièces… et ma calculatrice est tombée dans la sauce tomate.",
				goal: "Calcule le total à partir des variables (pas en écrivant le résultat !).",
				starter: "var pizzas = 3;\nvar prix_pizza = 12;\nvar limonade = 3;\nvar total = 0;   // à toi de calculer !\nprint(\"Total :\", total, \"pièces\");\n",
				runs: [{ out: "Total : 39 pièces" }],
				mustNot: [["\\b39\\b", "Komlan veut un vrai calcul, pas un nombre recopié !"]],
				hints: ["Le prix des pizzas, c'est pizzas * prix_pizza.", "total = pizzas * prix_pizza + limonade;"],
				win: "Perfetto ! Komlan t'offre une part (virtuelle).",
			},
			en: {
				who: "Komlan the pizza chef", title: "The bill, per favore",
				story: "Mamma mia! Three pizzas at 12 coins and a lemonade at 3 coins… and my calculator fell into the tomato sauce.",
				goal: "Compute the total from the variables (not by typing the result!).",
				starter: "var pizzas = 3;\nvar pizza_price = 12;\nvar lemonade = 3;\nvar total = 0;   // your turn to compute!\nprint(\"Total:\", total, \"coins\");\n",
				runs: [{ out: "Total: 39 coins" }],
				mustNot: [["\\b39\\b", "Komlan wants a real computation, not a copied number!"]],
				hints: ["The pizzas cost pizzas * pizza_price.", "total = pizzas * pizza_price + lemonade;"],
				win: "Perfetto! Komlan offers you a (virtual) slice.",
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
				who: "Kodjo le dragon", title: "Le trésor",
				story: "Je suis Kodjo, dragon depuis 800 ans, et je ne sais toujours pas compter mon or. Mes coffres sont dans un tableau, aide-moi avec une boucle.",
				goal: "Additionne tous les coffres avec une boucle for.",
				starter: "var coffres = [120, 45, 300, 15];\nvar total = 0;\n// additionne tous les coffres avec une boucle for\nprint(\"Kodjo possède\", total, \"pièces d'or\");\n",
				runs: [{ out: "Kodjo possède 480 pièces d'or" }],
				must: [["\\bfor\\b", "Kodjo insiste : une boucle for, comme les grands dragons."]],
				mustNot: [["\\b480\\b", "Kodjo sent l'arnaque : calcule, ne recopie pas !"]],
				hints: ["for c in coffres { … } parcourt chaque coffre.", "for c in coffres { total += c; }"],
				win: "Kodjo crache une petite flamme de joie. Attention aux sourcils.",
			},
			en: {
				who: "Kodjo the dragon", title: "The treasure",
				story: "I'm Kodjo, a dragon for 800 years, and I still can't count my gold. My chests are in an array; help me with a loop.",
				goal: "Add up all the chests with a for loop.",
				starter: "var chests = [120, 45, 300, 15];\nvar total = 0;\n// add up all the chests with a for loop\nprint(\"Kodjo owns\", total, \"gold coins\");\n",
				runs: [{ out: "Kodjo owns 480 gold coins" }],
				must: [["\\bfor\\b", "Kodjo insists: a for loop, like grown-up dragons."]],
				mustNot: [["\\b480\\b", "Kodjo smells a scam: compute it, don't copy it!"]],
				hints: ["for c in chests { … } goes through each chest.", "for c in chests { total += c; }"],
				win: "Kodjo breathes a small flame of joy. Mind your eyebrows.",
			},
		},
		{
			id: "robot", emoji: "🤖", color: "#457b9d",
			fr: {
				who: "Edem le robot", title: "Bip Boop",
				story: "BIP. Je suis Edem. Je compte de 1 à 15, mais mes circuits ont des manies : multiple de 3 → Bip, de 5 → Boop, des deux → BipBoop. BOOP.",
				goal: "Pour chaque nombre de 1 à 15, affiche Bip, Boop, BipBoop ou le nombre.",
				starter: "for i in range(1, 16) {\n    // multiple de 3 et de 5 : BipBoop ; de 3 : Bip ; de 5 : Boop ; sinon le nombre\n    print(i);\n}\n",
				runs: [{ out: "1\n2\nBip\n4\nBoop\nBip\n7\n8\nBip\nBoop\n11\nBip\n13\n14\nBipBoop" }],
				must: [["%", "Edem calcule avec le reste de la division : l'opérateur %."]],
				hints: ["i % 3 == 0 veut dire « i est un multiple de 3 ».", "Teste d'abord le cas « multiple de 3 ET de 5 » (i % 15 == 0), sinon Bip gagne toujours."],
				win: "BIP BOOP BIP. Traduction : « merci, humain ».",
			},
			en: {
				who: "Edem the robot", title: "Beep Boop",
				story: "BEEP. I'm Edem. I count from 1 to 15, but my circuits have quirks: multiple of 3 → Bip, of 5 → Boop, of both → BipBoop. BOOP.",
				goal: "For each number from 1 to 15, print Bip, Boop, BipBoop or the number.",
				starter: "for i in range(1, 16) {\n    // multiple of 3 and 5: BipBoop; of 3: Bip; of 5: Boop; otherwise the number\n    print(i);\n}\n",
				runs: [{ out: "1\n2\nBip\n4\nBoop\nBip\n7\n8\nBip\nBoop\n11\nBip\n13\n14\nBipBoop" }],
				must: [["%", "Edem computes with the remainder of a division: the % operator."]],
				hints: ["i % 3 == 0 means \"i is a multiple of 3\".", "Test the \"multiple of 3 AND 5\" case first (i % 15 == 0), otherwise Bip always wins."],
				win: "BEEP BOOP BEEP. Translation: \"thank you, human\".",
			},
		},
		{
			id: "mamie", emoji: "👵", color: "#c77dff",
			fr: {
				who: "Mamie Abla", title: "Les fournées",
				story: "Mon petit, chaque fournée fait 12 cookies. Écris-moi une fonction, je n'ai plus l'âge de recompter. Et mets ton gilet.",
				goal: "Complète la fonction cookies pour qu'elle renvoie le bon nombre.",
				starter: "func cookies(fournees int) int {\n    return 0;   // 12 cookies par fournée\n}\nprint(\"1 fournée :\", cookies(1));\nprint(\"3 fournées :\", cookies(3));\nprint(\"10 fournées :\", cookies(10));\n",
				runs: [{ out: "1 fournée : 12\n3 fournées : 36\n10 fournées : 120" }],
				must: [["func\\s+cookies", "Mamie veut sa fonction cookies, pas autre chose !"]],
				hints: ["Une fonction renvoie sa valeur avec return.", "return fournees * 12;"],
				win: "Mamie te pince la joue et te glisse un cookie. Encore chaud.",
			},
			en: {
				who: "Granny Abla", title: "The batches",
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
				who: "Kokou l'escargot", title: "Les mots à l'envers",
				story: "Je vais si lentement que j'ai le temps de lire les mots dans les deux sens. Un palindrome se lit pareil à l'endroit et à l'envers : kayak, radar… Aide-moi à les repérer.",
				goal: "Complète palindrome pour qu'elle dise si un mot se lit pareil dans les deux sens.",
				starter: "func palindrome(mot string) bool {\n    return false;   // compare le mot avec son envers\n}\nfor mot in [\"kayak\", \"kokou\", \"radar\", \"zix\"] {\n    if palindrome(mot) { print(mot, \": palindrome\"); } else { print(mot, \": pas un palindrome\"); }\n}\n",
				runs: [{ out: "kayak : palindrome\nkokou : pas un palindrome\nradar : palindrome\nzix : pas un palindrome" }],
				must: [["return\\s+(?!false\\b|true\\b)", "Kokou veut que la fonction calcule vraiment la réponse, pas un simple return false."]],
				hints: ["reverse(\"abc\") donne \"cba\".", "return reverse(mot) == mot;"],
				win: "Kokou est arrivé au bout de la page. Il ne lui a fallu que trois jours.",
			},
			en: {
				who: "Kokou the snail", title: "Backwards words",
				story: "I'm so slow I have time to read words both ways. A palindrome reads the same forwards and backwards: kayak, radar… Help me spot them.",
				goal: "Complete palindrome so it tells whether a word reads the same both ways.",
				starter: "func palindrome(word string) bool {\n    return false;   // compare the word with its reverse\n}\nfor word in [\"kayak\", \"kokou\", \"radar\", \"zix\"] {\n    if palindrome(word) { print(word + \":\", \"palindrome\"); } else { print(word + \":\", \"not a palindrome\"); }\n}\n",
				runs: [{ out: "kayak: palindrome\nkokou: not a palindrome\nradar: palindrome\nzix: not a palindrome" }],
				must: [["return\\s+(?!false\\b|true\\b)", "Kokou wants the function to really compute the answer, not just return false."]],
				hints: ["reverse(\"abc\") gives \"cba\".", "return reverse(word) == word;"],
				win: "Kokou reached the end of the page. It only took him three days.",
			},
		},
		{
			id: "facteur", emoji: "📦", color: "#e9c46a",
			fr: {
				who: "Yawo le facteur", title: "Le colis déplacé",
				story: "Je dois livrer la même liste de courses à deux maisons, mais Zix refuse : il paraît qu'une liste n'a qu'un seul propriétaire. Répare ma tournée, sans supprimer de livraison !",
				goal: "Fais compiler le programme : les deux maisons doivent recevoir leur liste.",
				starter: "func livrer(maison string, liste array) {\n    print(maison, \"reçoit\", len(liste), \"articles\");\n}\nvar courses = [\"pain\", \"lait\", \"chocolat\"];\nvar copie = courses;\nlivrer(\"Maison bleue\", copie);\nlivrer(\"Maison rouge\", courses);\n",
				runs: [{ out: "Maison bleue reçoit 3 articles\nMaison rouge reçoit 3 articles" }],
				must: [["livrer\\(\"Maison bleue\"", "La maison bleue attend toujours son colis !"], ["livrer\\(\"Maison rouge\"", "La maison rouge attend toujours son colis !"]],
				hints: ["« var copie = courses » donne la liste à copie : courses n'est plus utilisable ensuite.", "clone(courses) fait une vraie copie. Ou passe directement courses aux deux livraisons : livrer ne fait que la lire."],
				win: "Ding dong ! Deux maisons livrées, zéro liste perdue. Prime de fin d'année assurée.",
			},
			en: {
				who: "Yawo the mail carrier", title: "The moved parcel",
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
				who: "Ama la sorcière", title: "L'inventaire",
				story: "Mon chaudron a débordé et mes ingrédients sont en vrac. Compte combien j'ai de chaque, sinon ma potion d'invisibilité va encore rater (et ça se voit).",
				goal: "Remplis la map compte : combien de fois apparaît chaque ingrédient.",
				starter: "var ingredients = [\"crapaud\", \"ortie\", \"crapaud\", \"lune\", \"ortie\", \"crapaud\"];\nvar compte = map();\n// compte chaque ingrédient dans la map\nfor nom in sort(keys(compte)) {\n    print(nom, \":\", compte[nom]);\n}\n",
				runs: [{ out: "crapaud : 3\nlune : 1\nortie : 2" }],
				must: [["for\\s+\\w+\\s+in\\s+ingredients", "Ama veut que tu parcoures les ingrédients avec une boucle."]],
				hints: ["has(compte, x) dit si la clé x existe déjà.", "for i in ingredients { if has(compte, i) { compte[i] += 1; } else { compte[i] = 1; } }"],
				win: "Pouf ! Ama a disparu… La potion marche. Enfin, on suppose.",
			},
			en: {
				who: "Ama the witch", title: "The inventory",
				story: "My cauldron boiled over and my ingredients are all over the place. Count how many of each I have, or my invisibility potion will fail again (and it shows).",
				goal: "Fill the count map: how many times each ingredient appears.",
				starter: "var ingredients = [\"toad\", \"nettle\", \"toad\", \"moon\", \"nettle\", \"toad\"];\nvar count = map();\n// count each ingredient in the map\nfor name in sort(keys(count)) {\n    print(name + \":\", count[name]);\n}\n",
				runs: [{ out: "moon: 1\nnettle: 2\ntoad: 3" }],
				must: [["for\\s+\\w+\\s+in\\s+ingredients", "Ama wants you to go through the ingredients with a loop."]],
				hints: ["has(count, x) tells whether the key x already exists.", "for i in ingredients { if has(count, i) { count[i] += 1; } else { count[i] = 1; } }"],
				win: "Poof! Ama vanished… The potion works. Well, we assume.",
			},
		},
		{"id": "chouette", "emoji": "🦉", "color": "#6d597a", "fr": {"who": "Akossiwa la chouette", "title": "Le compte à rebours", "story": "Hou hou… Je suis Akossiwa. Chaque nuit, je compte de 10 à 1 avant de hululer. Mais à mon âge, je m'endors à 7. Aide-moi avec une boucle while.", "goal": "Affiche 10, 9, … 1 (un par ligne), puis « Hou hou ! ».", "starter": "var n = 10;\n// tant que n est plus grand que 0 : affiche n, puis enlève 1\nprint(\"Hou hou !\");\n", "runs": [{"out": "10\n9\n8\n7\n6\n5\n4\n3\n2\n1\nHou hou !"}], "must": [["\\bwhile\\b", "Akossiwa compte avec une boucle while, c'est une tradition."]], "hints": ["while n > 0 { … } répète tant que n est positif.", "Dans la boucle : print(n); puis n -= 1;"], "win": "HOU HOU ! Toute la forêt est réveillée. Bravo (désolé pour les voisins)."}, "en": {"who": "Akossiwa the owl", "title": "The countdown", "story": "Hoo hoo… I'm Akossiwa. Every night I count from 10 down to 1 before hooting. But at my age I fall asleep at 7. Help me with a while loop.", "goal": "Print 10, 9, … 1 (one per line), then \"Hoo hoo!\".", "starter": "var n = 10;\n// while n is greater than 0: print n, then subtract 1\nprint(\"Hoo hoo!\");\n", "runs": [{"out": "10\n9\n8\n7\n6\n5\n4\n3\n2\n1\nHoo hoo!"}], "must": [["\\bwhile\\b", "Akossiwa counts with a while loop, it's tradition."]], "hints": ["while n > 0 { … } repeats as long as n is positive.", "Inside the loop: print(n); then n -= 1;"], "win": "HOO HOO! The whole forest is awake. Well done (sorry about the neighbours)."}},
		{"id": "manchot", "emoji": "🐧", "color": "#264653", "fr": {"who": "Komi le manchot", "title": "Il fait combien ?", "story": "Brrr. Je suis Komi. Mon cousin d'Amérique parle en degrés Fahrenheit et je ne comprends rien. Écris-moi une fonction de conversion.", "goal": "Complète fahrenheit(c) : F = C × 9 / 5 + 32.", "starter": "func fahrenheit(c int) int {\n    return 0;   // à corriger\n}\nfor c in [-40, 0, 25, 100] {\n    print(c, \"°C =\", fahrenheit(c), \"°F\");\n}\n", "runs": [{"out": "-40 °C = -40 °F\n0 °C = 32 °F\n25 °C = 77 °F\n100 °C = 212 °F"}], "mustNot": [["\\b(77|212)\\b", "Komi veut une vraie conversion, pas des résultats recopiés !"]], "hints": ["La formule : c * 9 / 5 + 32.", "return c * 9 / 5 + 32;"], "win": "Komi a enfin compris son cousin : « 77 °F ? Mais c'est la canicule ! »"}, "en": {"who": "Komi the penguin", "title": "How cold is it?", "story": "Brrr. I'm Komi. My American cousin talks in degrees Fahrenheit and I understand nothing. Write me a conversion function.", "goal": "Complete fahrenheit(c): F = C × 9 / 5 + 32.", "starter": "func fahrenheit(c int) int {\n    return 0;   // fix me\n}\nfor c in [-40, 0, 25, 100] {\n    print(c, \"°C =\", fahrenheit(c), \"°F\");\n}\n", "runs": [{"out": "-40 °C = -40 °F\n0 °C = 32 °F\n25 °C = 77 °F\n100 °C = 212 °F"}], "mustNot": [["\\b(77|212)\\b", "Komi wants a real conversion, not copied results!"]], "hints": ["The formula: c * 9 / 5 + 32.", "return c * 9 / 5 + 32;"], "win": "Komi finally gets his cousin: \"77 °F? That's a heatwave!\""}},
		{"id": "abeille", "emoji": "🐝", "color": "#f9c74f", "fr": {"who": "Afi l'abeille", "title": "Le rapport de la ruche", "story": "Bzz bzz ! La reine veut un rapport soigné : une phrase par abeille. Les + dans tous les sens, ça la pique. Utilise une chaîne formatée f\"…\".", "goal": "Pour chaque abeille, affiche « <nom> a butiné <n> fleurs » avec un f\"…\".", "starter": "var noms = [\"Essi\", \"Dzifa\", \"Sena\"];\nvar fleurs = [12, 7, 30];\nfor i in range(len(noms)) {\n    // une phrase par abeille, avec f\"…\"\n}\n", "runs": [{"out": "Essi a butiné 12 fleurs\nDzifa a butiné 7 fleurs\nSena a butiné 30 fleurs"}], "must": [["f\"", "La reine exige une chaîne formatée : f\"… {variable} …\"."]], "hints": ["Dans un f\"…\", {expression} est remplacé par sa valeur.", "print(f\"{noms[i]} a butiné {fleurs[i]} fleurs\");"], "win": "La reine est ravie. Tu reçois une médaille en cire d'abeille."}, "en": {"who": "Afi the bee", "title": "The hive report", "story": "Buzz buzz! The queen wants a neat report: one sentence per bee. Pluses all over the place sting her. Use a formatted string f\"…\".", "goal": "For each bee, print \"<name> visited <n> flowers\" with an f\"…\".", "starter": "var names = [\"Essi\", \"Dzifa\", \"Sena\"];\nvar flowers = [12, 7, 30];\nfor i in range(len(names)) {\n    // one sentence per bee, with f\"…\"\n}\n", "runs": [{"out": "Essi visited 12 flowers\nDzifa visited 7 flowers\nSena visited 30 flowers"}], "must": [["f\"", "The queen demands a formatted string: f\"… {variable} …\"."]], "hints": ["In an f\"…\", {expression} is replaced by its value.", "print(f\"{names[i]} visited {flowers[i]} flowers\");"], "win": "The queen is delighted. You get a beeswax medal."}},
		{"id": "vampire", "emoji": "🧛", "color": "#9d0208", "fr": {"who": "Comte Kofi le vampire", "title": "Le cri dans la nuit", "story": "Mouahaha ! Je suis le comte Kofi. Quand je prononce un nom, il doit résonner dans tout le château : EN MAJUSCULES, suivi de trois points d'exclamation.", "goal": "Lis un nom avec input() et affiche-le en majuscules suivi de « !!! ».", "starter": "var nom = input();\nprint(nom);   // en majuscules, avec !!!\n", "runs": [{"stdin": "dracula\n", "out": "DRACULA !!!"}, {"stdin": "Igor\n", "out": "IGOR !!!"}], "must": [["upper\\(", "Le comte connaît une fonction qui met en majuscules : upper()."]], "hints": ["upper(s) renvoie s en majuscules.", "print(upper(nom) + \" !!!\");"], "win": "Les chauves-souris s'envolent. Effet garanti."}, "en": {"who": "Count Kofi the vampire", "title": "A cry in the night", "story": "Mwahaha! I'm Count Kofi. When I say a name, it must echo through the whole castle: IN CAPITALS, followed by three exclamation marks.", "goal": "Read a name with input() and print it in capitals followed by \"!!!\".", "starter": "var name = input();\nprint(name);   // in capitals, with !!!\n", "runs": [{"stdin": "dracula\n", "out": "DRACULA!!!"}, {"stdin": "Igor\n", "out": "IGOR!!!"}], "must": [["upper\\(", "The count knows a function for capitals: upper()."]], "hints": ["upper(s) returns s in capitals.", "print(upper(name) + \"!!!\");"], "win": "The bats fly away. Guaranteed effect."}},
		{"id": "perroquet", "emoji": "🦜", "color": "#43aa8b", "fr": {"who": "Kafui le perroquet", "title": "Répète après moi", "story": "Kafui ! Kafui ! Je répète tout trois fois, séparé par des tirets. C'est mon métier. Mais j'ai perdu ma voix, prête-moi la tienne.", "goal": "Lis un mot et affiche-le trois fois, séparé par « - » (ex. : salut-salut-salut).", "starter": "var mot = input();\nprint(mot);\n", "runs": [{"stdin": "salut\n", "out": "salut-salut-salut"}, {"stdin": "crackers\n", "out": "crackers-crackers-crackers"}], "hints": ["join([mot, mot, mot], \"-\") colle les éléments avec un séparateur.", "Ou bien : mot + \"-\" + mot + \"-\" + mot."], "win": "Kafui ! Kafui ! Kafui ! (Il est content.)"}, "en": {"who": "Kafui the parrot", "title": "Repeat after me", "story": "Kafui! Kafui! I repeat everything three times, separated by dashes. It's my job. But I lost my voice, lend me yours.", "goal": "Read a word and print it three times, separated by \"-\" (e.g. hello-hello-hello).", "starter": "var word = input();\nprint(word);\n", "runs": [{"stdin": "hello\n", "out": "hello-hello-hello"}, {"stdin": "crackers\n", "out": "crackers-crackers-crackers"}], "hints": ["join([word, word, word], \"-\") glues the elements with a separator.", "Or: word + \"-\" + word + \"-\" + word."], "win": "Kafui! Kafui! Kafui! (She's happy.)"}},
		{"id": "inspecteur", "emoji": "🕵️", "color": "#5e548e", "fr": {"who": "Inspecteur Mawuli", "title": "Le plus gros suspect", "story": "Élémentaire ! Le coupable est celui qui a mangé le plus de gâteaux. Mais la fonction max() a été kidnappée. Trouve le plus grand nombre toi-même, avec une boucle.", "goal": "Trouve le plus grand nombre du tableau sans utiliser max().", "starter": "var gateaux = [3, 17, 8, 42, 15, 9];\nvar record = 0;\n// parcours le tableau et garde le plus grand\nprint(\"Le coupable a mangé\", record, \"gâteaux\");\n", "runs": [{"out": "Le coupable a mangé 42 gâteaux"}], "must": [["\\bfor\\b", "L'inspecteur mène l'enquête suspect par suspect : une boucle for."]], "mustNot": [["max\\(", "max() a été kidnappée ! Fais-le avec une boucle et un if."]], "hints": ["Parcours le tableau avec for g in gateaux { … }.", "if g > record { record = g; }"], "win": "Affaire classée. Le coupable avait encore de la crème sur la moustache."}, "en": {"who": "Inspector Mawuli", "title": "The biggest suspect", "story": "Elementary! The culprit is whoever ate the most cakes. But the max() function has been kidnapped. Find the largest number yourself, with a loop.", "goal": "Find the largest number in the array without using max().", "starter": "var cakes = [3, 17, 8, 42, 15, 9];\nvar record = 0;\n// go through the array and keep the largest\nprint(\"The culprit ate\", record, \"cakes\");\n", "runs": [{"out": "The culprit ate 42 cakes"}], "must": [["\\bfor\\b", "The inspector investigates suspect by suspect: a for loop."]], "mustNot": [["max\\(", "max() has been kidnapped! Do it with a loop and an if."]], "hints": ["Go through the array with for c in cakes { … }.", "if c > record { record = c; }"], "win": "Case closed. The culprit still had cream on his moustache."}},
		{"id": "pieuvre", "emoji": "🐙", "color": "#f72585", "fr": {"who": "Enyonam la pieuvre", "title": "Les voyelles", "story": "Avec mes huit bras, je compte tout. Sauf les voyelles : elles glissent entre mes ventouses. Compte les voyelles (a, e, i, o, u, y) du mot qu'on te donne.", "goal": "Lis un mot (en minuscules) et affiche son nombre de voyelles.", "starter": "var mot = input();\nvar n = 0;\n// parcours chaque lettre du mot\nprint(mot, \":\", n, \"voyelles\");\n", "runs": [{"stdin": "poulpe\n", "out": "poulpe : 3 voyelles"}, {"stdin": "zix\n", "out": "zix : 1 voyelles"}, {"stdin": "aquarium\n", "out": "aquarium : 5 voyelles"}], "hints": ["for c in mot { … } parcourt chaque lettre.", "contains(\"aeiouy\", c) dit si la lettre c est une voyelle."], "win": "Enyonam applaudit des huit bras. Ça fait beaucoup d'applaudissements."}, "en": {"who": "Enyonam the octopus", "title": "The vowels", "story": "With my eight arms I count everything. Except vowels: they slip between my suckers. Count the vowels (a, e, i, o, u, y) of the word you're given.", "goal": "Read a word (lowercase) and print how many vowels it has.", "starter": "var word = input();\nvar n = 0;\n// go through each letter of the word\nprint(word + \":\", n, \"vowels\");\n", "runs": [{"stdin": "octopus\n", "out": "octopus: 3 vowels"}, {"stdin": "zix\n", "out": "zix: 1 vowels"}, {"stdin": "aquarium\n", "out": "aquarium: 5 vowels"}], "hints": ["for c in word { … } goes through each letter.", "contains(\"aeiouy\", c) tells whether the letter c is a vowel."], "win": "Enyonam claps with all eight arms. That's a lot of applause."}},
		{"id": "zombie", "emoji": "🧟", "color": "#6a994e", "fr": {"who": "Kpatcha le zombie", "title": "Le régime de Kpatcha", "story": "Cerveaux… cerveaux… Pardon. Je suis Kpatcha. Mon médecin veut que je note chaque repas. Écris la méthode manger : elle ajoute 1 à mon compteur, et c'est tout (promis).", "goal": "Écris la méthode manger, qui modifie le zombie (ref mut) en ajoutant 1 à cerveaux.", "starter": "struct Zombie { nom string, cerveaux int }\n// écris ici : func (z ref mut Zombie) manger() { … }\nvar kpatcha = Zombie{nom: \"Kpatcha\", cerveaux: 0};\nkpatcha.manger();\nkpatcha.manger();\nkpatcha.manger();\nprint(kpatcha.nom, \"a mangé\", kpatcha.cerveaux, \"cerveaux\");\n", "runs": [{"out": "Kpatcha a mangé 3 cerveaux"}], "must": [["ref\\s+mut", "Pour modifier Kpatcha, la méthode doit l'emprunter en écriture : ref mut."]], "hints": ["Une méthode s'écrit func (z ref mut Zombie) manger() { … }.", "Dans la méthode : z.cerveaux += 1;"], "win": "Kpatcha note tout dans son carnet. Enfin, il essaie : il a mangé le crayon."}, "en": {"who": "Kpatcha the zombie", "title": "Kpatcha's diet", "story": "Brains… brains… Sorry. I'm Kpatcha. My doctor wants me to log every meal. Write the eat method: it adds 1 to my counter, and that's it (promise).", "goal": "Write the eat method, which changes the zombie (ref mut) by adding 1 to brains.", "starter": "struct Zombie { name string, brains int }\n// write here: func (z ref mut Zombie) eat() { … }\nvar kpatcha = Zombie{name: \"Kpatcha\", brains: 0};\nkpatcha.eat();\nkpatcha.eat();\nkpatcha.eat();\nprint(kpatcha.name, \"ate\", kpatcha.brains, \"brains\");\n", "runs": [{"out": "Kpatcha ate 3 brains"}], "must": [["ref\\s+mut", "To change Kpatcha, the method must borrow him for writing: ref mut."]], "hints": ["A method is written func (z ref mut Zombie) eat() { … }.", "Inside the method: z.brains += 1;"], "win": "Kpatcha writes everything in his notebook. Well, he tries: he ate the pencil."}},
		{"id": "meteo", "emoji": "🌦️", "color": "#4cc9f0", "fr": {"who": "Miss Météo Sena", "title": "Le bulletin", "story": "Bonsoir ! Demain : du soleil, de la pluie, de la neige… Mon prompteur est en panne. Utilise un match sur l'enum Temps pour écrire mon bulletin.", "goal": "Complète bulletin avec un match : Soleil → « grand soleil », Pluie(mm) → « pluie : <mm> mm », Neige → « sortez les luges ».", "starter": "enum Temps { Soleil, Pluie(mm int), Neige }\nfunc bulletin(t Temps) string {\n    return \"?\";   // utilise match\n}\nfor t in [Soleil, Pluie(12), Neige, Pluie(3)] {\n    print(bulletin(t));\n}\n", "runs": [{"out": "grand soleil\npluie : 12 mm\nsortez les luges\npluie : 3 mm"}], "must": [["\\bmatch\\b", "Miss Météo Sena veut un match, une branche par temps."]], "hints": ["match t { Soleil => return \"…\", Pluie(mm) => return …, Neige => return \"…\", }", "Pour la pluie : return f\"pluie : {mm} mm\"."], "win": "Bulletin parfait. Miss Météo Sena t'offre un parapluie (au cas où)."}, "en": {"who": "Miss Weather Sena", "title": "The forecast", "story": "Good evening! Tomorrow: sun, rain, snow… My teleprompter is broken. Use a match on the Weather enum to write my forecast.", "goal": "Complete forecast with a match: Sun → \"bright sunshine\", Rain(mm) → \"rain: <mm> mm\", Snow → \"get the sledges out\".", "starter": "enum Weather { Sun, Rain(mm int), Snow }\nfunc forecast(w Weather) string {\n    return \"?\";   // use match\n}\nfor w in [Sun, Rain(12), Snow, Rain(3)] {\n    print(forecast(w));\n}\n", "runs": [{"out": "bright sunshine\nrain: 12 mm\nget the sledges out\nrain: 3 mm"}], "must": [["\\bmatch\\b", "Miss Weather Sena wants a match, one arm per weather."]], "hints": ["match w { Sun => return \"…\", Rain(mm) => return …, Snow => return \"…\", }", "For rain: return f\"rain: {mm} mm\"."], "win": "Perfect forecast. Miss Weather Sena gives you an umbrella (just in case)."}},
		{"id": "champignon", "emoji": "🍄", "color": "#bc4749", "fr": {"who": "Essowè l'épicier", "title": "Le rayon vide", "story": "Bienvenue dans ma petite épicerie de la forêt ! Quand un client demande un produit, je regarde mon stock. S'il n'y en a pas, je dis « rupture » au lieu de m'évanouir.", "goal": "Avec lookup (qui renvoie Some(n) ou None), affiche le stock ou « rupture ».", "starter": "var stock map[string, int] = map();\nstock[\"myrtilles\"] = 12;\nstock[\"noisettes\"] = 40;\nfor produit in [\"myrtilles\", \"truffes\", \"noisettes\"] {\n    // match lookup(stock, produit) { Some(n) => …, None => … }\n}\n", "runs": [{"out": "myrtilles : 12\ntruffes : rupture\nnoisettes : 40"}], "must": [["lookup\\(", "Essowè veut que tu utilises lookup(stock, produit)."]], "hints": ["lookup(m, k) renvoie Some(valeur) si la clé existe, sinon None.", "match lookup(stock, produit) { Some(n) => print(produit, \":\", n), None => print(produit, \": rupture\"), }"], "win": "Essowè te met une truffe de côté pour la prochaine fois."}, "en": {"who": "Essowè the grocer", "title": "The empty shelf", "story": "Welcome to my little forest grocery! When a customer asks for something, I check my stock. If there's none, I say \"out of stock\" instead of fainting.", "goal": "With lookup (which returns Some(n) or None), print the stock or \"out of stock\".", "starter": "var stock map[string, int] = map();\nstock[\"blueberries\"] = 12;\nstock[\"hazelnuts\"] = 40;\nfor item in [\"blueberries\", \"truffles\", \"hazelnuts\"] {\n    // match lookup(stock, item) { Some(n) => …, None => … }\n}\n", "runs": [{"out": "blueberries: 12\ntruffles: out of stock\nhazelnuts: 40"}], "must": [["lookup\\(", "Essowè wants you to use lookup(stock, item)."]], "hints": ["lookup(m, k) returns Some(value) if the key exists, otherwise None.", "match lookup(stock, item) { Some(n) => print(item + \":\", n), None => print(item + \": out of stock\"), }"], "win": "Essowè sets a truffle aside for you next time."}},
		{"id": "genie", "emoji": "🧞", "color": "#3a86ff", "fr": {"who": "Dodji le génie", "title": "Le vœu chiffré", "story": "Tu as frotté ma lampe ! Donne-moi un nombre et je le double. Mais si tu me donnes n'importe quoi, je ne m'énerve pas : je le signale poliment. parse_int renvoie Ok(n) ou Err(message).", "goal": "Lis une ligne ; si c'est un nombre, affiche « Vœu exaucé : <double> », sinon « Ce n'est pas un nombre ».", "starter": "var ligne = input();\n// match parse_int(ligne) { Ok(n) => …, Err(e) => … }\nprint(ligne);\n", "runs": [{"stdin": "21\n", "out": "Vœu exaucé : 42"}, {"stdin": "trois\n", "out": "Ce n'est pas un nombre"}, {"stdin": "-50\n", "out": "Vœu exaucé : -100"}], "must": [["parse_int\\(", "Le génie lit les nombres avec parse_int(ligne)."]], "hints": ["parse_int(s) renvoie Ok(n) si s est un nombre, Err(message) sinon.", "match parse_int(ligne) { Ok(n) => print(\"Vœu exaucé :\", n * 2), Err(e) => print(\"Ce n'est pas un nombre\"), }"], "win": "Pouf ! Le génie retourne dans sa lampe. Il te reste deux vœux."}, "en": {"who": "Dodji the genie", "title": "The numbered wish", "story": "You rubbed my lamp! Give me a number and I'll double it. But if you give me nonsense, I won't get angry: I'll point it out politely. parse_int returns Ok(n) or Err(message).", "goal": "Read a line; if it's a number, print \"Wish granted: <double>\", otherwise \"That's not a number\".", "starter": "var line = input();\n// match parse_int(line) { Ok(n) => …, Err(e) => … }\nprint(line);\n", "runs": [{"stdin": "21\n", "out": "Wish granted: 42"}, {"stdin": "three\n", "out": "That's not a number"}, {"stdin": "-50\n", "out": "Wish granted: -100"}], "must": [["parse_int\\(", "The genie reads numbers with parse_int(line)."]], "hints": ["parse_int(s) returns Ok(n) if s is a number, Err(message) otherwise.", "match parse_int(line) { Ok(n) => print(\"Wish granted:\", n * 2), Err(e) => print(\"That's not a number\"), }"], "win": "Poof! The genie goes back into his lamp. You have two wishes left."}},
		{"id": "tortue", "emoji": "🐢", "color": "#2a9d8f", "fr": {"who": "Yawa la tortue", "title": "La liste des inscrits", "story": "Je suis Yawa, organisatrice de la course. Les inscrits sont arrivés dans le désordre (sauf moi, je n'arrive jamais). Range-les par ordre alphabétique, séparés par des virgules.", "goal": "Trie les noms et affiche-les sur une ligne, séparés par « , ».", "starter": "var coureurs = [\"Lièvre\", \"Escargot\", \"Guépard\", \"Autruche\"];\nprint(coureurs);\n", "runs": [{"out": "Autruche, Escargot, Guépard, Lièvre"}], "must": [["sort\\(", "Yawa connaît sort() : pas besoin de courir."]], "hints": ["sort(t) renvoie le tableau trié.", "print(join(sort(coureurs), \", \"));"], "win": "La course peut commencer. Yawa partira demain matin, pour être sûre."}, "en": {"who": "Yawa the tortoise", "title": "The entry list", "story": "I'm Yawa, the race organiser. The runners signed up in a mess (except me, I never arrive). Sort them alphabetically, separated by commas.", "goal": "Sort the names and print them on one line, separated by \", \".", "starter": "var runners = [\"Hare\", \"Snail\", \"Cheetah\", \"Ostrich\"];\nprint(runners);\n", "runs": [{"out": "Cheetah, Hare, Ostrich, Snail"}], "must": [["sort\\(", "Yawa knows sort(): no need to run."]], "hints": ["sort(t) returns the sorted array.", "print(join(sort(runners), \", \"));"], "win": "The race can begin. Yawa will set off tomorrow morning, to be safe."}},
		{"id": "licorne", "emoji": "🦄", "color": "#ff70a6", "fr": {"who": "Elikem la licorne", "title": "Le compteur magique", "story": "Chaque fois que je fais un vœu, un compteur magique doit augmenter. Fabrique-moi une fonction qui renvoie… une fonction ! Elle se souvient de son compte entre deux appels.", "goal": "Complète fabrique_compteur : elle renvoie une closure qui ajoute 1 et renvoie le compte.", "starter": "func fabrique_compteur() {\n    var n = 0;\n    // renvoie une fonction qui ajoute 1 à n et renvoie n\n}\nvar voeu = fabrique_compteur();\nprint(\"Vœu n°\", voeu());\nprint(\"Vœu n°\", voeu());\nprint(\"Vœu n°\", voeu());\n", "runs": [{"out": "Vœu n° 1\nVœu n° 2\nVœu n° 3"}], "must": [["func\\s*\\(", "Il faut renvoyer une fonction anonyme : return func() int { … };"]], "hints": ["Une fonction anonyme s'écrit func() int { … }.", "return func() int { n += 1; return n; };"], "win": "Une pluie de paillettes ! Tu en retrouveras partout pendant des semaines."}, "en": {"who": "Elikem the unicorn", "title": "The magic counter", "story": "Every time I make a wish, a magic counter must go up. Build me a function that returns… a function! It remembers its count between calls.", "goal": "Complete make_counter: it returns a closure that adds 1 and returns the count.", "starter": "func make_counter() {\n    var n = 0;\n    // return a function that adds 1 to n and returns n\n}\nvar wish = make_counter();\nprint(\"Wish #\", wish());\nprint(\"Wish #\", wish());\nprint(\"Wish #\", wish());\n", "runs": [{"out": "Wish # 1\nWish # 2\nWish # 3"}], "must": [["func\\s*\\(", "You must return an anonymous function: return func() int { … };"]], "hints": ["An anonymous function is written func() int { … }.", "return func() int { n += 1; return n; };"], "win": "A shower of glitter! You'll find it everywhere for weeks."}},
		{"id": "alien", "emoji": "👽", "color": "#80ed99", "fr": {"who": "Selom l'extraterrestre", "title": "Analyse du langage terrien", "story": "Selom ! J'étudie votre langue. Donne-moi une phrase : je veux savoir combien elle a de mots, et quel est le plus long (en cas d'égalité, le premier).", "goal": "Lis une phrase, affiche son nombre de mots puis son mot le plus long.", "starter": "var phrase = input();\nvar mots = [];   // découpe la phrase avec split\nprint(\"mots :\", len(mots));\nprint(\"plus long :\", \"?\");\n", "runs": [{"stdin": "les humains mangent des tartines\n", "out": "mots : 5\nplus long : tartines"}, {"stdin": "selom est content\n", "out": "mots : 3\nplus long : content"}], "must": [["split\\(", "Selom découpe les phrases avec split(phrase, \" \")."]], "hints": ["split(phrase, \" \") renvoie le tableau des mots.", "Parcours les mots et garde celui dont len(m) est le plus grand (strictement)."], "win": "Selom transmet ton rapport à la planète mère. Ils te trouvent « selomissime »."}, "en": {"who": "Selom the alien", "title": "Analysing Earth language", "story": "Selom! I'm studying your language. Give me a sentence: I want to know how many words it has, and which is the longest (if tied, the first one).", "goal": "Read a sentence, print its number of words then its longest word.", "starter": "var sentence = input();\nvar words = [];   // split the sentence with split\nprint(\"words:\", len(words));\nprint(\"longest:\", \"?\");\n", "runs": [{"stdin": "humans eat buttered toast daily\n", "out": "words: 5\nlongest: buttered"}, {"stdin": "selom is happy\n", "out": "words: 3\nlongest: selom"}], "must": [["split\\(", "Selom splits sentences with split(sentence, \" \")."]], "hints": ["split(sentence, \" \") returns the array of words.", "Go through the words and keep the one whose len(w) is the largest (strictly)."], "win": "Selom sends your report to the mothership. They find you \"selomissimo\"."}},
		{"id": "ecureuil", "emoji": "🐿️", "color": "#bb9457", "fr": {"who": "Pyabalo l'écureuil", "title": "Le partage", "story": "J'ai 30 noisettes à partager entre mes amis. Mais certains jours, je n'ai aucun ami (snif). Diviser par zéro fait planter le programme : attrape l'erreur avec try / catch.", "goal": "Pour chaque nombre d'amis, affiche la part de chacun, ou « personne avec qui partager » si l'erreur est levée.", "starter": "var noisettes = 30;\nfor amis in [3, 0, 5] {\n    print(\"chacun reçoit\", noisettes / amis);   // protège ce calcul\n}\n", "runs": [{"out": "chacun reçoit 10\npersonne avec qui partager\nchacun reçoit 6"}], "must": [["\\btry\\b", "Pyabalo veut un try { … } catch e { … } autour du partage."]], "mustNot": [["amis\\s*==\\s*0|0\\s*==\\s*amis", "Pas de if : Pyabalo veut voir try / catch en action."]], "hints": ["try { … } catch e { … } : si le bloc try lève une erreur, le bloc catch s'exécute.", "try { print(\"chacun reçoit\", noisettes / amis); } catch e { print(\"personne avec qui partager\"); }"], "win": "Pyabalo garde les noisettes du jour sans ami pour l'hiver. Malin."}, "en": {"who": "Pyabalo the squirrel", "title": "Sharing", "story": "I have 30 nuts to share among my friends. But some days I have no friends at all (sniff). Dividing by zero crashes the program: catch the error with try / catch.", "goal": "For each number of friends, print each one's share, or \"nobody to share with\" if the error is raised.", "starter": "var nuts = 30;\nfor friends in [3, 0, 5] {\n    print(\"each gets\", nuts / friends);   // protect this computation\n}\n", "runs": [{"out": "each gets 10\nnobody to share with\neach gets 6"}], "must": [["\\btry\\b", "Pyabalo wants a try { … } catch e { … } around the sharing."]], "mustNot": [["friends\\s*==\\s*0|0\\s*==\\s*friends", "No if: Pyabalo wants to see try / catch in action."]], "hints": ["try { … } catch e { … }: if the try block raises an error, the catch block runs.", "try { print(\"each gets\", nuts / friends); } catch e { print(\"nobody to share with\"); }"], "win": "Pyabalo keeps the nuts from friendless days for winter. Clever."}},
		{"id": "patissier", "emoji": "🧁", "color": "#ffafcc", "fr": {"who": "Chef Delali", "title": "La pièce montée", "story": "Pour le mariage, je monte une pyramide de choux : 1 chou en haut, puis 2, 3, 4 et 5 à la base. Dessine-la avec des étoiles, centrée avec des espaces.", "goal": "Affiche une pyramide de 5 étages : l'étage i a (5 - i) espaces puis i étoiles séparées par des espaces.", "starter": "for i in range(1, 6) {\n    print(\"*\");   // espaces puis étoiles\n}\n", "runs": [{"out": "    * \n   * * \n  * * * \n * * * * \n* * * * * "}], "must": [["\\bfor\\b", "Le chef monte sa pyramide étage par étage, avec une boucle for."]], "hints": ["repeat(\" \", 5 - i) donne les espaces de l'étage i.", "repeat(\"* \", i) donne les étoiles (un espace en fin de ligne ne compte pas)."], "win": "Magnifique ! Les mariés ont pleuré. Le chef aussi, mais c'était les oignons."}, "en": {"who": "Chef Delali", "title": "The tiered cake", "story": "For the wedding I'm stacking a pyramid of cream puffs: 1 puff on top, then 2, 3, 4 and 5 at the base. Draw it with stars, centred with spaces.", "goal": "Print a 5-level pyramid: level i has (5 - i) spaces then i stars separated by spaces.", "starter": "for i in range(1, 6) {\n    print(\"*\");   // spaces then stars\n}\n", "runs": [{"out": "    * \n   * * \n  * * * \n * * * * \n* * * * * "}], "must": [["\\bfor\\b", "The chef builds his pyramid level by level, with a for loop."]], "hints": ["repeat(\" \", 5 - i) gives the spaces for level i.", "repeat(\"* \", i) gives the stars (a trailing space doesn't count)."], "win": "Gorgeous! The couple cried. So did the chef, but that was the onions."}},
		{"id": "ours", "emoji": "🐻", "color": "#7f5539", "fr": {"who": "Yaovi l'ours", "title": "Les pots de miel", "story": "L'hiver approche. Mes pots de miel sont rangés dans une map typée map[string, int] (parfum → nombre de pots). Combien en ai-je en tout, et quel parfum domine ?", "goal": "Affiche le total des pots, puis le parfum qui en a le plus.", "starter": "var miel map[string, int] = map();\nmiel[\"acacia\"] = 4;\nmiel[\"lavande\"] = 9;\nmiel[\"châtaignier\"] = 2;\nmiel[\"tilleul\"] = 6;\nvar total = 0;\nvar prefere = \"\";\n// parcours keys(miel)\nprint(\"total :\", total, \"pots\");\nprint(\"préféré :\", prefere);\n", "runs": [{"out": "total : 21 pots\npréféré : lavande"}], "must": [["keys\\(", "Parcours les parfums avec keys(miel)."]], "mustNot": [["\\b21\\b", "Yaovi veut un vrai calcul, pas un nombre recopié !"]], "hints": ["for p in keys(miel) { … } : miel[p] donne le nombre de pots du parfum p.", "Garde le parfum dont miel[p] est le plus grand, comme pour un record."], "win": "Yaovi peut hiberner tranquille. Il ronfle déjà."}, "en": {"who": "Yaovi the bear", "title": "Honey jars", "story": "Winter is coming. My honey jars are stored in a typed map map[string, int] (flavour → number of jars). How many do I have in total, and which flavour leads?", "goal": "Print the total number of jars, then the flavour with the most.", "starter": "var honey map[string, int] = map();\nhoney[\"acacia\"] = 4;\nhoney[\"lavender\"] = 9;\nhoney[\"chestnut\"] = 2;\nhoney[\"linden\"] = 6;\nvar total = 0;\nvar favourite = \"\";\n// go through keys(honey)\nprint(\"total:\", total, \"jars\");\nprint(\"favourite:\", favourite);\n", "runs": [{"out": "total: 21 jars\nfavourite: lavender"}], "must": [["keys\\(", "Go through the flavours with keys(honey)."]], "mustNot": [["\\b21\\b", "Yaovi wants a real computation, not a copied number!"]], "hints": ["for f in keys(honey) { … }: honey[f] gives the number of jars of flavour f.", "Keep the flavour whose honey[f] is the largest, like a record."], "win": "Yaovi can hibernate in peace. He's already snoring."}},
		{"id": "grenouille", "emoji": "🐸", "color": "#55a630", "fr": {"who": "Ayélé la grenouille", "title": "Les nénuphars premiers", "story": "Je ne saute que sur les nénuphars dont le numéro est un nombre premier (divisible seulement par 1 et par lui-même). Superstition de grenouille. Lesquels entre 2 et 30 ?", "goal": "Écris premier(n) et affiche, sur une ligne, les nombres premiers de 2 à 30.", "starter": "func premier(n int) bool {\n    return false;   // à écrire\n}\nvar sauts = [];\nfor n in range(2, 31) {\n    if premier(n) { sauts = push(sauts, str(n)); }\n}\nprint(join(sauts, \" \"));\n", "runs": [{"out": "2 3 5 7 11 13 17 19 23 29"}], "mustNot": [["\\b23\\b", "Ayélé veut que tu calcules, pas que tu recopies la liste !"]], "hints": ["n est premier si aucun d de 2 à n - 1 ne divise n (n % d == 0).", "for d in range(2, n) { if n % d == 0 { return false; } } return true;"], "win": "Plouf, plouf, plouf… Ayélé a fait le parcours sans se mouiller les pattes. Enfin, presque."}, "en": {"who": "Ayélé the frog", "title": "Prime lily pads", "story": "I only jump on lily pads whose number is a prime (divisible only by 1 and itself). Frog superstition. Which ones between 2 and 30?", "goal": "Write prime(n) and print, on one line, the primes from 2 to 30.", "starter": "func prime(n int) bool {\n    return false;   // to write\n}\nvar jumps = [];\nfor n in range(2, 31) {\n    if prime(n) { jumps = push(jumps, str(n)); }\n}\nprint(join(jumps, \" \"));\n", "runs": [{"out": "2 3 5 7 11 13 17 19 23 29"}], "mustNot": [["\\b23\\b", "Ayélé wants you to compute, not to copy the list!"]], "hints": ["n is prime if no d from 2 to n - 1 divides n (n % d == 0).", "for d in range(2, n) { if n % d == 0 { return false; } } return true;"], "win": "Splash, splash, splash… Ayélé did the whole course without wet feet. Well, almost."}},
		{"id": "araignee", "emoji": "🕷️", "color": "#3d405b", "fr": {"who": "Amivi l'araignée", "title": "Huit pattes, quatre toiles", "story": "Je tisse quatre toiles en même temps (une par paire de pattes). Lance une tâche par toile avec spawn : chacune envoie son nombre de fils (taille × taille) dans le canal. Je fais l'addition.", "goal": "Lance 4 tâches avec spawn, chacune envoie t * t dans le canal ; additionne les 4 réponses.", "starter": "var tailles = [3, 5, 2, 4];\nvar fils = channel(4);\n// pour chaque taille : spawn(func(t int) { send(fils, t * t); }, taille);\nvar total = 0;\n// reçois 4 réponses avec recv(fils)\nprint(\"fils tissés :\", total);\n", "runs": [{"out": "fils tissés : 54"}], "must": [["spawn\\(", "Amivi travaille en parallèle : utilise spawn."], ["recv\\(", "Les réponses arrivent par le canal : recv(fils)."]], "mustNot": [["\\b54\\b", "Amivi veut la somme calculée par les tâches !"]], "hints": ["for t in tailles { spawn(func(t int) { send(fils, t * t); }, t); }", "for i in range(4) { total += recv(fils); }"], "win": "Quatre toiles parfaites. Une mouche passe, admire, et repart très vite."}, "en": {"who": "Amivi the spider", "title": "Eight legs, four webs", "story": "I weave four webs at once (one per pair of legs). Start one task per web with spawn: each one sends its number of threads (size × size) into the channel. I'll add them up.", "goal": "Start 4 tasks with spawn, each sends s * s into the channel; add up the 4 answers.", "starter": "var sizes = [3, 5, 2, 4];\nvar threads = channel(4);\n// for each size: spawn(func(s int) { send(threads, s * s); }, size);\nvar total = 0;\n// receive 4 answers with recv(threads)\nprint(\"threads woven:\", total);\n", "runs": [{"out": "threads woven: 54"}], "must": [["spawn\\(", "Amivi works in parallel: use spawn."], ["recv\\(", "The answers come through the channel: recv(threads)."]], "mustNot": [["\\b54\\b", "Amivi wants the sum computed by the tasks!"]], "hints": ["for s in sizes { spawn(func(s int) { send(threads, s * s); }, s); }", "for i in range(4) { total += recv(threads); }"], "win": "Four perfect webs. A fly passes by, admires them, and leaves very quickly."}},
		{"id": "fantome", "emoji": "👻", "color": "#adb5bd", "fr": {"who": "Kodjovi le fantôme", "title": "Le langage des fantômes", "story": "Les fantômes ne parlent qu'en binaire : « bou » pour 1, « silence » pour 0. Donne-moi un nombre, je veux son écriture binaire. Sans fonction toute faite, c'est plus effrayant.", "goal": "Lis un entier positif et affiche son écriture en binaire (ex. : 5 → 101).", "starter": "var n = int(input());\nvar binaire = \"\";\n// tant que n > 0 : ajoute n % 2 devant, puis divise n par 2\nprint(binaire);\n", "runs": [{"stdin": "5\n", "out": "101"}, {"stdin": "10\n", "out": "1010"}, {"stdin": "255\n", "out": "11111111"}], "must": [["%", "Kodjovi calcule avec le reste de la division : n % 2."]], "hints": ["Le dernier chiffre binaire de n est n % 2 ; ensuite, n = n / 2.", "while n > 0 { binaire = str(n % 2) + binaire; n = n / 2; }"], "win": "BOU BOU SILENCE BOU ! (Traduction fantôme : « bravo ».)"}, "en": {"who": "Kodjovi the ghost", "title": "Ghost language", "story": "Ghosts only speak binary: \"boo\" for 1, \"silence\" for 0. Give me a number, I want it written in binary. No ready-made function, it's scarier that way.", "goal": "Read a positive integer and print it in binary (e.g. 5 → 101).", "starter": "var n = int(input());\nvar binary = \"\";\n// while n > 0: put n % 2 in front, then divide n by 2\nprint(binary);\n", "runs": [{"stdin": "5\n", "out": "101"}, {"stdin": "10\n", "out": "1010"}, {"stdin": "255\n", "out": "11111111"}], "must": [["%", "Kodjovi computes with the remainder: n % 2."]], "hints": ["The last binary digit of n is n % 2; then, n = n / 2.", "while n > 0 { binary = str(n % 2) + binary; n = n / 2; }"], "win": "BOO BOO SILENCE BOO! (Ghost for \"well done\".)"}},
		{
			id: "trex", emoji: "🦖", color: "#2d6a4f",
			fr: {
				who: "Yao le T-Rex", title: "L'escalier (boss final)",
				story: "RAAAH ! Avec mes petits bras, je monte les marches une par une ou deux par deux. De combien de façons puis-je monter un escalier de 10 marches ? Je veux une fonction, pas une réponse trouvée sur Internet.",
				goal: "Écris facons(n) : le nombre de façons de monter n marches.",
				starter: "func facons(n int) int {\n    // 1 marche : 1 façon ; 2 marches : 2 façons\n    return 0;\n}\nprint(\"Yao peut monter 10 marches de\", facons(10), \"façons\");\n",
				runs: [{ out: "Yao peut monter 10 marches de 89 façons" }],
				mustNot: [["\\b89\\b", "Yao a de petits bras, mais il voit très bien que tu as recopié la réponse."]],
				hints: ["Pour arriver à la marche n, le dernier pas fait 1 ou 2 marches.", "if n <= 2 { return n; } return facons(n - 1) + facons(n - 2);"],
				win: "RAAAAAH ! (C'est un rugissement de fierté.) Tu as relevé les 30 défis !",
			},
			en: {
				who: "Yao the T-Rex", title: "The staircase (final boss)",
				story: "RAAAH! With my tiny arms I climb stairs one or two steps at a time. In how many ways can I climb a 10-step staircase? I want a function, not an answer found online.",
				goal: "Write ways(n): the number of ways to climb n steps.",
				starter: "func ways(n int) int {\n    // 1 step: 1 way; 2 steps: 2 ways\n    return 0;\n}\nprint(\"Yao can climb 10 steps in\", ways(10), \"ways\");\n",
				runs: [{ out: "Yao can climb 10 steps in 89 ways" }],
				mustNot: [["\\b89\\b", "Yao has tiny arms, but he can clearly see you copied the answer."]],
				hints: ["To reach step n, the last move is 1 or 2 steps.", "if n <= 2 { return n; } return ways(n - 1) + ways(n - 2);"],
				win: "RAAAAAH! (That's a proud roar.) You beat all 30 challenges!",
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
