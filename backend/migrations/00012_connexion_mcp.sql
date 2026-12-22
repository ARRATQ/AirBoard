-- Connexion d'assistants IA (serveur MCP) : interrupteur réglé par l'admin, applications
-- clientes enregistrées, codes d'autorisation (courte durée) et connexions accordées.
-- Codes et jetons ne sont conservés que sous forme d'empreinte SHA-256.

-- +goose Up
ALTER TABLE public.app_settings ADD COLUMN IF NOT EXISTS mcp_enabled boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS public.mcp_clients (
    id text PRIMARY KEY,
    name text NOT NULL,
    redirect_uris text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.mcp_auth_codes (
    code_hash text PRIMARY KEY,
    client_id text NOT NULL REFERENCES public.mcp_clients(id) ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    redirect_uri text NOT NULL,
    code_challenge text NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS public.mcp_connections (
    id bigserial PRIMARY KEY,
    client_id text NOT NULL REFERENCES public.mcp_clients(id) ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    access_hash text NOT NULL,
    access_expires_at timestamptz NOT NULL,
    refresh_hash text NOT NULL,
    refresh_expires_at timestamptz NOT NULL,
    previous_refresh_hash text NOT NULL DEFAULT '',
    refreshed_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_connections_access ON public.mcp_connections (access_hash);
CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_connections_refresh ON public.mcp_connections (refresh_hash);
CREATE INDEX IF NOT EXISTS idx_mcp_connections_previous ON public.mcp_connections (previous_refresh_hash);
CREATE INDEX IF NOT EXISTS idx_mcp_connections_client ON public.mcp_connections (client_id);
CREATE INDEX IF NOT EXISTS idx_mcp_connections_user ON public.mcp_connections (user_id);

-- +goose Down
DROP TABLE IF EXISTS public.mcp_connections;
DROP TABLE IF EXISTS public.mcp_auth_codes;
DROP TABLE IF EXISTS public.mcp_clients;
ALTER TABLE public.app_settings DROP COLUMN IF EXISTS mcp_enabled;
