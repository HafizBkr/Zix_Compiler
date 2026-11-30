// Client VS Code pour le serveur de langage Zix (zix-lsp, LSP sur stdio).
const vscode = require("vscode");
const { LanguageClient } = require("vscode-languageclient/node");

let client;

function activate(context) {
  const cfg = vscode.workspace.getConfiguration("zix");
  const command = cfg.get("lspPath") || "zix-lsp";

  const serverOptions = { command, args: [] };
  const clientOptions = {
    documentSelector: [{ scheme: "file", language: "zix" }],
  };

  client = new LanguageClient("zix", "Zix Language Server", serverOptions, clientOptions);
  client.start().catch((err) => {
    vscode.window.showErrorMessage(
      `Impossible de lancer « ${command} » : ${err.message}. ` +
        "Compilez-le (go build -o zix-lsp ./cmd/zix-lsp), placez-le dans le PATH " +
        "ou réglez le paramètre zix.lspPath."
    );
  });
  context.subscriptions.push({ dispose: () => deactivate() });
}

function deactivate() {
  if (!client) return undefined;
  const c = client;
  client = undefined;
  return c.stop();
}

module.exports = { activate, deactivate };
