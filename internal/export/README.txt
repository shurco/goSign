This archive has the documents and templates of one organization, as Firmisto had them.

index.csv                 one line for every document
YEAR/MONTH/NAME_ID/       one document, by the month of its creation
  signed.pdf              the finished file, only for a document that everybody has signed
  page-001.pdf ...        without a finished file: the pages, one PDF file for each page, not filled in
  events.json             the journal: a chain of hashes
  fields.json             the signers, the fields, the answers and the metadata
  attachments/            the files that signers have attached
templates/NAME_ID/        one template: its form and its pages, one PDF file for each page
SHA256SUMS                the checksum of every other file

CHECK THE ARCHIVE
Run in the folder where you have unpacked it.

Linux:    sha256sum -c SHA256SUMS
macOS:    shasum -a 256 -c SHA256SUMS

CHECK THE SIGNATURE OF A PDF FILE
pdfsig is a part of poppler-utils.

    pdfsig "YEAR/MONTH/NAME_ID/signed.pdf"

CHECK A JOURNAL
The hash of an event is SHA-256 over the bytes of prev_hash and the text of body, and the prev_hash of an
event is the hash of the one before it. For the first event (jq, xxd and sha256sum or shasum -a 256):

    (jq -r '.events[0].prev_hash' events.json | xxd -r -p; jq -j '.events[0].body' events.json) | sha256sum

The result is .events[0].hash. The event document.sealed has in its body the checksum of signed.pdf.
