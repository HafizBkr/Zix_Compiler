// Commande zix-site : assemble le site public de Zix (accueil, playground,
// documentation, scripts d'installation) dans un dossier prêt à publier
// (GitHub Pages ou tout hébergement statique). Appelée par `make site`, qui
// construit avant zix.wasm et les binaires (dist/).
//
//	go run ./cmd/zix-site -out public -url https://exemple.org/zix \
//	    -feedback https://exemple.org/retours -repo https://exemple.org/code -version 2.1.0 -wasm build/zix.wasm -dist dist
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Exemples proposés dans le playground (fichier, titre, fichiers importés).
var examples = []struct {
	file, title, titleEn string
	extra                []string
}{
	{"emprunts.zix", "Propriété et emprunts", "Ownership and borrows", nil},
	{"structs.zix", "Structures", "Structs", nil},
	{"methods.zix", "Méthodes", "Methods", nil},
	{"interfaces.zix", "Interfaces", "Interfaces", []string{"formes.zix"}},
	{"tableaux_types.zix", "Tableaux typés", "Typed arrays", nil},
	{"enums.zix", "Enums à données et match", "Enums with data and match", nil},
	{"option_result.zix", "Option et Result", "Option and Result", nil},
	{"chaines.zix", "Chaînes formatées f\"…\"", "Formatted strings f\"…\"", nil},
	{"maps_typees.zix", "Maps typées", "Typed maps", nil},
	{"generiques.zix", "Structs génériques (Pile[T])", "Generic structs (Stack[T])", nil},
	{"emprunts_elements.zix", "Emprunter un élément (ref t[i])", "Borrowing an element (ref t[i])", nil},
	{"affectations.zix", "Affectations composées (+=, ++)", "Compound assignments (+=, ++)", nil},
	{"features.zix", "Énumérations, maps, logique", "Enums, maps, logic", nil},
	{"loops.zix", "Boucles", "Loops", nil},
	{"concurrence.zix", "Concurrence : tâches et canaux", "Concurrency: tasks and channels", nil},
	{"parallele.zix", "Parallélisme (parallel_map)", "Parallelism (parallel_map)", nil},
	{"boucles_natives.zix", "Boucles numériques", "Numeric loops", nil},
	{"copies.zix", "Moins de copies", "Fewer copies", nil},
	{"mini_lexer.zix", "Un lexer écrit en Zix", "A lexer written in Zix", nil},
	{"showcase.zix", "Vitrine", "Showcase", nil},
}

