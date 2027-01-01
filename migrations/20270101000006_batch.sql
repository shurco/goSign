-- Bulk send: a CSV file of people and the template that each of them gets. internal/batch makes the
-- documents, internal/queries/batch.go holds the queries.

-- +goose Up

CREATE TABLE batch (
  id uuid PRIMARY KEY,
  organization_id uuid NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
  template_id uuid REFERENCES template(id) ON DELETE SET NULL,
  created_by uuid REFERENCES "user"(id) ON DELETE SET NULL, -- empty for an API key
  file_name text NOT NULL,
  delimiter text NOT NULL, -- of the file, and of result.csv
  columns jsonb NOT NULL, -- the header of the file
  mapping jsonb NOT NULL DEFAULT '{}', -- target -> number of a column
  options jsonb NOT NULL DEFAULT '{}',
  form json, -- the form of the template as it was checked, every document of the batch gets it
  state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'checked', 'running', 'cancelled')),
  total int NOT NULL,
  started_by uuid REFERENCES "user"(id) ON DELETE SET NULL, -- who sends the documents
  started_key_id text NOT NULL DEFAULT '', -- the same for an API key
  started_ip text NOT NULL DEFAULT '', -- for the journals of the documents
  started_agent text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX batch_on_organization_created_at ON batch (organization_id, created_at DESC, id);

CREATE TABLE batch_row (
  batch_id uuid NOT NULL REFERENCES batch(id) ON DELETE CASCADE,
  row_no int NOT NULL, -- as a spreadsheet counts: the header is row 1
  data jsonb NOT NULL, -- the cells
  state text NOT NULL DEFAULT 'new' CHECK (state IN ('new', 'ready', 'invalid', 'sent', 'failed', 'cancelled')),
  -- Chosen together with the row, so that a repeated job makes no second document.
  document_id uuid NOT NULL DEFAULT gen_random_uuid(),
  errors jsonb NOT NULL DEFAULT '[]',
  PRIMARY KEY (batch_id, row_no)
);

-- +goose Down

DROP TABLE batch_row;
DROP TABLE batch;
