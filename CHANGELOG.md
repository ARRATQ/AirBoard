# Changelog

Tous les changements importants dans ce projet sont documentés dans ce fichier.

Le format est basé sur [Keep a Changelog](https://keepachangelog.com/en/1.0.0/) et ce projet suit [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [Unreleased]

### 🤖 AI Assistants (MCP Server)

- **AI assistants can connect to AirBoard** (Claude or any MCP client) at `<PUBLIC_URL>/mcp` to
  read, create, update and publish articles, events, polls and announcements. Off by default:
  enable it in Settings → Access & authentication.
- **Each person approves their own connection** on a consent page (OAuth 2.1 with PKCE). The
  assistant acts with that person's account and exact permissions; only accounts allowed to publish
  can connect, and it cannot delete anything.
- Administrators see the active connections and can disconnect them. Turning the setting off,
  disabling an account or excluding its email domain cuts access immediately or within a minute.
- Signing in with Google or Microsoft now returns to the page first requested.
- The backend now requires Go 1.25+ (the Docker image is updated).

### 🔒 Allowed Email Domains

- **Allowed email domains in Settings → Authentication** (comma-separated, `*.domain` for
  subdomains, stored in the database): only these domains can sign in or create an account, for
  every method: password, sign-up, Google, Microsoft and Authentik. Empty keeps the previous
  behaviour (any address). Saving a list that excludes your own address is refused.
- **Existing accounts outside the list are refused**, including sessions already open (within a
  minute) and token refreshes. At startup the server logs the active accounts it refuses and
  warns when no administrator has an allowed address.
- **Google addresses marked unverified are refused**, so a domain cannot be claimed without proof.
- **Authentik sign-in no longer re-enables an account an admin disabled.**
- `SIGNUP_ENABLED` is now passed to the backend by both Docker Compose files (it was ignored
  there, so sign-up stayed on unless turned off in Settings).

### ✨ Built-in Help

- **Help rebuilt and shown again** ("?" button at the bottom of the menu): 22 step-by-step guides
  in French, English, Spanish and Arabic, bundled with the app (`src/help/content/<lang>/`), so the
  help no longer depends on the `docs/` folder.
- **Targeted by role**: "For everyone" guides, one "Your permissions" guide per role permission
  (its text follows the permission's scope: whole site or own groups) and "Administration" guides
  for admins only.
- Opens on the guide for the current page; links inside a guide open the page and close the help.
  Mobile: a topic picker replaces the side list.

### ✨ Email Notifications

- **Emails follow the new design**: the five notification emails (news, new resource, event,
  announcement, chat message) use the portal's look: IBM Plex type, dark header strip with the
  section name, detail rows, buttons and links in the palette chosen in Settings → Appearance
  (built-in, custom colour or custom palette; button colour darkened when needed for readable
  white text). They adapt to dark mode in mail apps that support it, and to phone screens.
- **Announcements show their type** (Information, Warning, Success, Error) with its status colour,
  also in the subject line. New template variables: `{{.Accent}}`, `{{.Ink}}`, `{{.PortalURL}}`,
  and `{{.TypeLabel}}` / `{{.TypeColor}}` for announcements.
- **Automatic upgrade**: at startup, templates still identical to the old defaults switch to the new
  design. Templates edited by an admin are left untouched; reset them from Settings → Email to get
  the new design.
- **Fix: "Open the conversation" link** in chat emails led to a "page not found". `/chat` now opens
  the home page with the chat panel open (after sign-in if needed), including for emails already
  sent.

### ✨ Roles & Permissions

- **Custom roles** (Admin → Roles): the admin builds roles from a fixed permission catalogue
  (`resources.manage`, `news.manage`, `events.manage`, `polls.manage`, `comments.moderate`,
  `groups.manage`),
  each scoped to the whole site or to groups. A user can hold several roles; rights add up.
- **Groups chosen per assignment**: when giving a role to someone, the admin can pick the groups
  it applies to. With none chosen, it covers the person's own groups, except the default group.
- **Sub-group management** (`groups.manage`, page Admin → My groups): on their groups, a holder
  creates, renames and deletes sub-groups and picks their members among the members of those
  groups; the groups they cover stay unchanged. Whole site: every group. The default group and
  directory-linked groups stay admin-only.
- **Search-as-you-type pickers** replace long checkbox lists for groups and people (user form,
  role members, poll, news and event targeting).

### ✨ Groups & Directory

- **Sub-groups** (Admin → Groups): a group can have a parent group. Members of a sub-group
  also see content and resources targeted to the groups above it (not the reverse), and a role
  limited to a group also covers its sub-groups. Deleting a group moves its sub-groups up a level.
- **Groups linked to directory units**: from the directory structure, an admin links an existing
  group to a unit, or creates the groups of a unit and all its sub-units with the same hierarchy
  (an existing group with the same name is linked instead of duplicated). People assigned to a
  unit, interims included, whose record is linked to an account join its group; when they move,
  the group follows. Members added by hand are never removed. A record without an account is
  linked to the account with the same email. Directory groups show as locked in the user form
  (migration `00010`).

### 💥 Breaking Changes

- The `editor` account role and **group admins** are gone. Migrations convert them: former
  editors get an « Éditeur » role, former group admins an « Éditeur de groupe » role limited to
  their groups (migrations `00005`–`00009`).

### 🐛 Bug Fixes

- **Deleting a resource category** no longer fails (500) when one of its resources was already
  clicked, favourited or commented: clicks, favourites and comments are deleted with it, in one
  transaction.
- A person who manages news, events or polls only for their groups can no longer publish
  site-wide content: every article, event and poll they write targets at least one of their
  groups (checked by the server and the forms; no more public events for them).

### 🔧 Changes

- The in-app help drawer is hidden for now: its pages (`docs/`, outside the repository) are
  incomplete and still describe group admins.

---

## [2.0.1] - 2026-02-25

### ✨ Enhancements

#### **Rich Text Editor — Image Controls**
- Image alignment buttons (left / center / right) in the floating toolbar
- Alignment persisted as `data-align` attribute and rendered correctly in article view
- Default alignment is centered; left/right use float for text wrapping

#### **Rich Text Editor — Table Column Resizing**
- Fixed column resize not visible in editor: switched to `table-layout: fixed` so Tiptap's `<colgroup>` widths are respected
- Added `word-break: break-word` to prevent content from forcing columns wider
- Same `table-layout: fixed` applied in `TiptapRenderer` for consistent rendering after save

#### **Rich Text Editor — Toolbar Dropdowns**
- Fixed table/callout/color menus being clipped by the editor frame
- Moved `overflow-y: auto` + `max-height` from the root editor wrapper to only the content zone
- Toolbar now uses `flex-shrink: 0` instead of `position: sticky` — always visible, never clips dropdowns

### 🐛 Bug Fixes

- **Dropdown clipping**: Table, callout and color pickers no longer get cut off by the editor's overflow boundary
- **Table resize not rendering**: Column widths now update visually in real time when dragging resize handles

---

## [2.0.0] - 2026-02-20

### 🎉 Major Features

#### **Gamification System**
- User levels and XP progression system
- Achievement badges with milestone tracking
- Global and category-based leaderboards
- XP earning from multiple actions (login, views, reactions, comments, polls)
- Dashboard widget showing personal stats and achievements
- Achievement notifications and history tracking

#### **Suggestion Box System**
- Community-driven feature request and idea submission
- Category-based organization (Feature, Bug, Improvement, Other)
- Voting system with upvote/downvote
- Comment threads on suggestions
- Admin workflow (Pending → Approved → Implemented)
- Status tracking and user notifications
- Export suggestions for analysis

#### **Global Search System**
- Full-text search across all content types (apps, articles, announcements, FAQs)
- Advanced filtering (by type, category, tags, date range)
- Instant results with keyword highlighting
- Permission-aware search (respects user access)
- Multi-language support with typo tolerance
- Search history and popular searches
- Performance optimizations with indexing and caching

### ✨ Enhancements

#### **News Types Management** (Security & Quality)
- New `/admin/news-types` management page
- SQL injection prevention (ID parameter validation)
- Input validation (max length, format checks)
- Automatic slug generation with collision detection
- Database index on `news.type` for performance
- Foreign key support (`NewsTypeID`) for referential integrity
- Better error messages (409 Conflict on duplicate names)
- Slug uniqueness handling with numeric suffixes

#### **News Display Improvements**
- News articles now grouped by type on home page
- Each type has its own branded widget with color and icon
- "View All" link per type for filtering to News Center
- Better UX with visual hierarchy of content types
- Fix: i18n now uses type names from database (no more broken keys for custom types)
- Fix: Removed double navigation on article click

#### **Frontend Store Management**
- News types store now properly refreshed after mutations
- Newly created types appear immediately without page reload
- Improved state synchronization

#### **Database & Model**
- Added `NewsTypeID` foreign key to `News` model
- Backward compatible with existing `Type` string field
- `NewsType` model with soft deletes and indexed slugs
- Proper constraint handling on cascade operations
- `NewsTypeRequest` with strict validation (max 100 chars, min/max ranges)

### 🐛 Bug Fixes

- **SQL Injection Risk**: All ID parameters now validated before database queries
- **Double Navigation**: NewsCard component no longer navigates + emits event
- **Stale Cache**: News types store properly invalidated on mutations
- **Count Query Error**: DeleteNewsType now checks Count() return error
- **Unique Constraint**: Better error handling for duplicate type names
- **Missing Validation**: Input validation on NewsType fields (name, icon, color, order)

### 🔒 Security Improvements

- ID parameter validation in all news_types handlers
- Input sanitization on NewsType creation/update
- CSS injection protection (color field validation)
- SQL injection prevention with parameterized queries
- Proper constraint violation handling

### 📚 Documentation

- Added comprehensive feature descriptions in README.md
- Version bump to 2.0.0 in package.json and README
- This CHANGELOG documenting all changes

### 🔄 Dependencies

No breaking changes to dependencies.

---

## [1.6.1] - 2025-12-15

### ✨ Features
- In-app notifications system
- Notification types and priority levels
- Notification center with filtering
- Dashboard notification widget

### 🐛 Bug Fixes
- Fixed notification timing issues
- Improved notification rendering performance

---

## [1.6.0] - 2025-12-01

### ✨ Features
- Announcement system with dynamic banners
- Support for multiple announcement types
- Scheduled announcements with validity periods
- Admin announcement management

---

## [1.5.0] - 2025-11-15

### ✨ Features
- Polls and surveys system
- Interactive voting interface
- Result visualization and analytics
- Poll integration with news articles

---

## [1.4.0] - 2025-10-01

### ✨ Features
- Group Admin role for delegated management
- Private application groups
- Group Admin endpoints and permissions
- Group management dashboard

### 🐛 Bug Fixes
- Fixed permission checks in group operations

---

## [1.3.0] - 2025-09-01

### ✨ Features
- Advanced news analytics
- Article view tracking per user
- Reaction statistics
- Analytics dashboard

---

## [1.2.0] - 2025-08-15

### ✨ Features
- News Hub with Tiptap rich editor
- Article categories and tags
- Reaction system (👍, ❤️, 🎉)
- Display modes (grid, list, table)

---

## [1.1.0] - 2025-07-01

### ✨ Features
- User management system
- Group management
- Role-based access control
- User favorites

### 🐛 Bug Fixes
- Fixed middleware authentication chain

---

## [1.0.0] - 2025-06-01

### ✨ Initial Release Features
- Dual authentication (classic + SSO)
- Application portal with icons and colors
- User dashboard with favorites
- Group-based access control
- Multi-language support (fr, en, es, ar)
- SSO integration with Authentik
- Docker-ready deployment
- Health checks and monitoring

---

## Format Guide

- `🎉` = Major Feature
- `✨` = Enhancement/Feature
- `🐛` = Bug Fix
- `🔒` = Security
- `📚` = Documentation
- `🔄` = Dependencies
- `⚡` = Performance

For questions or contributions, see [CONTRIBUTING.md](CONTRIBUTING.md) or open an issue on GitHub.
