package main

// @title Firmisto API
// @version 1.0
// @description API for Firmisto digital document signing platform
// @description
// @description Every route needs an API key in X-API-Key or an access token in "Authorization: Bearer".
// @description An answer in JSON is {"success", "message", "data"}. An error has success false and a code, and can be
// @description 401, 403 or 429 on every route. A 429 has Retry-After. An API key has a role, viewer, member or admin.
// @description A list has data {"items", "next_cursor"} and takes limit (at most 100) and cursor.

// @contact.name Firmisto Support
// @contact.email support@firmisto.local

// @license.name AGPL-3.0-only
// @license.url https://www.gnu.org/licenses/agpl-3.0.html

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Access token in the form: Bearer {token}

// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-API-Key
// @description API key for service authentication

// @security BearerAuth
// @security ApiKeyAuth

// @tag.name Documents
// @tag.description Documents for signing and their signers

// @tag.name Batches
// @tag.description One template sent to the people of a CSV file

// @tag.name Templates
// @tag.description Templates of documents and their folders

// @tag.name Webhooks
// @tag.description Calls to your server about documents

// @tag.name Exports
// @tag.description The whole archive of the organization in one ZIP file

// @tag.name Files
// @tag.description Pictures of pages and files that signers have attached
