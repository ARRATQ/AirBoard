package main

import (
	"context"
	"log"
	"strings"

	"airboard/emaildomain"
	"airboard/models"

	"gorm.io/gorm"
)

// logEmailDomainPolicy annonce au démarrage la restriction des domaines e-mail (réglée dans
// Paramètres de l'application) : comptes actifs hors domaine et absence d'admin autorisé.
func logEmailDomainPolicy(db *gorm.DB) {
	domains, err := emaildomain.NewPolicy(db).Domains(context.Background())
	if err != nil {
		log.Printf("⚠️ %v", err)
		return
	}
	if len(domains) == 0 {
		log.Printf("⚠️ Aucun domaine e-mail autorisé n'est réglé (Paramètres de l'application) : " +
			"toute adresse peut se connecter ou créer un compte")
		return
	}
	log.Printf("🔒 Connexion limitée aux domaines e-mail : %s", strings.Join(domains, ", "))

	var users []models.User
	if err := db.Select("id", "email", "role").Where("is_active = ?", true).Find(&users).Error; err != nil {
		log.Printf("⚠️ Vérification des comptes hors domaine impossible : %v", err)
		return
	}

	adminAllowed := false
	var refused []string
	for _, u := range users {
		if emaildomain.Match(domains, u.Email) {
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
		log.Printf("🔒 %d compte(s) actif(s) hors domaine autorisé, refusé(s) : %s", len(refused), strings.Join(list, ", "))
	}
	if !adminAllowed {
		log.Printf("⚠️ Aucun administrateur actif n'a une adresse dans les domaines autorisés : " +
			"plus aucun admin ne peut se connecter. Videz app_settings.allowed_email_domains en base " +
			"ou changez l'adresse d'un admin.")
	}
}
