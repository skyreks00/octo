// Package lessons embarque le contenu du cours : un dossier par langue,
// un fichier YAML par leçon et un modules.yaml pour les titres de modules.
package lessons

import "embed"

// FS contient fr/ et en/.
//
//go:embed fr en
var FS embed.FS
