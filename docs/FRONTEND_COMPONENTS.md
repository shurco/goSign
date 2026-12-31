# Frontend Component Architecture

**Last Updated**: 2026-07-28

## Overview

The goSign frontend lives in `web/private/` and uses Svelte 5 (runes), SvelteKit 2 (static SPA, `ssr = false`), TypeScript, and Tailwind CSS v4. The component library follows three layers: UI primitives, common composites, and domain-specific components.

## Component Structure

```
web/private/src/lib/components/
├── ui/                    # 16 primitive UI components
├── common/                # 4 generic composite components
├── field/                 # Field-specific components
├── template/              # Document template components
├── teams/                 # Organizations and members
└── SvgIcon.svelte         # Inline SVG icon loader
```

## UI Layer (Primitives)

Located in `web/private/src/lib/components/ui/`.

### Form Components
- **Input** - Text input with type support, error state, and optional password visibility toggle
- **Checkbox** - Selection with consistent styling
- **Select** - Dropdown with options
- **FormControl** - Form field wrapper with label and validation

### Action Components
- **Button** - Primary action component with variants and loading state
- **ButtonGroup** - Grouped buttons
- **Badge** - Status indicators and labels

### Layout Components
- **Card** - Content container with header/footer
- **Modal** - Dialog with overlay
- **Table** - Data table with sorting
- **Pagination** - Navigation between pages

### Feedback Components
- **Alert** - Notifications and messages
- **LoadingSpinner** - Loading state indicator

### Data Display
- **Label** - Text labels with consistent styling

All UI components follow consistent design principles:
- **Variants**: `primary`, `success`, `warning`, `error`, `ghost`, `info`
- **Sizes**: `sm`, `md` (default), `lg`
- **TypeScript**: Full type safety with typed props
- **Accessibility**: ARIA labels and keyboard navigation

## Common Layer (Composites)

Located in `web/private/src/lib/components/common/`.

### ResourceTable

Universal table with search, sorting, pagination, bulk selection, and custom cell rendering via snippets.

**Usage**:
```svelte
<ResourceTable data={submissions} {columns} searchable selectable onEdit={handleEdit}>
  {#snippet cellStatus({ value })}
    <Badge variant={getStatusVariant(value)}>{value}</Badge>
  {/snippet}
</ResourceTable>
```

### FormModal

Universal modal for forms: built-in state management, validation, close on outside click/ESC, loading state during submission.

## Composables

Located in `web/private/src/lib/composables/` (`.svelte.ts` modules using runes).

- **useCurrentUser** - The user, the current organization with the role in it, and the rights on the server, from `/users/me`. All components share it. Exposes `profile`, `userData`, `organization`, `canCreate`, `loadUserData`, `keep`.
- **ui** - Shared UI actions (dropdowns, click-outside, etc.).

## Domain Layer

### Field Components (`components/field/`)

- **Field** - Individual field wrapper with drag-and-drop
- **Type** - Field type selector
- **Submitter** - Submitter assignment
- **List** - Field list with grouping
- **Contenteditable** - Inline text editing
- **ConditionBuilder** - Visual editor for conditional field logic
- **SigningModeSelector** - Signing mode (Parallel / Sequential) with i18n; optional `hideOrderList` to control order via parent

### Signing Page (`lib/portal/`)

The public page of one signer, `/s/:token`: one question per screen.
- **Portal** - The page; it takes `token` and `onevent`
- **inputs/** - The input of each field type; **SignaturePad** draws, types or uploads a signature
- **DocumentView** - The pages with the answers on them
- **Review / Decline / Ending** - "All correct?" with the consent, the refusal, the last screens
- `lib/editor/rules.ts` - The rules of fields, the same as `internal/docform/rules.go`

### Template Components (`components/template/`)

- **Document** - Complete document viewer
- **Page** - Single page renderer
- **Area** - Field placement area with drag-and-drop
- **Preview** - Document preview mode

### Team Components (`components/teams/`)

The screens `/organizations` and `/organizations/:id`.

- **OrganizationRow / OrganizationForm** - One organization of the list, and the form that creates it or changes it in its place
- **MemberRow / InvitationRow / PeopleList** - Rows of members and invitations with what the role of the reader allows
- **InviteForm** - Invitations to several addresses with one role; refused addresses stay in the field
- **QuitOrganization** - Leaving and deleting the organization
- `rights.ts` - What each role is offered; `removals.ts` - Removed rows stay hidden while the undo bar counts down

## Design Principles

### KISS (Keep It Simple, Stupid)
- Simple API with reasonable defaults, minimal required props
- One component = one purpose

### DRY (Don't Repeat Yourself)
- Unified search/sort/pagination logic in ResourceTable
- Consistent variant/size system

### Composition Over Configuration
- Customization through snippets (Svelte 5), not prop explosions

### Type Safety
- Typed props for all components, discriminated unions for variants

## Usage Examples

### Settings Page
```svelte
<Card>
  <FormControl label={t("settings.emailProvider")}>
    <Select bind:value={config.provider} options={providers} />
  </FormControl>
</Card>
```

### Routing

Pages live in `web/private/src/lib/pages/` as plain components; `web/private/src/routes/` contains thin SvelteKit wrappers that import them. Route params come from `$app/state`.

## Testing

Unit tests live next to the code in `__tests__/` directories and run with Vitest (`bun run test`):
- `editor/rules.spec.ts`
- `i18n/__tests__/i18n.spec.ts`

Type checking: `bun run check` (svelte-check). Linting: `bun run lint` (Prettier + ESLint).
