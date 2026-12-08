package registry

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/and3510/vanishregistry-limpeza-cli/internal/config"
)

func carregarPadroesPadrao(t *testing.T) {
	t.Helper()
	manter := 3
	err := config.Aplicar(config.ArquivoRegras{
		Ambiente:     "docker",
		RegistryURL:  "http://localhost:5000",
		Alvo:         "registry",
		LimiteManter: &manter,
		// Ordem propositalmente "errada": o padrão de 12 dígitos antes do de 14.
		PadroesDeData: []config.PadraoData{
			{Regex: `(\d{8}-\d{6})`, Layout: "20060102-150405"},
			{Regex: `(\d{8}-\d{4})`, Layout: "20060102-1504"},
			{Regex: `(\d{12})`, Layout: "200601021504"},
			{Regex: `(\d{4}-\d{2}-\d{2}_\d{2}h\d{2}m)`, Layout: "2006-01-02_15h04m"},
			{Regex: `(\d{8}\.\d{6})`, Layout: "20060102.150405"},
			{Regex: `(\d{14})`, Layout: "20060102150405"},
		},
	})
	if err != nil {
		t.Fatalf("config.Aplicar: %v", err)
	}
}

func TestParseTagDate(t *testing.T) {
	carregarPadroesPadrao(t)

	casos := map[string]time.Time{
		"0.0.1-homolog-20260615-081848": time.Date(2026, 6, 15, 8, 18, 48, 0, time.UTC),
		"20251013-1306":                 time.Date(2025, 10, 13, 13, 6, 0, 0, time.UTC),
		"202604071208":                  time.Date(2026, 4, 7, 12, 8, 0, 0, time.UTC),
		"2026-06-07_21h01m":             time.Date(2026, 6, 7, 21, 1, 0, 0, time.UTC),
		"1.0.0-20260415.235036":         time.Date(2026, 4, 15, 23, 50, 36, 0, time.UTC),
		// Precisa usar o padrão de 14 dígitos e manter os segundos.
		"20260310092833": time.Date(2026, 3, 10, 9, 28, 33, 0, time.UTC),
		"latest":         {},
		"feature-login":  {},
	}

	for tag, want := range casos {
		if got := ParseTagDate(tag); !got.Equal(want) {
			t.Errorf("ParseTagDate(%q) = %v, want %v", tag, got, want)
		}
	}
}

func TestFetchTagsPaginacao(t *testing.T) {
	carregarPadroesPadrao(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("last") {
		case "":
			w.Header().Set("Link", `</v2/app/tags/list?n=2&last=b>; rel="next"`)
			_, _ = w.Write([]byte(`{"name":"app","tags":["a","b"]}`))
		case "b":
			_, _ = w.Write([]byte(`{"name":"app","tags":["c"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	config.RegistryURL = srv.URL

	got, err := FetchTags("app")
	if err != nil {
		t.Fatalf("FetchTags: %v", err)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("FetchTags = %v, want %v", got, want)
	}
}

func TestFetchTagsErroHTTP(t *testing.T) {
	carregarPadroesPadrao(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()
	config.RegistryURL = srv.URL

	if _, err := FetchTags("app"); err == nil {
		t.Fatal("esperava erro para HTTP 401, veio nil")
	}
}

func TestGetDigestEnviaAcceptOCI(t *testing.T) {
	carregarPadroesPadrao(t)

	var accept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept = r.Header.Get("Accept")
		w.Header().Set("Docker-Content-Digest", "sha256:abc")
	}))
	defer srv.Close()
	config.RegistryURL = srv.URL

	digest, err := GetDigest("app", "v1")
	if err != nil || digest != "sha256:abc" {
		t.Fatalf("GetDigest = %q, %v", digest, err)
	}
	if accept != manifestAccept {
		t.Errorf("Accept = %q, want %q", accept, manifestAccept)
	}
}
