package queries

import "context"

// EmbedOrigins returns the sites that may show the signing pages of the organization in a frame,
// an empty list if it has named none.
func (q *OrganizationQueries) EmbedOrigins(ctx context.Context, orgID string) ([]string, error) {
	var origins []string
	err := q.QueryRow(ctx, `SELECT COALESCE(settings -> 'embed_origins', '[]') FROM organization WHERE id = $1`, orgID).Scan(&origins)
	return origins, err
}

// SetEmbedOrigins replaces the list and leaves the other settings of the organization.
func (q *OrganizationQueries) SetEmbedOrigins(ctx context.Context, orgID string, origins []string) error {
	_, err := q.Exec(ctx, `UPDATE organization SET settings = settings || jsonb_build_object('embed_origins', $2::jsonb) WHERE id = $1`, orgID, origins)
	return err
}
