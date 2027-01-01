#!/usr/bin/env bash
# Seals files with pkg/pdf/sign and has EU DSS check them: the PAdES level of each one, and that a file
# whose signed bytes were changed fails. Needs docker, go, curl and jq. The first build takes many minutes.
#
# Usage: ./scripts/dss/run.sh

set -euo pipefail

dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "${dir}/../.." && pwd)"
name="firmisto-dss"
# A change of the Dockerfile gives another tag, so an old image is not taken for the new one.
image="firmisto-dss:$(git hash-object "${dir}/Dockerfile")"
work="$(mktemp -d)"
created=""

cleanup() {
  if [ -n "${created}" ]; then docker rm -f "${name}" >/dev/null; fi
  rm -rf "${work}"
}
trap cleanup EXIT

(cd "${root}" && FIRMISTO_DSS_DIR="${work}" go test -count=1 -run '^TestSeal_FilesForDSS$' ./pkg/pdf/sign)

docker image inspect "${image}" >/dev/null 2>&1 || docker build -t "${image}" "${dir}"
docker create --name "${name}" -p 127.0.0.1::8080 "${image}" >/dev/null # fails if the name is taken
created=1
docker start "${name}" >/dev/null
url="http://$(docker port "${name}" 8080/tcp | head -n 1)/services/rest/validation/validateSignature"

echo "Waiting for DSS"
code="000"
for _ in $(seq 180); do
  code="$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "${url}" || true)"
  [ "${code}" = "000" ] || break
  [ "$(docker inspect -f '{{.State.Running}}' "${name}")" = "true" ] || break
  sleep 5
done
if [ "${code}" = "000" ]; then
  docker logs --tail 100 "${name}"
  echo "DSS did not start" >&2
  exit 1
fi

# validate prints "format indication subindication" of the signatures of a file. The names in the answer
# are compared without their case, and both spellings of an indication count.
validate() {
  base64 <"$1" | tr -d '\n' |
    jq -Rs --arg name "$(basename "$1")" '{signedDocument: {bytes: ., name: $name}}' |
    curl -sS --fail --max-time 300 -H 'Content-Type: application/json' --data-binary @- "${url}" |
    jq -r 'walk(if type == "object" then with_entries(.key |= ascii_downcase) else . end)
      | [.simplereport.signatureortimestamporevidencerecord[].signature | select(. != null)
         | "\(.signatureformat) \(.indication) \(.subindication)"]
      | join(", ") | gsub("_"; "-")'
}

failed=0
expect() { # file, pattern
  local got
  got="$(validate "${work}/$1")"
  echo "$1: ${got}"
  # shellcheck disable=SC2254 # the pattern has wildcards
  case "${got}" in
  $2) ;;
  *)
    echo "  want: $2" >&2
    failed=1
    ;;
  esac
}

# No list of DSS has our own root, so it cannot say more than this about a good file.
unknown="INDETERMINATE NO-CERTIFICATE-CHAIN-FOUND"
expect b-b.pdf "PAdES-BASELINE-B ${unknown}"
expect letter.pdf "PAdES-BASELINE-B ${unknown}"
expect cyrillic.pdf "PAdES-BASELINE-B ${unknown}"
expect b-t.pdf "PAdES-BASELINE-T ${unknown}"
expect broken.pdf "* TOTAL-FAILED *"
exit "${failed}"
