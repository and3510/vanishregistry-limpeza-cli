package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/and3510/vanishregistry-limpeza-cli/internal/cli"
	"github.com/and3510/vanishregistry-limpeza-cli/internal/config"

	"github.com/fatih/color"
)

// version é sobrescrita no build: go build -ldflags "-X main.version=v3.2.0"
var version = "dev"

func main() {
	configPath := flag.String("config", "", "caminho do arquivo de regras YAML (obrigatório)")
	auto := flag.Bool("auto", false, "modo automático: limpa todos os repositórios sem perguntar (para cron/CI)")
	dryRun := flag.Bool("dry-run", false, "apenas mostra o que seria apagado; não apaga tags nem roda o GC real")
	showVersion := flag.Bool("version", false, "mostra a versão e sai")

	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintf(out, "Registry Cleaner CLI %s\n\n", version)
		fmt.Fprintln(out, "Uso:")
		fmt.Fprintln(out, "  limpeza-cli --config regras.yaml                    # modo interativo")
		fmt.Fprintln(out, "  limpeza-cli --config regras.yaml --auto --dry-run   # simula a limpeza completa")
		fmt.Fprintln(out, "  limpeza-cli --config regras.yaml --auto             # limpa tudo (cron/CI)")
		fmt.Fprintln(out, "\nOpções:")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	if *configPath == "" {
		color.Red("❌ Erro: parâmetro --config é obrigatório.\n")
		flag.Usage()
		os.Exit(2)
	}

	config.IsAuto = *auto
	config.DryRun = *dryRun
	config.Version = version

	if err := config.CarregarRegras(*configPath); err != nil {
		color.Red("❌ Erro ao carregar configurações: %v", err)
		os.Exit(1)
	}

	if err := cli.Run(); err != nil {
		color.Red("❌ %v", err)
		os.Exit(1)
	}
}
