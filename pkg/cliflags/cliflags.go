// Package cliflags complements the standard library's flag package, which stops reading flags at
// the first positional argument.
package cliflags

import "flag"

// ParseInterspersed parses args accepting flags in any position relative to the positional
// arguments (e.g. "recording.wav -level hard") and returns the positional ones, in order.
// Everything after "--" is positional. Unknown flags are an error instead of being ignored.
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
		// fs.Parse consumes the "--" before stopping; in that case everything that is left is
		// positional.
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			return append(positional, rest...), nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}
