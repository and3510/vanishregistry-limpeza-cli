package plan

import (
	"reflect"
	"testing"
	"time"
)

func parseSimples(tag string) time.Time {
	datas := map[string]time.Time{
		"v1-20260101": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		"v2-20260201": time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		"v3-20260301": time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		"v4-20260401": time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
	}
	return datas[tag]
}

func TestCalcular(t *testing.T) {
	casos := []struct {
		nome       string
		tags       []string
		manter     int
		protegidas map[string]bool
		want       Plano
	}{
		{
			nome:   "mantem as N mais recentes, fora de ordem na entrada",
			tags:   []string{"v3-20260301", "v1-20260101", "v4-20260401", "v2-20260201"},
			manter: 2,
			want: Plano{
				Manter: []string{"v3-20260301", "v4-20260401"},
				Apagar: []string{"v1-20260101", "v2-20260201"},
			},
		},
		{
			nome:   "tags sem data e protegidas nunca entram em Apagar",
			tags:   []string{"latest", "v1-20260101", "v2-20260201", "stable", "feature-x"},
			manter: 1,
			protegidas: map[string]bool{
				"latest": true, "stable": true,
			},
			want: Plano{
				Manter:    []string{"v2-20260201"},
				Apagar:    []string{"v1-20260101"},
				Ignoradas: []string{"latest", "stable", "feature-x"},
			},
		},
		{
			nome:       "tag protegida com data também é ignorada",
			tags:       []string{"v1-20260101", "v2-20260201"},
			manter:     1,
			protegidas: map[string]bool{"v1-20260101": true},
			want: Plano{
				Manter:    []string{"v2-20260201"},
				Ignoradas: []string{"v1-20260101"},
			},
		},
		{
			nome:   "menos tags que o limite: nada a apagar",
			tags:   []string{"v1-20260101"},
			manter: 3,
			want:   Plano{Manter: []string{"v1-20260101"}},
		},
		{
			nome: "sem tags",
			want: Plano{},
		},
	}

	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got := Calcular(c.tags, c.manter, c.protegidas, parseSimples)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("Calcular() = %+v, want %+v", got, c.want)
			}
		})
	}
}
