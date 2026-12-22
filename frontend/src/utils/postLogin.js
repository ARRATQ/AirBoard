// Page à ouvrir après une connexion par Google ou Microsoft : le détour par leur site perd le
// paramètre ?redirect= de la page de connexion, on le garde donc dans l'onglet.

const KEY = 'post_login_redirect'

/** Chemin interne à l'application, jamais un autre site. */
const isInternal = (path) => typeof path === 'string' && /^\/(?![/\\])/.test(path)

export function rememberRedirect(path) {
  if (isInternal(path)) sessionStorage.setItem(KEY, path)
  else sessionStorage.removeItem(KEY)
}

/** Renvoie la page mémorisée (une seule fois), sinon l'accueil. */
export function takeRedirect() {
  const path = sessionStorage.getItem(KEY)
  sessionStorage.removeItem(KEY)
  return isInternal(path) ? path : '/home'
}
