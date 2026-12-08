# vanishregistry-limpeza-cli

[![ci](https://github.com/and3510/vanishregistry-limpeza-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/and3510/vanishregistry-limpeza-cli/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/and3510/vanishregistry-limpeza-cli)](https://github.com/and3510/vanishregistry-limpeza-cli/releases/latest)
![Go](https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/license-MIT-green)

CLI em Go para **limpar um Docker Registry privado** (`registry:2` / Distribution): mantém as **N tags mais recentes** de cada repositório, preserva tags protegidas e, no fim, roda o **garbage-collect** para liberar o disco, com o registry rodando em **Docker** ou em **Kubernetes** (qualquer distribuição: k3s, kubeadm, kind, minikube, EKS, GKE, AKS...).

## O problema

Pipelines de CI publicam uma imagem nova a cada build (`1.4.0-homolog-20260615-081848`, `20260310092833`...). Um registry privado não apaga nada sozinho: o disco enche e, quando alguém percebe, o registry já parou de aceitar push.

Apagar tags "na mão" pela API é arriscado. Um manifest pode estar em várias tags ao mesmo tempo, e apagar uma delas leva todas as outras junto. Além disso, a exclusão pela API só remove referências; o espaço só volta depois do `garbage-collect` dentro do container do registry.

## Como funciona

```
catálogo ──► tags de cada repositório ──► data extraída da tag (regex do YAML)
                                              │
                         ┌────────────────────┼─────────────────────┐
                         ▼                    ▼                     ▼
                 N mais recentes       mais antigas          protegidas / sem data
                    (mantém)            (apaga)                 (nunca apaga)
                                              │
                    digest em uso por uma tag mantida? ──► sim: pula
                                              │ não
                                              ▼
                              DELETE /v2/<repo>/manifests/<digest>
                                              │
                                              ▼
                      registry garbage-collect (dry-run ► confirmação ► real)
```

Proteções embutidas:

- **Digests compartilhados**: antes de apagar, a CLI resolve o digest de todas as tags que ficam. Se uma tag antiga aponta para a mesma imagem de uma tag mantida, ela é pulada.
- **Falha segura**: se o digest de alguma tag mantida não puder ser lido, o repositório inteiro é pulado em vez de arriscar.
- **Tags sem data** (`latest`, `feature-x`...) e as listadas em `tags_protegidas` nunca são apagadas.
- **`--dry-run`** mostra exatamente o que seria apagado, sem apagar nada nem rodar o GC.
- Suporte a manifests **OCI** e **multi-arch** (index / manifest list).
- Paginação do catálogo e das tags (header `Link`), para registries grandes.

## Instalação

Binários prontos para Linux, macOS e Windows (amd64 e arm64) estão em [Releases](https://github.com/and3510/vanishregistry-limpeza-cli/releases/latest):

```bash
# ex.: Linux amd64
VERSAO=3.2.0
curl -sL https://github.com/and3510/vanishregistry-limpeza-cli/releases/download/v${VERSAO}/limpeza-cli_${VERSAO}_linux_amd64.tar.gz | tar xz
sudo install limpeza-cli /usr/local/bin/
```

Com Go instalado:

```bash
go install github.com/and3510/vanishregistry-limpeza-cli/cmd/clean-registry@latest
```

Ou a partir do código:

```bash
git clone https://github.com/and3510/vanishregistry-limpeza-cli.git
cd vanishregistry-limpeza-cli
go build -o limpeza-cli ./cmd/clean-registry
```

### Pré-requisitos

- O registry precisa aceitar exclusões: `REGISTRY_STORAGE_DELETE_ENABLED=true` (ou `storage.delete.enabled: true` no `config.yml`). Sem isso, o DELETE devolve HTTP 405.
- Para o garbage-collect: acesso ao `docker` (ambiente `docker`) ou ao `kubectl` (ambiente `k3s`) na máquina que roda a CLI.

### Kubernetes

O valor `ambiente: k3s` vale para **qualquer cluster Kubernetes**, não só k3s: a CLI usa o `kubectl` padrão com o contexto ativo do kubeconfig (`kubectl config current-context`). Para o garbage-collect funcionar:

- **kubeconfig** apontando para o cluster certo (`KUBECONFIG` ou `~/.kube/config`). No k3s, o arquivo fica em `/etc/rancher/k3s/k3s.yaml`.
- **Permissões (RBAC)** no namespace do registry: `get` e `list` em `pods` e `create` em `pods/exec`.
- **Pod do registry** com o binário em `bin/registry` e a config em `/etc/docker/registry/config.yml`, como na imagem oficial `registry:2` e no chart [twuni/docker-registry](https://github.com/twuni/docker-registry.helm).
- Se o pod tiver mais de um contêiner (sidecar), o `kubectl exec` usa o contêiner padrão do pod: confira se é o do registry.

## Uso

```bash
cp config/regras-padrao.yaml regras.yaml   # ajuste URL, alvo e padrões de data

# 1. Simula: mostra o que seria apagado em todos os repositórios
./limpeza-cli --config regras.yaml --auto --dry-run

# 2. Modo interativo: escolhe tudo ou uma imagem, confirma antes do GC
./limpeza-cli --config regras.yaml

# 3. Modo automático (cron / CI), sem perguntas
REGISTRY_USERNAME=ci REGISTRY_PASSWORD=*** ./limpeza-cli --config regras.yaml --auto
```

| Flag | Descrição |
|------|-----------|
| `--config` | Caminho do arquivo de regras (obrigatório) |
| `--auto` | Limpa todos os repositórios e roda o GC sem perguntar |
| `--dry-run` | Só mostra o que seria apagado; não apaga tags nem roda o GC real |
| `--version` | Mostra a versão |

O código de saída é diferente de zero se algum repositório falhar ou for pulado, o que permite usar a CLI como etapa de pipeline.

### Exemplo de saída (dry-run)

```
🚀 Registry Cleaner CLI v3.2.0 — Modo Automático (DOCKER)
🔗 URL: http://localhost:5000 | 🎯 Alvo: registry | 📌 Manter: 3 por repositório
🧪 DRY-RUN: nada será apagado.

📦 api-pagamentos
  🧪 1.4.0-homolog-20260601-101500: seria apagada (sha256:9f2c…)
  🧪 1.4.0-homolog-20260603-174210: seria apagada (sha256:51ab…)
  ↷ 1.4.0-20260603-174210: mesma imagem de "stable", mantida

📦 frontend
  ✔️ Nada a apagar (2 tags datadas, limite 3)

📋 Resumo
  Modo dry-run: nenhuma tag foi apagada.
```

## Arquivo de regras

Modelo completo e comentado: [`config/regras-padrao.yaml`](config/regras-padrao.yaml).

| Campo | Obrigatório | Descrição |
|-------|:-----------:|-----------|
| `ambiente` | ✔️ | `docker` ou `k3s`: onde o registry roda (define como o GC é executado). `k3s` serve para qualquer Kubernetes |
| `url_registry` | ✔️ | URL base do registry, ex.: `http://localhost:5000` |
| `alvo` | ✔️ | Docker: nome do container. Kubernetes: seletor de label do pod, ex.: `app=registry` |
| `limite_manter` | ✔️ | Quantas tags datadas manter por repositório (>= 1) |
| `padroes_de_data` | ✔️ | Lista de `regex` (com um grupo de captura) + `layout` de data do Go |
| `tags_protegidas` | | Tags que nunca são apagadas, ex.: `latest`, `stable` |
| `namespace_k8s` | | Namespace do pod do registry no Kubernetes (padrão: `default`) |
| `tls_inseguro` | | `true` aceita certificado autoassinado. Use só em laboratório |
| `usuario` / `senha` | | Basic Auth. Prefira `REGISTRY_USERNAME` / `REGISTRY_PASSWORD` |

### Padrões de data

Cada padrão diz como achar a data dentro da tag e como interpretá-la, usando o [layout de referência do Go](https://pkg.go.dev/time#pkg-constants) (`2006-01-02 15:04:05`):

```yaml
padroes_de_data:
  - regex: '(\d{8}-\d{6})'      # 0.0.1-homolog-20260615-081848
    layout: '20060102-150405'
  - regex: '(\d{14})'           # 20260310092833
    layout: '20060102150405'
```

Quando mais de um padrão casa com a mesma tag, vale o trecho mais longo. Tags em que nenhum padrão casa são consideradas sem data e ficam intocadas.

## Agendando

Exemplo com cron, todo domingo às 3h, guardando o log:

```cron
0 3 * * 0  REGISTRY_USERNAME=ci REGISTRY_PASSWORD=*** /usr/local/bin/limpeza-cli --config /etc/limpeza/regras.yaml --auto >> /var/log/limpeza-registry.log 2>&1
```

## Estrutura

```
cmd/clean-registry/     # main: flags e inicialização
internal/
  config/               # leitura e validação do YAML
  registry/             # cliente da API v2 (catálogo, tags, digest, delete)
  plan/                 # regra pura: quais tags ficam e quais saem (testada)
  cli/                  # fluxo interativo/automático e relatório
  gc/                   # garbage-collect via docker exec / kubectl exec
config/regras-padrao.yaml
```

## Desenvolvimento

```bash
go test ./...
go vet ./...
```

O CI (GitHub Actions) roda `gofmt`, `go vet`, os testes com `-race` e o build a cada push e pull request.

## Versionamento e releases

As releases são automáticas e seguem [Semantic Versioning](https://semver.org/lang/pt-BR/) a partir das mensagens de commit ([Conventional Commits](https://www.conventionalcommits.org/pt-br/)). A cada push na `main`, o workflow [`release.yml`](.github/workflows/release.yml) olha os commits desde a última tag:

| Commit | Exemplo | Nova versão |
|--------|---------|-------------|
| `feat!:`, `fix!:` ou `BREAKING CHANGE:` no corpo | `feat!: remove a flag --auto` | **major** (`v3.2.0` → `v4.0.0`) |
| `feat:` | `feat: suporte a registry com token` | **minor** (`v3.2.0` → `v3.3.0`) |
| `fix:` ou `perf:` | `fix(gc): pod não encontrado no kubernetes` | **patch** (`v3.2.0` → `v3.2.1`) |
| `docs:`, `ci:`, `test:`, `chore:`, `build:`, `refactor:` | `docs: exemplo de cron` | sem release |

Quando há release, o workflow roda os testes, cria a tag e publica os binários com o GoReleaser. Também dá para disparar na mão em **Actions → release → Run workflow**, escolhendo `patch`, `minor` ou `major`.

## Licença

[MIT](LICENSE)
