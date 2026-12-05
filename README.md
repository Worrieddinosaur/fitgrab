# fitgrab

Ferramenta interativa de terminal (TUI) escrita em Go para buscar, filtrar e extrair links diretos (`dl.fuckingfast.co`) a partir de páginas da FitGirl Repacks e pastes criptografados do `paste.fitgirl-repacks.site`.

## Estrutura do Projeto

```text
cmd/fitgrab/          # Entrypoint da aplicação
internal/fetcher/     # HTTP client, parser HTML e descriptografia PrivateBin v2 (AES-GCM + PBKDF2)
internal/extractor/   # Automação CDP invisível (--headless=new) via go-rod com fallback automático
internal/tui/         # Interface interativa de terminal (Bubble Tea + Lipgloss)
internal/opener/      # Abertura do arquivo .txt gerado no editor padrão do SO
```

## Requisitos

- Go 1.24+ (usa `crypto/pbkdf2` nativo da stdlib)
- Um navegador baseado em Chromium instalado (**Brave**, **Google Chrome**, **Chromium** ou **Microsoft Edge**)

## Instalação e Uso

```bash
go install github.com/Worrieddinosaur/fitgrab/cmd/fitgrab@latest
```

Ou compilando localmente:

```bash
go build -o fitgrab ./cmd/fitgrab

# Iniciar pela TUI:
./fitgrab

# Ou já pré-preenchendo a URL:
./fitgrab "https://paste.fitgirl-repacks.site/?id#key"
```

## Atalhos na Seleção de Partes

- `Espaço`: marcar / desmarcar arquivo atual
- `Shift+↑` / `Shift+↓`: marcar ou desmarcar vários em sequência
- `a`: selecionar todos • `n`: desmarcar todos
- `Tab`: alternar navegador detectado
- `Enter`: iniciar extração em segundo plano e salvar em `.txt`
