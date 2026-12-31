package docform

// MethodSuffix behind the id of a signature field is the key of the way the signature was put: MethodDrawn,
// MethodTyped or MethodUpload.
const MethodSuffix = "_method"

// Attachment is the answer to a field of the type "file".
type Attachment struct{ FileID, Name, SHA256 string }

// Answer is the shape of the answer, as encoding/json decodes it.
func (a Attachment) Answer() map[string]any {
	return map[string]any{"file_id": a.FileID, "name": a.Name, "sha256": a.SHA256}
}

// AttachmentOf reads an answer to a file field. ok is false if it names no file.
func AttachmentOf(value any) (a Attachment, ok bool) {
	answer, _ := value.(map[string]any)
	a.FileID, _ = answer["file_id"].(string)
	a.Name, _ = answer["name"].(string)
	a.SHA256, _ = answer["sha256"].(string)
	return a, a.FileID != ""
}
