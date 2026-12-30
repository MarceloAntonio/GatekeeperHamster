package main

import (
	"embed"
	"strings"
)

//go:embed arte/*.txt
var arquivos embed.FS

// Cada arte existe em dois tamanhos: 57x24 e 36x14, no máximo.
const (
	altGrande  = 24
	altPequena = 14
)

var coresArte = map[byte]rgb{
	'p': {255, 160, 190}, 'b': {205, 150, 108}, 'd': {140, 88, 58},
	'o': {235, 190, 80}, 'a': {110, 185, 210}, 'k': {96, 84, 90},
}

// arte devolve o maior desenho que cabe em alt linhas, ou nada.
func arte(nome string, alt int) []string {
	tam := "-g"
	if alt < altGrande {
		tam = "-p"
	}
	if alt < altPequena {
		return nil
	}
	b, err := arquivos.ReadFile("arte/" + nome + tam + ".txt")
	if err != nil {
		panic(err) // nome errado no código: o teste pega
	}
	desenho, mapa, _ := strings.Cut(string(b), "---\n")
	cores := strings.Fields(mapa)
	var out []string
	for i, linha := range strings.Fields(desenho) {
		var s strings.Builder
		var ant byte
		for j, r := range []rune(linha) {
			if c := cores[i][j]; c != ant {
				// O traço usa a cor do texto, para aparecer em tema claro também.
				s.WriteString(reset() + coresArte[c].fg())
				ant = c
			}
			s.WriteRune(r)
		}
		out = append(out, s.String()+reset())
	}
	return out
}

// reacao escolhe o hamster e a frase do relatório.
func reacao(abertas, fora int) (nome, frase string) {
	switch {
	case fora >= 5:
		return "triste", "É porta demais. O hamster pegou a trouxinha e está indo embora."
	case fora > 0:
		return "detetive", "Este é o relatório da investigação do hamster."
	case abertas > 0:
		return "rindo", "Só tem porta permitida aberta. O hamster aprova!"
	}
	return "lingua", "Nenhuma porta aberta para a rede. O hamster está em êxtase!"
}
