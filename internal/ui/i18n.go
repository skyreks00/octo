package ui

// Textes de l'interface. Le français est la langue de référence ; une clé
// absente d'une autre langue retombe sur le français.
var texts = map[string]map[string]string{
	"fr": {
		"module":       "Module %d · %s",
		"lesson":       "Leçon %d/%d : %s",
		"progress":     "XP %d · %d/%d",
		"objectives":   "Objectifs",
		"repo":         "Dépôt",
		"no_repo":      "(pas encore de dépôt)",
		"no_commit":    "(aucun commit)",
		"hint":         "Indice %d/%d",
		"no_hints":     "Pas d'indice pour ce défi : à toi de jouer !",
		"no_more":      "Plus d'indice. La solution est dans le récap des leçons précédentes.",
		"key_hint":     "indice",
		"key_next":     "suivant",
		"key_menu":     "leçons",
		"key_reset":    "recommencer",
		"key_scroll":   "défiler",
		"key_quit":     "quitter",
		"key_back":     "retour au shell",
		"solved":       "✔ Leçon réussie ! +%d XP",
		"solved_again": "✔ Leçon réussie !",
		"solved_bar":   "✔ Leçon réussie · F2 : leçon suivante",
		"recap_title":  "## ✔ Leçon réussie\n\n",
		"recap_next":   "\n\n---\n\nAppuie sur **F2** pour passer à la leçon suivante.",
		"recap_last":   "\n\n---\n\nC'était la dernière leçon disponible. Bravo ! F3 pour revoir une leçon.",
		"not_solved":   "Termine d'abord les objectifs (F1 pour un indice).",
		"last":         "C'est la dernière leçon : bravo, tu as tout terminé !",
		"locked":       "Leçon verrouillée : termine d'abord la précédente.",
		"preparing":    "Préparation du bac à sable…",
		"reset":        "Leçon recommencée : bac à sable remis à zéro.",
		"menu_title":   "Leçons · ↑↓ choisir · Entrée ouvrir · Échap fermer",
		"error":        "Erreur : %v",
		"more":         "↓ suite (%d %%)",
	},
	"en": {
		"module":       "Module %d · %s",
		"lesson":       "Lesson %d/%d: %s",
		"progress":     "XP %d · %d/%d",
		"objectives":   "Objectives",
		"repo":         "Repository",
		"no_repo":      "(no repository yet)",
		"no_commit":    "(no commit)",
		"hint":         "Hint %d/%d",
		"no_hints":     "No hints for this challenge: your turn!",
		"no_more":      "No more hints. The answer is in the previous lessons' recaps.",
		"key_hint":     "hint",
		"key_next":     "next",
		"key_menu":     "lessons",
		"key_reset":    "restart",
		"key_scroll":   "scroll",
		"key_quit":     "quit",
		"key_back":     "back to shell",
		"solved":       "✔ Lesson complete! +%d XP",
		"solved_again": "✔ Lesson complete!",
		"solved_bar":   "✔ Lesson complete · F2: next lesson",
		"recap_title":  "## ✔ Lesson complete\n\n",
		"recap_next":   "\n\n---\n\nPress **F2** to go to the next lesson.",
		"recap_last":   "\n\n---\n\nThat was the last available lesson. Well done! F3 to review a lesson.",
		"not_solved":   "Complete the objectives first (F1 for a hint).",
		"last":         "This is the last lesson: well done, you finished everything!",
		"locked":       "Locked lesson: complete the previous one first.",
		"preparing":    "Preparing the sandbox…",
		"reset":        "Lesson restarted: sandbox reset.",
		"menu_title":   "Lessons · ↑↓ select · Enter open · Esc close",
		"error":        "Error: %v",
		"more":         "↓ more (%d %%)",
	},
}

func tr(lang, key string) string {
	if s, ok := texts[lang][key]; ok {
		return s
	}
	return texts["fr"][key]
}
