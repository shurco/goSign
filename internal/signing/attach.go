package signing

import (
	"cmp"
	"context"
	"encoding/hex"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	// MaxAttachment is the largest file that a signer may attach, in bytes.
	MaxAttachment  = 10 << 20
	maxAttachments = 5   // of one signer
	maxFileName    = 200 // characters
)

var (
	// attachmentTypes are told apart by the content of a file, never by its name. A name ends with one of
	// the extensions of its type, so that the sender does not open a file as something else.
	attachmentTypes = map[string][]string{
		"application/pdf": {".pdf"}, "image/jpeg": {".jpg", ".jpeg"}, "image/png": {".png"},
	}
	errFieldNotFound = webutil.NewError(http.StatusNotFound, webutil.CodeNotFound, "Field not found")
)

// AttachedFile is a file of a signer as the API shows it.
type AttachedFile struct {
	FileID  string `json:"file_id"`
	FieldID string `json:"field_id"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
}

// Attached is how the API shows a stored file.
func Attached(f files.File) AttachedFile {
	return AttachedFile{FileID: f.ID, FieldID: f.FieldID, Name: f.Name, Size: f.Size, SHA256: hex.EncodeToString(f.SHA256)}
}

// Attach keeps a file of the signer for one of their fields of the type "file", in the place of the file that
// the field had. It does not answer the field: the signer sends the id of the file with the other answers.
func (s *Service) Attach(ctx context.Context, token, fieldID, name string, data []byte) (files.File, error) {
	kind := http.DetectContentType(data)
	var stored files.File
	var gone []files.File
	err := s.act(ctx, token, Meta{}, func(tx pgx.Tx, doc *Document, signer *Signer, _ entry) error {
		if !slices.ContainsFunc(doc.Form.Fields, func(f docform.Field) bool {
			return f.ID == fieldID && f.RoleID == signer.RoleID && f.Type == docform.TypeFile && !f.ReadOnly
		}) {
			return errFieldNotFound
		}
		refuse := func(why string) error {
			return fieldsInvalid("The file is not accepted", map[string]string{fieldID: why})
		}
		extensions := attachmentTypes[kind]
		if extensions == nil {
			return refuse("Only PDF, JPEG and PNG files are accepted")
		}

		rows := queries.NewFileQueries(tx)
		had, err := rows.Attachments(ctx, doc.OrganizationID, signer.ID)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(had, func(f files.File) bool { return f.FieldID == fieldID }); i >= 0 {
			old, err := rows.DeleteFile(ctx, doc.OrganizationID, had[i].ID)
			if err != nil {
				return err
			}
			gone = []files.File{old}
		}

		// ponytail: the document stays locked while the bytes are written, so that a refused request writes
		// nothing. Write before the lock if signers at the same time wait for each other.
		// This is the last step: a file whose commit fails stays without a row, which does no harm.
		stored, err = s.opts.Files.Put(ctx, tx, files.In{
			OrgID: doc.OrganizationID, Kind: files.KindAttachment, MIME: kind, Data: data,
			SignerID: signer.ID, FieldID: fieldID, Name: cleanFileName(name, extensions),
		})
		return err
	})
	if err != nil {
		return files.File{}, err
	}
	s.discard(ctx, gone)
	return stored, nil
}

// checkUploads finds the signers that a form asks for more files than a signer may attach: they could never
// sign. A field has one file, so this is the only place that counts them.
func checkUploads(form docform.Form) []docform.Problem {
	var problems []docform.Problem
	uploads := map[string]int{} // by role
	for _, field := range form.Fields {
		if field.Type != docform.TypeFile || field.ReadOnly {
			continue
		}
		if uploads[field.RoleID]++; uploads[field.RoleID] == maxAttachments+1 {
			problems = append(problems, docform.Problem{FieldID: field.ID, Message: fmt.Sprintf(
				"One signer cannot attach more than %d files", maxAttachments)})
		}
	}
	return problems
}

// cleanFileName makes the name of a file fit for the database, the journal and the page of signatures. It
// ends with one of the extensions, the first one if the name has none of them.
func cleanFileName(name string, extensions []string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, "")))
	name = cmp.Or(name, "file")
	if !slices.Contains(extensions, strings.ToLower(path.Ext(name))) {
		name += extensions[0]
	}
	if runes := []rune(name); len(runes) > maxFileName {
		name = string(runes[len(runes)-maxFileName:]) // the end has the extension
	}
	return name
}

// discard deletes the bytes of files whose rows are gone. The change is stored, so a failure is only logged.
func (s *Service) discard(ctx context.Context, gone []files.File) {
	for _, f := range gone {
		if err := s.opts.Files.Discard(ctx, f); err != nil {
			logging.Log.Error().Err(err).Str("file_id", f.ID).Msg("The bytes of a removed attachment stay in the storage")
		}
	}
}

// checkFiles puts into the answers what the server knows about the attached files: the signer only says which
// file it is. A file that this signer has not attached to this field is a fault.
func checkFiles(ctx context.Context, tx pgx.Tx, doc *Document, signer *Signer, answers map[string]any) (map[string]string, error) {
	had, err := queries.NewFileQueries(tx).Attachments(ctx, doc.OrganizationID, signer.ID)
	if err != nil {
		return nil, err
	}
	faults := map[string]string{}
	for _, field := range doc.Form.Fields {
		given, ok := docform.AttachmentOf(answers[field.ID])
		if field.Type != docform.TypeFile || field.ReadOnly || !ok {
			continue
		}
		i := slices.IndexFunc(had, func(f files.File) bool { return f.FieldID == field.ID && f.ID == given.FileID })
		if i < 0 {
			faults[field.ID] = "Attach the file again"
			continue
		}
		answers[field.ID] = docform.Attachment{FileID: had[i].ID, Name: had[i].Name, SHA256: hex.EncodeToString(had[i].SHA256)}.Answer()
	}
	return faults, nil
}
