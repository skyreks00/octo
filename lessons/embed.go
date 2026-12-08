// Package lessons embarque le contenu du cours : un dossier par langue,
// un fichier YAML par leçon et un modules.yaml pour les titres de modules.
package lessons

import "embed"

// FS contient fr/ et en/.
//
//go:embed fr en
var FS embed.FS

// Renamed associe les anciens ids de leçons à leurs nouveaux ids, pour que
// la progression survive à une réorganisation du cours (décembre 2026 :
// passage de 5 à 8 modules). Un ancien id mène directement au dernier.
var Renamed = map[string]string{
	"m2-l1-branches":     "m3-l1-branches",
	"m2-l2-merge":        "m3-l5-merge",
	"m2-l3-conflit":      "m3-l6-conflit",
	"m2-l4-rebase":       "m3-l7-rebase",
	"m2-l5-defi":         "m3-l9-defi",
	"m3-l1-amend":        "m2-l2-amend",
	"m3-l2-stash":        "m2-l6-stash",
	"m3-l3-squash":       "m5-l1-squash",
	"m3-l4-reflog":       "m2-l5-reflog",
	"m3-l5-cherry-pick":  "m5-l3-cherry-pick",
	"m3-l6-bisect":       "m7-l4-bisect",
	"m3-l7-defi":         "m5-l7-defi-reecrire",
	"m5-l1-clone":        "m6-l1-clone",
	"m5-l2-push":         "m6-l2-push",
	"m5-l3-pull":         "m6-l3-pull",
	"m5-l4-rejet":        "m6-l4-rejet",
	"m5-l5-pull-conflit": "m6-l5-pull-conflit",
	"m5-l6-branches":     "m6-l6-branches",
	"m5-l7-defi":         "m6-l10-defi",
	// Décembre 2026 : nouvelles leçons (git mv/rm, octopus, fixup, worktree),
	// les défis de fin de module passent après.
	"m1-l8-defi": "m1-l9-defi",
	"m3-l8-defi": "m3-l9-defi",
	"m5-l6-defi": "m5-l7-defi-reecrire",
	"m8-l4-defi": "m8-l5-defi",
}
