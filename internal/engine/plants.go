package engine

import (
	"strings"
)

type plantKey struct {
	name   string   // lower-case scientific name
	common string   // lower-case common name
	words  []string // name words + common words, for word-prefix matches
}

func (e *Engine) buildPlantIndex() {
	e.plantIndex = make([]plantKey, len(e.plants))
	for i, p := range e.plants {
		n := strings.ToLower(p.Name)
		c := strings.ToLower(p.Common)
		e.plantIndex[i] = plantKey{name: n, common: c, words: strings.FieldsFunc(n+" "+c, isWordSep)}
	}
}

func isWordSep(r rune) bool {
	return r == ' ' || r == '-' || r == '.' || r == ',' || r == '(' || r == ')'
}

// PlantHit is one search result.
type PlantHit struct {
	Name   string `json:"name"`
	Common string `json:"common,omitempty"`
	Status string `json:"status"` // status for the requested region, or "NI"
	NCNE   string `json:"ncne,omitempty"`
	NCGL   string `json:"ncgl,omitempty"`
	Sel    bool   `json:"sel"`
}

// SearchPlants finds species by scientific or common name. Ranking: exact name,
// name prefix, word prefix (genus, epithet or common-name word), common-name
// prefix, then substring. Within a rank, species from the workbook's dropdown
// list come before synonyms, then list order. An empty query lists the first
// dropdown species.
func (e *Engine) SearchPlants(query, region string, limit int) []PlantHit {
	if limit <= 0 {
		limit = 30
	}
	q := strings.ToLower(strings.Join(strings.Fields(query), " "))
	const ranks = 6
	buckets := make([][2][]int, ranks) // [rank][selectable?0:1]
	full := func(r int) bool { return len(buckets[r][0]) >= limit }

	for i, k := range e.plantIndex {
		sel := 1
		if e.plants[i].Sel == 1 {
			sel = 0
		}
		rank := -1
		switch {
		case q == "":
			if sel == 0 {
				rank = 5
			}
		case k.name == q:
			rank = 0
		case strings.HasPrefix(k.name, q):
			rank = 1
		case wordPrefix(k.words, q):
			rank = 2
		case k.common != "" && strings.HasPrefix(k.common, q):
			rank = 3
		case strings.Contains(k.name, q) || (k.common != "" && strings.Contains(k.common, q)):
			rank = 4
		}
		if rank < 0 || full(rank) {
			continue
		}
		if len(buckets[rank][sel]) < limit {
			buckets[rank][sel] = append(buckets[rank][sel], i)
		}
	}

	out := make([]PlantHit, 0, limit)
	for r := 0; r < ranks && len(out) < limit; r++ {
		for s := 0; s < 2 && len(out) < limit; s++ {
			for _, i := range buckets[r][s] {
				if len(out) >= limit {
					break
				}
				p := e.plants[i]
				st := p.Status(region)
				if region == "" {
					st = ""
				}
				if st == "" {
					st = "NI"
				}
				out = append(out, PlantHit{Name: p.Name, Common: p.Common, Status: st, NCNE: p.NCNE, NCGL: p.NCGL, Sel: p.Sel == 1})
			}
		}
	}
	return out
}

func wordPrefix(words []string, q string) bool {
	// multi-word queries ("acer rub") are handled by the name prefix rank;
	// here match a single word, or each query word against consecutive words.
	qw := strings.Fields(q)
	if len(qw) == 1 {
		for _, w := range words {
			if strings.HasPrefix(w, q) {
				return true
			}
		}
		return false
	}
	for i := 0; i+len(qw) <= len(words); i++ {
		ok := true
		for j, w := range qw {
			if !strings.HasPrefix(words[i+j], w) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
