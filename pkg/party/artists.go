package party

import (
	"cmp"
	"slices"
	"strings"

	"pioke/pkg/song"
)

// artist is an artist in the catalog. Spellings that differ only in accents, case or spaces are the same one.
type artist struct {
	name string // as it appears in the first song; empty gathers the songs without an artist
	key  string
}

// groupArtists fills in the artist of each song in the catalog and returns the list of artists in
// alphabetical order, with the nameless one at the end.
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
	Songs int    `json:"songs"` // how many of their songs match the search
}

// searchArtists is search grouped by artist: up to limit artists with some song found, starting from
// number offset, and how many there are in all.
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
