// Commande zix-lsp : serveur de langage Zix (LSP sur stdio).
package main

import (
	"os"

	"hafizbkrcompiler/lsp"
)

func main() {
	os.Exit(lsp.NewServer(os.Stdin, os.Stdout).Run())
}
