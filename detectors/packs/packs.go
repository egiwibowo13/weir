// Package packs holds the data files of the detector packs.
package packs

import _ "embed"

// HealthTermsEN and HealthTermsID list health terms, one per line. Lines that
// start with # are comments.
var (
	//go:embed health_terms_en.txt
	HealthTermsEN string
	//go:embed health_terms_id.txt
	HealthTermsID string
)

// NamesID lists common Indonesian names, one per line. CommonWords lists words
// that are no name, separated by spaces. Lines that start with # are comments.
var (
	//go:embed names_id.txt
	NamesID string
	//go:embed common_words.txt
	CommonWords string
)
