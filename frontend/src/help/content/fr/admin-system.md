# Paramètres et suivi

## Vue d'ensemble

[Vue d'ensemble](/admin) résume l'activité : **Chiffres clés** et éléments **À traiter**.

## Réglages

[Réglages](/admin/settings) personnalise le portail :

- **Général** : nom et icône de l'application, titres et messages d'accueil, nombre d'articles du fil d'actualités, image du bandeau d'accueil (thème clair et sombre) ;
- **Messages dynamiques** : les messages qui défilent dans le bandeau d'accueil ;
- **Accès et authentification** : ouvrir ou non l'inscription, et choisir le **groupe par défaut** des nouveaux comptes ;
- **Apparence** : les palettes de couleurs du portail ;
- **Zone de danger** : réinitialisation de la base. À n'utiliser qu'en connaissance de cause : elle efface les données.

## Assistants IA

Dans **Accès et authentification**, **Autoriser la connexion d'assistants IA** permet à Claude, ou à un autre assistant compatible MCP, de publier des articles, événements, sondages et annonces.

1. Activez l'option et enregistrez.
2. Copiez l'adresse affichée et ajoutez-la dans l'assistant comme connecteur personnalisé.
3. Connectez-vous à AirBoard et cliquez sur **Autoriser**.

L'assistant a les mêmes droits que la personne qui l'a autorisé, publie sous son nom et ne peut rien supprimer. **Déconnecter** retire l'accès aussitôt.

## Connexion OAuth

[Connexion OAuth](/admin/oauth) configure la connexion par Microsoft ou Google :

1. Cliquez sur **Configurer** pour le fournisseur.
2. Collez l'**ID client** et le **Secret client** obtenus dans la console du fournisseur.
3. Copiez l'**URI de redirection** dans cette console.
4. Cochez **Activer ce fournisseur OAuth** : son bouton apparaît sur la page de connexion.

## E-mail

[E-mail](/admin/email) règle l'envoi des notifications : serveur d'envoi, **Templates d'email** et **Historique des envois**.

## Statistiques et rapports

- [Statistiques](/admin/analytics) : clics sur les ressources, utilisateurs uniques, heures de pointe, ressources les plus utilisées. **Exporter les données** télécharge les chiffres.
- [Rapports](/admin/reports) : activité par rôle, par groupe et par utilisateur (lectures, votes, publications, top contributeurs).

## Chatbots

[Chatbots](/admin/chatbots) ajoute des assistants au portail : **Nouveau chatbot**, puis le **Nom** et l'**URL du webhook n8n**. **Activer** / **Désactiver** les montre ou les cache aux utilisateurs.

> **Bon à savoir** : ne collez jamais un secret (mot de passe, secret client) ailleurs que dans son champ prévu.
