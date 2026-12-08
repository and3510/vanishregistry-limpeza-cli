package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// PadraoData é um item da lista de padrões de data das tags.
type PadraoData struct {
	Regex  string `yaml:"regex"`
	Layout string `yaml:"layout"`
}

// ArquivoRegras espelha o arquivo YAML de regras.
type ArquivoRegras struct {
	Ambiente       string       `yaml:"ambiente"`
	RegistryURL    string       `yaml:"url_registry"`
	Alvo           string       `yaml:"alvo"`
	LimiteManter   *int         `yaml:"limite_manter"`
	NamespaceK8s   string       `yaml:"namespace_k8s"`
	TagsProtegidas []string     `yaml:"tags_protegidas"`
	PadroesDeData  []PadraoData `yaml:"padroes_de_data"`
	Username       string       `yaml:"usuario"`
	Password       string       `yaml:"senha"`
	TLSInseguro    bool         `yaml:"tls_inseguro"`
}

// RegraProcessada guarda o regex compilado e o layout de data correspondente.
type RegraProcessada struct {
	Regexp *regexp.Regexp
	Layout string
}

// Variáveis de ambiente que sobrescrevem as credenciais do YAML,
// para não precisar deixar a senha em texto puro no arquivo.
const (
	EnvUsuario = "REGISTRY_USERNAME"
	EnvSenha   = "REGISTRY_PASSWORD"
)

var (
	KeepCount     int
	K8sNamespace  string
	ProtectedTags = make(map[string]bool)
	RegrasData    []RegraProcessada
)

var (
	Environment string
	RegistryURL string
	TargetName  string
	IsAuto      bool
	DryRun      bool
	InsecureTLS bool
	Username    string
	Password    string
	Version     = "dev"
)

// CarregarRegras lê, valida e aplica o arquivo de regras.
func CarregarRegras(caminho string) error {
	arquivo, err := os.ReadFile(caminho)
	if err != nil {
		return fmt.Errorf("não consegui ler o arquivo de regras: %w", err)
	}

	var regras ArquivoRegras
	if err := yaml.Unmarshal(arquivo, &regras); err != nil {
		return fmt.Errorf("YAML inválido: %w", err)
	}

	return Aplicar(regras)
}

// Aplicar valida as regras e popula as variáveis globais.
func Aplicar(regras ArquivoRegras) error {
	if regras.Ambiente == "" {
		return fmt.Errorf("campo 'ambiente' é obrigatório no YAML (valores: docker ou k3s, que vale para qualquer Kubernetes)")
	}
	if regras.Ambiente != "docker" && regras.Ambiente != "k3s" {
		return fmt.Errorf("'ambiente' inválido: '%s'. Use 'docker' ou 'k3s' (qualquer Kubernetes)", regras.Ambiente)
	}
	if regras.RegistryURL == "" {
		return fmt.Errorf("campo 'url_registry' é obrigatório no YAML")
	}
	if !strings.HasPrefix(regras.RegistryURL, "http://") && !strings.HasPrefix(regras.RegistryURL, "https://") {
		return fmt.Errorf("'url_registry' deve começar com http:// ou https://")
	}
	if regras.Alvo == "" {
		return fmt.Errorf("campo 'alvo' é obrigatório no YAML")
	}
	if len(regras.PadroesDeData) == 0 {
		return fmt.Errorf("campo 'padroes_de_data' deve conter pelo menos um padrão")
	}
	// Sem limite_manter explícito, ou com valor < 1, todas as tags datadas
	// seriam apagadas. Exigir >= 1 evita esvaziar um repositório por engano.
	if regras.LimiteManter == nil {
		return fmt.Errorf("campo 'limite_manter' é obrigatório no YAML")
	}
	if *regras.LimiteManter < 1 {
		return fmt.Errorf("'limite_manter' deve ser >= 1 (recebido: %d)", *regras.LimiteManter)
	}

	compiladas := make([]RegraProcessada, 0, len(regras.PadroesDeData))
	for i, p := range regras.PadroesDeData {
		re, err := regexp.Compile(p.Regex)
		if err != nil {
			return fmt.Errorf("erro ao compilar o regex do padrão %d ('%s'): %w", i+1, p.Regex, err)
		}
		if re.NumSubexp() < 1 {
			return fmt.Errorf("o regex do padrão %d ('%s') precisa de um grupo de captura com a data", i+1, p.Regex)
		}
		if p.Layout == "" {
			return fmt.Errorf("o padrão %d ('%s') está sem 'layout'", i+1, p.Regex)
		}
		compiladas = append(compiladas, RegraProcessada{Regexp: re, Layout: p.Layout})
	}

	Environment = regras.Ambiente
	RegistryURL = strings.TrimRight(regras.RegistryURL, "/")
	TargetName = regras.Alvo
	KeepCount = *regras.LimiteManter
	K8sNamespace = regras.NamespaceK8s
	if K8sNamespace == "" {
		K8sNamespace = "default"
	}
	InsecureTLS = regras.TLSInseguro
	RegrasData = compiladas

	Username = regras.Username
	Password = regras.Password
	if v := os.Getenv(EnvUsuario); v != "" {
		Username = v
	}
	if v := os.Getenv(EnvSenha); v != "" {
		Password = v
	}

	ProtectedTags = make(map[string]bool, len(regras.TagsProtegidas))
	for _, tag := range regras.TagsProtegidas {
		ProtectedTags[tag] = true
	}

	return nil
}
