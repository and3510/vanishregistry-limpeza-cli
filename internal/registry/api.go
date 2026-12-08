package registry

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/and3510/vanishregistry-limpeza-cli/internal/config"
)

// manifestAccept lista os formatos de manifest aceitos. Sem os tipos OCI e de
// lista (multi-arch), o registry pode responder com um digest diferente do que
// a tag realmente aponta.
var manifestAccept = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}, ", ")

type catalogResponse struct {
	Repositories []string `json:"repositories"`
}

type tagsResponse struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

var (
	clientOnce sync.Once
	httpClient *http.Client
)

func client() *http.Client {
	clientOnce.Do(func() {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		if config.InsecureTLS {
			// Só com tls_inseguro: true no YAML (registry com certificado autoassinado).
			tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
		}
		httpClient = &http.Client{Timeout: 30 * time.Second, Transport: tr}
	})
	return httpClient
}

// ParseTagDate extrai a data de uma tag usando os padrões do YAML.
// Quando mais de um padrão casa, vence o trecho mais longo: assim
// "20260310092833" é lido com o padrão de 14 dígitos e não com o de 12,
// independentemente da ordem no arquivo. Retorna o zero de time.Time se
// nenhum padrão servir (ex.: "latest").
func ParseTagDate(tag string) time.Time {
	var melhor time.Time
	melhorLen := 0
	for _, regra := range config.RegrasData {
		matches := regra.Regexp.FindStringSubmatch(tag)
		if len(matches) < 2 || len(matches[1]) <= melhorLen {
			continue
		}
		if t, err := time.Parse(regra.Layout, matches[1]); err == nil {
			melhor, melhorLen = t, len(matches[1])
		}
	}
	return melhor
}

func doRequest(method, rawURL string, header map[string]string) (*http.Response, error) {
	req, err := http.NewRequest(method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if config.Username != "" && config.Password != "" {
		req.SetBasicAuth(config.Username, config.Password)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	return client().Do(req)
}

var linkNext = regexp.MustCompile(`<([^>]+)>;\s*rel="?next"?`)

// nextPage resolve o header Link de paginação da API v2 do registry.
func nextPage(resp *http.Response) string {
	m := linkNext.FindStringSubmatch(resp.Header.Get("Link"))
	if len(m) < 2 {
		return ""
	}
	ref, err := url.Parse(m[1])
	if err != nil {
		return ""
	}
	return resp.Request.URL.ResolveReference(ref).String()
}

func getJSON(rawURL string, out any) (next string, err error) {
	resp, err := doRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("HTTP %d em %s: %s", resp.StatusCode, rawURL, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return "", fmt.Errorf("resposta inválida de %s: %w", rawURL, err)
	}
	return nextPage(resp), nil
}

// FetchCatalog lista todos os repositórios, seguindo a paginação.
func FetchCatalog() ([]string, error) {
	var repos []string
	next := config.RegistryURL + "/v2/_catalog?n=1000"
	for next != "" {
		var page catalogResponse
		var err error
		if next, err = getJSON(next, &page); err != nil {
			return nil, fmt.Errorf("erro ao buscar catálogo: %w", err)
		}
		repos = append(repos, page.Repositories...)
	}
	return repos, nil
}

// FetchTags lista todas as tags de um repositório, seguindo a paginação.
func FetchTags(repo string) ([]string, error) {
	var tags []string
	next := config.RegistryURL + "/v2/" + repo + "/tags/list?n=1000"
	for next != "" {
		var page tagsResponse
		var err error
		if next, err = getJSON(next, &page); err != nil {
			return nil, err
		}
		tags = append(tags, page.Tags...)
	}
	return tags, nil
}

// GetDigest devolve o digest do manifest para o qual a tag aponta.
func GetDigest(repo, tag string) (string, error) {
	resp, err := doRequest(http.MethodHead, config.RegistryURL+"/v2/"+repo+"/manifests/"+tag,
		map[string]string{"Accept": manifestAccept})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d ao consultar %s:%s", resp.StatusCode, repo, tag)
	}
	digest := resp.Header.Get("Docker-Content-Digest")
	if digest == "" {
		return "", fmt.Errorf("registry não devolveu Docker-Content-Digest para %s:%s", repo, tag)
	}
	return digest, nil
}

// DeleteByDigest apaga um manifest. Todas as tags que apontam para ele somem juntas.
func DeleteByDigest(repo, digest string) error {
	resp, err := doRequest(http.MethodDelete, config.RegistryURL+"/v2/"+repo+"/manifests/"+digest, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK, http.StatusAccepted:
		return nil
	case http.StatusMethodNotAllowed:
		return fmt.Errorf("HTTP 405: o registry não permite exclusão (defina REGISTRY_STORAGE_DELETE_ENABLED=true)")
	default:
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
}
