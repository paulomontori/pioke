// Package cliflags complementa o pacote flag da biblioteca padrão, que para de ler flags no
// primeiro argumento posicional.
package cliflags

import "flag"

// ParseInterspersed interpreta args aceitando flags em qualquer posição em relação aos argumentos
// posicionais (ex: "gravacao.wav -level hard") e retorna os posicionais, na ordem. Tudo que vier
// depois de "--" é posicional. Flags desconhecidas geram erro, em vez de serem ignoradas.
func ParseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return positional, nil
		}
		// fs.Parse consome o "--" antes de parar; nesse caso o resto inteiro é posicional.
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			return append(positional, rest...), nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}
