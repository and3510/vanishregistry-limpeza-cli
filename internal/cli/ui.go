package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/and3510/vanishregistry-limpeza-cli/internal/config"
	"github.com/and3510/vanishregistry-limpeza-cli/internal/gc"
	"github.com/and3510/vanishregistry-limpeza-cli/internal/plan"
	"github.com/and3510/vanishregistry-limpeza-cli/internal/registry"

	"github.com/fatih/color"
	"github.com/manifoldco/promptui"
)

// resumo acumula o resultado da execução para o relatório final.
type resumo struct {
	apagadas int
	falhas   int
	pulados  []string
}

// Run executa o modo automático ou o interativo, conforme config.IsAuto.
func Run() error {
	modo := "Interativo"
	if config.IsAuto {
		modo = "Automático"
	}
	color.Cyan("🚀 Registry Cleaner CLI %s — Modo %s (%s)", config.Version, modo, strings.ToUpper(config.Environment))
	color.Cyan("🔗 URL: %s | 🎯 Alvo: %s | 📌 Manter: %d por repositório", config.RegistryURL, config.TargetName, config.KeepCount)
	if config.DryRun {
		color.Yellow("🧪 DRY-RUN: nada será apagado.")
	}

	repos, err := registry.FetchCatalog()
	if err != nil {
		return err
	}

	var r resumo
	if config.IsAuto {
		for _, repo := range repos {
			r.processar(repo)
		}
	} else {
		color.HiWhite("\n📊 ESTADO ATUAL DO REGISTRY:")
		printSummary(repos)

		modePrompt := promptui.Select{
			Label: "O que deseja fazer?",
			Items: []string{"Limpar TODOS os repositórios", "Limpar UMA imagem específica", "Sair"},
		}
		_, mode, err := modePrompt.Run()
		if err != nil || mode == "Sair" {
			color.Yellow("Operação abortada.")
			return nil
		}

		var cancelado bool
		if mode == "Limpar TODOS os repositórios" {
			cancelado = r.runCleanAll(repos)
		} else {
			cancelado = r.runCleanSingle(repos)
		}
		if cancelado {
			return nil
		}
	}

	r.imprimir()

	if config.DryRun {
		color.Yellow("\n🧪 DRY-RUN: o garbage-collect não foi executado.")
		return nil
	}
	// O GC roda mesmo sem exclusões nesta execução: pode haver blobs órfãos
	// de execuções anteriores ou de exclusões feitas por fora.
	gc.RunRouter()

	if r.falhas > 0 || len(r.pulados) > 0 {
		return errors.New("a limpeza terminou com falhas (veja o resumo acima)")
	}
	return nil
}

func (r *resumo) runCleanAll(repos []string) (cancelado bool) {
	prompt := promptui.Select{
		Label: fmt.Sprintf("Confirma limpeza de TODOS os %d repositórios?", len(repos)),
		Items: []string{"Sim, limpar todos", "Não, voltar"},
	}
	if _, confirm, _ := prompt.Run(); confirm != "Sim, limpar todos" {
		color.Yellow("Operação abortada.")
		return true
	}
	for _, repo := range repos {
		r.processar(repo)
	}
	return false
}

func (r *resumo) runCleanSingle(repos []string) (cancelado bool) {
	items := make([]string, 0, len(repos)+1)
	for _, repo := range repos {
		tags, _ := registry.FetchTags(repo)
		items = append(items, fmt.Sprintf("%-50s [%d tags]", repo, len(tags)))
	}
	items = append(items, "← Cancelar")

	prompt := promptui.Select{
		Label:             "Selecione o repositório",
		Items:             items,
		Size:              15,
		StartInSearchMode: true,
		Searcher: func(input string, index int) bool {
			return strings.Contains(strings.ToLower(items[index]), strings.ToLower(input))
		},
	}

	idx, _, err := prompt.Run()
	if err != nil || idx == len(repos) {
		color.Yellow("Operação cancelada.")
		return true
	}
	r.processar(repos[idx])
	return false
}

