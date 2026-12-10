-- Domaines e-mail autorisés à se connecter et à créer un compte, réglés par l'admin
-- (Paramètres de l'application). Liste séparée par des virgules ; vide : toute adresse.

-- +goose Up
ALTER TABLE public.app_settings ADD COLUMN IF NOT EXISTS allowed_email_domains text DEFAULT '';

-- +goose Down
ALTER TABLE public.app_settings DROP COLUMN IF EXISTS allowed_email_domains;
