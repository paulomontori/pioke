package party

import (
	"cmp"
	"slices"
	"strings"

	"pioke/pkg/song"
)

// artist é um artista do catálogo. Grafias que só mudam em acentos, maiúsculas ou espaços são o mesmo.
type artist struct {
	name string // como aparece na primeira música; vazio reúne as músicas sem artista
	key  string
}

// groupArtists preenche o artista de cada música do catálogo e retorna a lista deles em ordem alfabética, com
// os sem nome no fim.
func groupArtists(catalog []entry) []artist {
	var artists []artist
	seen := map[string]bool{}
	for _, e := range catalog {
		key := artistKey(e.song)
		if !seen[key] {
			seen[key] = true
			artists = append(artists, artist{e.song.Artist, key})
		}
	}
	slices.SortFunc(artists, func(a, b artist) int {
		if (a.key == "") != (b.key == "") {
			return strings.Compare(b.key, a.key)
		}
		return cmp.Compare(a.key, b.key)
	})
	index := map[string]int{}
	for i, a := range artists {
		index[a.key] = i
	}
	for i := range catalog {
		catalog[i].artist = index[artistKey(catalog[i].song)]
	}
	return artists
}

func artistKey(s song.SongMetadata) string { return oneLine(song.Normalize(s.Artist)) }

type foundArtist struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Songs int    `json:"songs"` // quantas músicas dele combinam com a busca
}

// searchArtists é search agrupada por artista: até limit artistas com alguma música encontrada, a partir do de
// número offset, e quantos são ao todo.
func (p *Party) searchArtists(query string, offset, limit int) (page []foundArtist, total int) {
	songs := make([]int, len(p.artists))
	for _, i := range p.matches(query, anyArtist) {
		songs[p.catalog[i].artist]++
	}
	for id, n := range songs {
		if n == 0 {
			continue
		}
		if total >= offset && len(page) < limit {
			page = append(page, foundArtist{id, p.artists[id].name, n})
		}
		total++
	}
	return page, total
}