func printSummary(repos []string) {
	fmt.Println(color.HiBlackString("---------------------------------------------------"))
	for _, repo := range repos {
		tags, err := registry.FetchTags(repo)
		if err != nil {
			color.Red("  • %-40s : erro ao listar tags (%v)", repo, err)
			continue
		}
		p := plan.Calcular(tags, config.KeepCount, config.ProtectedTags, registry.ParseTagDate)
		msg := fmt.Sprintf("  • %-40s : %d tags (%d a apagar)", repo, len(tags), len(p.Apagar))
		if len(p.Apagar) > 0 {
			color.Yellow("%s [SUJO]", msg)
		} else {
			color.Green("%s [LIMPO]", msg)
		}
	}
	fmt.Println(color.HiBlackString("---------------------------------------------------"))
}

// processar aplica o plano a um repositório.
//
// Apagar um manifest remove TODAS as tags que apontam para ele. Por isso os
// digests das tags que ficam (as N mais recentes, as protegidas e as sem
// data) são resolvidos antes. Se algum deles não puder ser lido, o
// repositório é pulado: sem essa informação não há como garantir que uma
// tag mantida não seria apagada junto.
func (r *resumo) processar(repo string) {
	color.HiMagenta("\n📦 %s", repo)
	allTags, err := registry.FetchTags(repo)
	if err != nil {
		color.Red("  ❌ Erro ao buscar tags: %v", err)
		r.pulados = append(r.pulados, repo)
		return
	}

	p := plan.Calcular(allTags, config.KeepCount, config.ProtectedTags, registry.ParseTagDate)
	if len(p.Apagar) == 0 {
		color.Green("  ✔️ Nada a apagar (%d tags datadas, limite %d)", len(p.Manter), config.KeepCount)
		return
	}

	protegidos := make(map[string]string) // digest -> tag que o protege
	for _, tag := range append(append([]string{}, p.Manter...), p.Ignoradas...) {
		digest, err := registry.GetDigest(repo, tag)
		if err != nil {
			color.Red("  ❌ Não consegui ler o digest da tag mantida %q (%v). Repositório pulado por segurança.", tag, err)
			r.pulados = append(r.pulados, repo)
			return
		}
		protegidos[digest] = tag
	}

	tratados := make(map[string]bool) // digests já apagados (ou que seriam, no dry-run)
	for _, tag := range p.Apagar {
		digest, err := registry.GetDigest(repo, tag)
		if err != nil {
			color.Red("  ❌ %s: erro ao ler digest: %v", tag, err)
			r.falhas++
			continue
		}
		if dono, ok := protegidos[digest]; ok {
			color.HiBlack("  ↷ %s: mesma imagem de %q, mantida", tag, dono)
			continue
		}
		if tratados[digest] {
			color.HiBlack("  ↷ %s: mesma imagem de uma tag já removida", tag)
			continue
		}

		if config.DryRun {
			color.Yellow("  🧪 %s: seria apagada (%s)", tag, digest)
			tratados[digest] = true
			continue
		}
		if err := registry.DeleteByDigest(repo, digest); err != nil {
			color.Red("  ❌ %s: falha: %v", tag, err)
			r.falhas++
			continue
		}
		color.Green("  ✔️ %s: apagada", tag)
		tratados[digest] = true
		r.apagadas++
	}
}

func (r *resumo) imprimir() {
	color.HiWhite("\n📋 Resumo")
	if config.DryRun {
		color.HiWhite("  Modo dry-run: nenhuma tag foi apagada.")
	} else {
		color.HiWhite("  Manifests apagados: %d", r.apagadas)
	}
	if r.falhas > 0 {
		color.Red("  Falhas: %d", r.falhas)
	}
	if len(r.pulados) > 0 {
		color.Red("  Repositórios pulados: %s", strings.Join(r.pulados, ", "))
	}
}
