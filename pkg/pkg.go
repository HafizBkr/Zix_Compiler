// Package pkg implémente un gestionnaire de paquets minimal pour Zix :
// `zix get <url> [nom]` clone un dépôt git dans <ZIX_PATH>/pkg/<nom> et
// l'enregistre dans zix.mod ; `import "nom";` charge <ZIX_PATH>/pkg/<nom>/main.zix.
package pkg

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ModFile est le nom du fichier manifeste du projet.
const ModFile = "zix.mod"

// Dep est une dépendance déclarée dans zix.mod.
type Dep struct {
	Name, URL string
}

// Root renvoie la racine Zix : $ZIX_PATH, sinon ~/.zix.
func Root() string {
	if p := os.Getenv("ZIX_PATH"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".zix"
	}
	return filepath.Join(home, ".zix")
}

// Dir renvoie le répertoire d'installation d'un paquet.
func Dir(name string) string { return filepath.Join(Root(), "pkg", name) }

// IsPackageImport : un import qui ne finit pas par .zix désigne un paquet.
func IsPackageImport(path string) bool { return !strings.HasSuffix(path, ".zix") }

// Resolve renvoie le fichier d'entrée (main.zix) d'un paquet installé.
func Resolve(name string) (string, error) {
	p := filepath.Join(Dir(name), "main.zix")
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("package %s not installed (run: zix get <url>)", name)
	}
	return p, nil
}

// NameFromURL : basename du dépôt sans .git ni / final.
func NameFromURL(url string) string {
	url = strings.TrimRight(url, "/")
	if i := strings.LastIndexAny(url, "/:"); i >= 0 {
		url = url[i+1:]
	}
	return strings.TrimSuffix(url, ".git")
}

// ParseMod lit des lignes `nom url` (lignes vides et # ou // ignorées).
func ParseMod(r io.Reader) ([]Dep, error) {
	var deps []Dep
	sc := bufio.NewScanner(r)
	ln := 0
	for sc.Scan() {
		ln++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 2 {
			return nil, fmt.Errorf("%s:%d: expected `name url`", ModFile, ln)
		}
		deps = append(deps, Dep{Name: f[0], URL: f[1]})
	}
	return deps, sc.Err()
}

// FormatMod produit le contenu de zix.mod.
func FormatMod(deps []Dep) string {
	var b strings.Builder
	for _, d := range deps {
		fmt.Fprintf(&b, "%s %s\n", d.Name, d.URL)
	}
	return b.String()
}

// ReadMod lit zix.mod dans dir (absent = liste vide).
func ReadMod(dir string) ([]Dep, error) {
	f, err := os.Open(filepath.Join(dir, ModFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseMod(f)
}

// AddDep ajoute ou met à jour une dépendance.
func AddDep(deps []Dep, d Dep) []Dep {
	for i := range deps {
		if deps[i].Name == d.Name {
			deps[i].URL = d.URL
			return deps
		}
	}
	return append(deps, d)
}

// Install clone url dans Dir(name) (ne fait rien s'il est déjà présent).
func Install(name, url string) error {
	dst := Dir(name)
	if _, err := os.Stat(dst); err == nil {
		fmt.Printf("%s: already installed in %s\n", name, dst)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	cmd := exec.Command("git", "clone", "--depth", "1", url, dst)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git clone %s: %v", url, err)
	}
	fmt.Printf("%s: installed in %s\n", name, dst)
	return nil
}

// Get implémente `zix get [url [nom]]` dans le répertoire courant.
func Get(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	deps, err := ReadMod(cwd)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		if len(deps) == 0 {
			return fmt.Errorf("no dependency listed in %s", ModFile)
		}
		for _, d := range deps {
			if err := Install(d.Name, d.URL); err != nil {
				return err
			}
		}
		return nil
	}
	if len(args) > 2 {
		return fmt.Errorf("usage: zix get <git-url> [name]")
	}
	url := args[0]
	name := NameFromURL(url)
	if len(args) == 2 {
		name = args[1]
	}
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid package name %q", name)
	}
	if err := Install(name, url); err != nil {
		return err
	}
	deps = AddDep(deps, Dep{Name: name, URL: url})
	return os.WriteFile(filepath.Join(cwd, ModFile), []byte(FormatMod(deps)), 0o644)
}
