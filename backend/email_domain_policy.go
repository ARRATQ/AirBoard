package main

import (
	"log"
	"strings"

	"airboard/config"
	"airboard/models"

	"gorm.io/gorm"
)

// logEmailDomainPolicy annonce au démarrage la restriction ALLOWED_EMAIL_DOMAINS :
// comptes actifs hors domaine (bloqués dès maintenant) et absence d'admin autorisé.
func logEmailDomainPolicy(db *gorm.DB, sec config.SecurityConfig) {
	if !sec.EmailDomainRestricted() {
		log.Printf("⚠️ ALLOWED_EMAIL_DOMAINS est vide : toute adresse e-mail peut se connecter ou créer un compte")
		return
	}
	log.Printf("🔒 Connexion limitée aux domaines e-mail : %s", strings.Join(sec.AllowedEmailDomains, ", "))

	var users []models.User
	if err := db.Select("id", "email", "role").Where("is_active = ?", true).Find(&users).Error; err != nil {
		log.Printf("⚠️ Vérification des comptes hors domaine impossible : %v", err)
		return
	}

	adminAllowed := false
	var refused []string
	for _, u := range users {
		if sec.EmailDomainAllowed(u.Email) {
			if u.Role == "admin" {
				adminAllowed = true
			}
			continue
		}
		refused = append(refused, u.Email)
	}
	if len(refused) > 0 {
		const shown = 20
		list := refused
		if len(list) > shown {
			list = list[:shown]
		}
		log.Printf("🔒 %d compte(s) actif(s) hors domaine autorisé, désormais refusé(s) : %s", len(refused), strings.Join(list, ", "))
	}
	if !adminAllowed {
		log.Printf("⚠️ Aucun administrateur actif n'a une adresse dans ALLOWED_EMAIL_DOMAINS : " +
			"plus aucun admin ne pourra se connecter. Ajoutez son domaine ou changez son adresse en base.")
	}
}
