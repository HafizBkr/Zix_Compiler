package main

// Mises à jour de zix : `zix -version` dit si une version plus récente est
// publiée, `zix -update` la télécharge (empreinte SHA-256 vérifiée) et
// remplace l'exécutable en place. Aucun accès réseau en dehors de ces deux
// commandes. Le site publie dl/version.json, dl/SHA256SUMS et les binaires
// (cmd/zix-site).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// SiteURL : site de téléchargement (make dist : -X main.SiteURL=...) ;
// ZIX_BASE le remplace, comme pour les scripts d'installation.
var SiteURL = "https://hafizbkr.github.io/zix"

// release : contenu de dl/version.json.
type release struct {
	Version string `json:"version"`
	Title   string `json:"title"`
	TitleEn string `json:"title_en"`
}

// fr : messages en français si la langue du système est le français.
func fr() bool {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return strings.HasPrefix(v, "fr")
		}
	}
	return false
}

func msg(f, e string) string {
	if fr() {
		return f
	}
	return e
}

func siteBase() string {
	if b := os.Getenv("ZIX_BASE"); b != "" {
		return strings.TrimRight(b, "/")
	}
	return strings.TrimRight(SiteURL, "/")
}

// fromSource : zix compilé depuis les sources (pas un binaire publié, qui
// porte son commit : 2.1.0-dev+abc1234).
func fromSource() bool { return !strings.Contains(Version, "+") }

func fetch(url string, timeout time.Duration) ([]byte, error) {
	c := &http.Client{Timeout: timeout}
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func latestRelease() (release, error) {
	var r release
	data, err := fetch(siteBase()+"/dl/version.json", 10*time.Second)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil || r.Version == "" {
		return r, fmt.Errorf("dl/version.json: %s", msg("contenu invalide", "invalid content"))
	}
	return r, nil
}

func (r release) title() string {
	if !fr() && r.TitleEn != "" {
		return r.TitleEn
	}
	return r.Title
}

func notesURL() string {
	if fr() {
		return siteBase() + "/docs/?doc=RELEASE_NOTES"
	}
	return siteBase() + "/docs/?doc=RELEASE_NOTES.en"
}

// reportLatest (zix -version) : dit sur stderr si une version plus récente
// est publiée. Silencieux si le site est injoignable. ZIX_NO_UPDATE_CHECK=1
// supprime la vérification (scripts d'installation).
func reportLatest() {
	if os.Getenv("ZIX_NO_UPDATE_CHECK") != "" || runtime.GOOS == "js" {
		return
	}
	r, err := latestRelease()
	if err != nil {
		return
	}
	switch {
	case r.Version == Version:
		fmt.Fprintln(os.Stderr, msg("À jour.", "Up to date."))
	case fromSource():
		fmt.Fprintf(os.Stderr, msg("Compilé depuis les sources ; dernière version publiée : %s\n",
			"Built from source; latest published version: %s\n"), r.Version)
	default:
		fmt.Fprintf(os.Stderr, msg("Nouvelle version disponible : %s\n", "New version available: %s\n"), r.Version)
		if t := r.title(); t != "" {
			fmt.Fprintf(os.Stderr, msg("  Nouveautés : %s\n", "  What's new: %s\n"), t)
		}
		fmt.Fprintln(os.Stderr, msg("  zix -update pour l'installer", "  zix -update to install it"))
	}
}

// selfUpdate (zix -update) : télécharge la dernière version et remplace
// l'exécutable en cours.
func selfUpdate() error {
	if runtime.GOOS == "js" {
		return fmt.Errorf("%s", msg("indisponible ici", "not available here"))
	}
	r, err := latestRelease()
	if err != nil {
		return fmt.Errorf(msg("site injoignable : %v", "cannot reach the site: %v"), err)
	}
	if r.Version == Version {
		fmt.Printf(msg("zix est à jour (%s).\n", "zix is up to date (%s).\n"), Version)
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	file := "zix-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	fmt.Printf(msg("Téléchargement de %s %s…\n", "Downloading %s %s…\n"), file, r.Version)
	sums, err := fetch(siteBase()+"/dl/SHA256SUMS", 30*time.Second)
	if err != nil {
		return err
	}
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == file {
			want = f[0]
		}
	}
	if want == "" {
		return fmt.Errorf(msg("aucun binaire publié pour %s/%s", "no published binary for %s/%s"), runtime.GOOS, runtime.GOARCH)
	}
	data, err := fetch(siteBase()+"/dl/"+file, 5*time.Minute)
	if err != nil {
		return err
	}
	if h := sha256.Sum256(data); hex.EncodeToString(h[:]) != want {
		return fmt.Errorf("%s", msg("empreinte SHA-256 incorrecte, mise à jour annulée", "wrong SHA-256 fingerprint, update cancelled"))
	}
	if err := replaceExe(exe, data); err != nil {
		return fmt.Errorf(msg("impossible de remplacer %s : %v\n  (droits insuffisants ? relancer le script d'installation)",
			"cannot replace %s: %v\n  (insufficient permissions? run the install script again)"), exe, err)
	}
	fmt.Printf(msg("zix mis à jour : %s → %s\n", "zix updated: %s → %s\n"), Version, r.Version)
	if t := r.title(); t != "" {
		fmt.Printf(msg("Nouveautés : %s\n", "What's new: %s\n"), t)
	}
	fmt.Printf("  %s\n", notesURL())
	return nil
}

// replaceExe écrit le nouveau binaire à côté de l'ancien puis le met à sa
// place (renommage atomique). Windows ne permet pas d'écraser un .exe en
// cours d'exécution, mais permet de le renommer : l'ancien devient zix.old.exe,
// supprimé à la mise à jour suivante.
func replaceExe(exe string, data []byte) error {
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".zix-update-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, 0o755)
	}
	if err != nil {
		os.Remove(name)
		return err
	}
	if runtime.GOOS == "windows" {
		old := strings.TrimSuffix(exe, ".exe") + ".old.exe"
		os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			os.Remove(name)
			return err
		}
		if err := os.Rename(name, exe); err != nil {
			os.Rename(old, exe) // remet l'ancien
			os.Remove(name)
			return err
		}
		return nil
	}
	if err := os.Rename(name, exe); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
