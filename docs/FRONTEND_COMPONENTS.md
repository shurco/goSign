# Frontend Component Architecture

**Last Updated**: 2026-12-31

## Overview

The Firmisto frontend lives in `web/private/` and uses Svelte 5 (runes), SvelteKit 2 (static SPA, `ssr = false`), TypeScript and Vite. It has no CSS framework and no component library: every component styles itself.

## Structure

```
web/private/src/
├── routes/        # Pages: (app) is the cabinet, (blank) sign-in, invitation and signing, (main) redirects /
└── lib/
    ├── ui/            # Primitives, design tokens and icons
    ├── components/    # auth, documents, settings, shell, teams, templates, verify
    ├── editor/        # The template editor
    ├── portal/        # The signing page
    ├── composables/   # Shared state in .svelte.ts modules
    ├── services/      # Calls of the API
    ├── i18n/          # Interface texts, one file per language
    ├── models/        # Types generated from the Go models by scripts/models
    └── utils/
```

## UI primitives (`lib/ui/`)

- **Button** - `main`, `small` or `link`; with `href` it is a link that looks like a button, `busy` blocks a second press
- **Field** - A label with its input, select or textarea and the error
- **Choice** - Segments for a setting, tags for a filter of a list
- **FileDrop** - A zone that takes a file by drop or click
- **Dialog** - A modal window with a confirm and a cancel button
- **FindLine** - Search and order of a list in one line
- **Band** - A band of colour for a state; words next to it say the same
- **InkLine** - The line of signatures of a document; `ink.ts` draws it
- **Swipe** - A pull to the right along a row that runs its main action on a phone
- **Dock** - The sections of the application at the bottom of a phone
- **ToastBar** - Messages and changes that can still be undone, with `toast.svelte.ts`
- **Icon** - An SVG of `ui/icons/` by its file name: `<Icon name="copy" size={20} />`

## Styles

`ui/base.css` is imported once by the root layout. It loads `tokens.css` (colours, type and space), `reset.css` (the browser defaults) and the fonts. A component takes its values from the tokens and keeps its rules in its own `<style>` block. There are no utility classes.

## Composables (`lib/composables/`)

- **useCurrentUser** - The user, the current organization with the role in it, and the rights on the server, from `/users/me`. All components share it. Exposes `profile`, `userData`, `organization`, `loadUserData`, `keep`. What the user may do comes from `can(action)` in `lib/utils/can.ts`, which reads `permissions` of the profile.
- **useShell** - What a screen asks of the frame around it, for example the colour of the band and the main button.

## Send Page (`components/documents/`)

`/documents/new` starts from `?template=`, `?draft=` or `?from=<document>`.
- **SendForm** - The page: signers, order, document, deadline; it saves the draft by itself with `lib/editor/autosave.svelte.ts`
- **SignerCard / DocumentPicker / SendActions** - One signer, the choice of a document, the errors and the buttons
- `send.ts` - What stops the sending and what the server gets; `send-source.ts` - Where the page starts from; `sending.svelte.ts` - The draft and the sending

## Signing Page (`lib/portal/`)

The public page of one signer, `/s/:token`: one question per screen.
- **Portal** - The page; it takes `token` and `onevent`
- **inputs/** - The input of each field type; **SignaturePad** draws, types or uploads a signature
- **DocumentView** - The pages with the answers on them
- **Review / Decline / Ending** - "All correct?" with the consent, the refusal, the last screens
- `lib/editor/rules.ts` - The rules of fields, the same as `internal/docform/rules.go`

## Template editor (`lib/editor/`)

The screens `/templates/:id/edit` and `/templates/:id/view`. `TemplateEditor.svelte` and `TemplateView.svelte` are the screens; `state.svelte.ts` runs every change as a command from `commands/`; `autosave.svelte.ts` writes the form; `types/` has the settings of the field types.

## Team Components (`components/teams/`)

The screens `/organizations` and `/organizations/:id`.

- **OrganizationRow / OrganizationForm** - One organization of the list, and the form that creates it or changes it in its place
- **MemberRow / InvitationRow / PeopleList** - Rows of members and invitations with what the role of the reader allows
- **InviteForm** - Invitations to several addresses with one role; refused addresses stay in the field
- **QuitOrganization** - Leaving and deleting the organization
- `rights.ts` - What each role is offered; `removals.ts` - Removed rows stay hidden while the undo bar counts down

## Testing

Unit tests live next to the code in `__tests__/` directories and run with Vitest (`bun run test`):
- `lib/editor/rules.spec.ts`
- `lib/i18n/__tests__/i18n.spec.ts`

Type checking: `bun run check` (svelte-check). Linting: `bun run lint` (Prettier + ESLint).