func main() {
	out := flag.String("out", "public", "dossier de sortie")
	url := flag.String("url", "", "adresse publique du site (scripts d'installation)")
	feedback := flag.String("feedback", "", "adresse où les testeurs donnent leur retour")
	repo := flag.String("repo", "", "adresse du dépôt du code source")
	version := flag.String("version", "dev", "version affichée")
	wasm := flag.String("wasm", "", "zix.wasm construit (GOOS=js GOARCH=wasm)")
	dist := flag.String("dist", "dist", "dossier des binaires (make dist)")
	goat := flag.String("goatcounter", "", "code GoatCounter (statistiques de visite, sans cookie) ; vide : aucune")
	flag.Parse()
	if *url == "" || *feedback == "" || *repo == "" || *wasm == "" {
		fail(fmt.Errorf("-url, -feedback, -repo et -wasm sont obligatoires"))
	}
	*url = strings.TrimSuffix(*url, "/")
	analytics := ""
	if *goat != "" {
		if !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(*goat) {
			fail(fmt.Errorf("-goatcounter : code invalide %q", *goat))
		}
		analytics = `<script data-goatcounter="https://` + *goat + `.goatcounter.com/count" async src="https://gc.zgo.at/count.js"></script>`
	}
	// Les .css et .js du site sont demandés avec ?v=<build> : un navigateur ne
	// garde pas l'ancienne version en cache après une mise à jour du site.
	assetV := strconv.FormatInt(time.Now().Unix(), 36)
	assetRef := regexp.MustCompile(`((?:href|src)="(?:\.\./|\./)?[\w./-]+\.(?:css|js))"`)
	subst := strings.NewReplacer("@SITE_URL@", *url, "@FEEDBACK_URL@", *feedback, "@REPO_URL@", *repo, "@VERSION@", *version, "@ANALYTICS@", analytics)

	// Vide le dossier de sortie, sauf .git (dépôt de publication, voir make deploy).
	if entries, err := os.ReadDir(*out); err == nil {
		for _, e := range entries {
			if e.Name() != ".git" {
				check(os.RemoveAll(filepath.Join(*out, e.Name())))
			}
		}
	}
	// Fichiers statiques du site (avec les adresses et la version).
	check(filepath.WalkDir("site", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, "test.js") {
			return err
		}
		rel, _ := filepath.Rel("site", p)
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if ext := filepath.Ext(p); ext == ".html" || ext == ".sh" || ext == ".ps1" || ext == ".js" || ext == ".md" {
			data = []byte(subst.Replace(string(data)))
		}
		if filepath.Ext(p) == ".html" {
			data = assetRef.ReplaceAll(data, []byte(`$1?v=`+assetV+`"`))
		}
		return write(filepath.Join(*out, rel), data, d.Name() == "install.sh")
	}))
	// Documentation (Markdown, rendue dans le navigateur).
	for _, d := range []string{"docs/LANGUAGE.md", "docs/LANGUAGE.en.md", "TESTER.md", "TESTER.en.md", "RELEASE_NOTES.md", "RELEASE_NOTES.en.md"} {
		data, err := os.ReadFile(d)
		check(err)
		check(write(filepath.Join(*out, "docs", filepath.Base(d)), []byte(subst.Replace(string(data))), false))
	}
	// Fenêtre « Nouveautés » (site/news.js) : la dernière entrée des notes de
	// version, en français et en anglais (RELEASE_NOTES.en.md).
	notes, err := os.ReadFile("RELEASE_NOTES.md")
	check(err)
	notesEn, err := os.ReadFile("RELEASE_NOTES.en.md")
	check(err)
	title, body := latestNotes(string(notes))
	titleEn, bodyEn := latestNotes(string(notesEn))
	h := sha256.Sum256([]byte(title + "\n" + body))
	news, err := json.Marshal(map[string]string{"id": hex.EncodeToString(h[:6]), "title": title, "md": body, "title_en": titleEn, "md_en": bodyEn})
	check(err)
	check(write(filepath.Join(*out, "news-data.js"), []byte("// Généré par cmd/zix-site depuis RELEASE_NOTES.md.\nwindow.ZIX_NEWS = "+string(news)+";\n"), false))
	// Playground : moteur et exemples.
	data, err := os.ReadFile(*wasm)
	check(err)
	check(write(filepath.Join(*out, "play", "zix.wasm"), data, false))
	type ex struct {
		File    string            `json:"file"`
		Title   string            `json:"title"`
		TitleEn string            `json:"title_en"`
		Code    string            `json:"code"`
		Files   map[string]string `json:"files,omitempty"`
	}
	var list []ex
	for _, e := range examples {
		code, err := os.ReadFile(filepath.Join("examples", e.file))
		check(err)
		item := ex{File: e.file, Title: e.title, TitleEn: e.titleEn, Code: string(code)}
		for _, x := range e.extra {
			extra, err := os.ReadFile(filepath.Join("examples", x))
			check(err)
			if item.Files == nil {
				item.Files = map[string]string{}
			}
			item.Files["/play/"+x] = string(extra)
		}
		list = append(list, item)
	}
	js, err := json.Marshal(list)
	check(err)
	ver, _ := json.Marshal(*version)
	check(write(filepath.Join(*out, "play", "examples.js"),
		[]byte("// Généré par cmd/zix-site.\nwindow.ZIX_VERSION = "+string(ver)+";\nwindow.ZIX_EXAMPLES = "+string(js)+";\n"), false))
	// Binaires et empreintes.
	bins, _ := filepath.Glob(filepath.Join(*dist, "zix-*"))
	sort.Strings(bins)
	if len(bins) == 0 {
		fmt.Fprintln(os.Stderr, "zix-site: aucun binaire dans", *dist, "(lancer make dist) : téléchargements absents")
	}
	var sums strings.Builder
	for _, b := range bins {
		data, err := os.ReadFile(b)
		check(err)
		h := sha256.Sum256(data)
		fmt.Fprintf(&sums, "%s %s\n", hex.EncodeToString(h[:]), filepath.Base(b))
		check(write(filepath.Join(*out, "dl", filepath.Base(b)), data, true))
	}
	if len(bins) > 0 {
		check(write(filepath.Join(*out, "dl", "SHA256SUMS"), []byte(sums.String()), false))
		// Dernière version publiée, lue par `zix -version` et `zix -update`.
		rel, err := json.Marshal(map[string]string{"version": *version, "title": title, "title_en": titleEn})
		check(err)
		check(write(filepath.Join(*out, "dl", "version.json"), append(rel, '\n'), false))
	}
	// GitHub Pages : ne pas passer par Jekyll.
	check(write(filepath.Join(*out, ".nojekyll"), nil, false))
	fmt.Printf("site prêt dans %s/ (%d exemples, %d binaires) — adresse : %s\n", *out, len(list), len(bins), *url)
}

// latestNotes renvoie la dernière entrée des notes de version : la dernière
// section « ## », ou, si elle en a, sa dernière sous-section « ### » (les
// modifications les plus récentes d'une version en cours).
func latestNotes(md string) (title, body string) {
	lines := strings.Split(strings.ReplaceAll(md, "\r", ""), "\n")
	sec, sub := -1, -1
	for i, l := range lines {
		if strings.HasPrefix(l, "## ") {
			sec, sub = i, -1
		} else if strings.HasPrefix(l, "### ") && sec >= 0 {
			sub = i
		}
	}
	if sec < 0 {
		fail(fmt.Errorf("RELEASE_NOTES.md : aucune section « ## »"))
	}
	title = strings.TrimSpace(strings.TrimPrefix(lines[sec], "## "))
	start := sec + 1
	if sub >= 0 {
		title += " — " + strings.TrimSpace(strings.TrimPrefix(lines[sub], "### "))
		start = sub + 1
	}
	body = strings.TrimSpace(strings.Join(lines[start:], "\n"))
	body = strings.TrimSpace(strings.TrimSuffix(body, "---"))
	return title, body
}

func write(path string, data []byte, exe bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if exe {
		mode = 0o755
	}
	return os.WriteFile(path, data, mode)
}

func check(err error) {
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "zix-site:", err)
	os.Exit(1)
}
