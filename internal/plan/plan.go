// Package plan decide quais tags de um repositório ficam e quais são apagadas.
// Não faz chamadas de rede, o que permite testar a regra isoladamente.
package plan

import (
	"sort"
	"time"
)

// Plano é o resultado da análise de um repositório.
type Plano struct {
	// Manter são as N tags datadas mais recentes.
	Manter []string
	// Apagar são as tags datadas mais antigas, da mais velha para a mais nova.
	Apagar []string
	// Ignoradas são as tags protegidas ou sem data reconhecida: nunca são apagadas.
	Ignoradas []string
}

// Calcular separa as tags mantendo as `manter` mais recentes.
// parse devolve a data da tag, ou o zero de time.Time se não houver data.
func Calcular(tags []string, manter int, protegidas map[string]bool, parse func(string) time.Time) Plano {
	type datada struct {
		tag  string
		data time.Time
	}

	var p Plano
	var datadas []datada
	for _, tag := range tags {
		if protegidas[tag] {
			p.Ignoradas = append(p.Ignoradas, tag)
			continue
		}
		d := parse(tag)
		if d.IsZero() {
			p.Ignoradas = append(p.Ignoradas, tag)
			continue
		}
		datadas = append(datadas, datada{tag, d})
	}

	// Estável e com desempate pelo nome, para o resultado ser determinístico.
	sort.SliceStable(datadas, func(i, j int) bool {
		if datadas[i].data.Equal(datadas[j].data) {
			return datadas[i].tag < datadas[j].tag
		}
		return datadas[i].data.Before(datadas[j].data)
	})

	if manter < 0 {
		manter = 0
	}
	corte := len(datadas) - manter
	if corte < 0 {
		corte = 0
	}
	for i, d := range datadas {
		if i < corte {
			p.Apagar = append(p.Apagar, d.tag)
		} else {
			p.Manter = append(p.Manter, d.tag)
		}
	}
	return p
}
