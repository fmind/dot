#!/usr/bin/env bash
# Docs: https://docs.cloud.google.com/run/docs/authenticating/service-to-service
# Verify a private Cloud Run candidate URL on /health and /ready using curl.
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

usage() {
  printf 'usage: probe-candidate.sh [--check-unauth] [--audience URL] [--token-stdin | --impersonate-service-account SA] <candidate-url>\n' >&2
  exit 2
}

check_unauth=0
audience=""
token_stdin=0
impersonate_sa=""
candidate_url=""

while [ "$#" -gt 0 ]; do
  case "$1" in
  --check-unauth)
    check_unauth=1
    shift
    ;;
  --audience)
    [ "$#" -ge 2 ] || usage
    audience="$2"
    shift 2
    ;;
  --audience=*)
    audience="${1#--audience=}"
    shift
    ;;
  --token-stdin)
    token_stdin=1
    shift
    ;;
  --impersonate-service-account)
    [ "$#" -ge 2 ] || usage
    impersonate_sa="$2"
    shift 2
    ;;
  --impersonate-service-account=*)
    impersonate_sa="${1#--impersonate-service-account=}"
    shift
    ;;
  -h | --help)
    printf 'usage: probe-candidate.sh [--check-unauth] [--audience URL] [--token-stdin | --impersonate-service-account SA] <candidate-url>\n'
    exit 0
    ;;
  --)
    shift
    [ "$#" -eq 1 ] || usage
    candidate_url="$1"
    shift
    ;;
  -*)
    usage
    ;;
  *)
    [ -z "${candidate_url}" ] || usage
    candidate_url="$1"
    shift
    ;;
  esac
done

[ -n "${candidate_url}" ] || usage
if [ "${token_stdin}" -eq 1 ] && [ -n "${impersonate_sa}" ]; then
  printf 'probe-candidate: --token-stdin and --impersonate-service-account are mutually exclusive\n' >&2
  exit 2
fi

# Strictly validate *.run.app origin (no userinfo, port, path, query, or fragment).
run_app_re='^https://[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.run\.app$'
if ! [[ ${candidate_url} =~ ${run_app_re} ]]; then
  printf 'probe-candidate: Candidate URL must be an https://*.run.app origin without path, port, or userinfo\n' >&2
  exit 1
fi

target_audience="${audience:-${candidate_url}}"
if ! [[ ${target_audience} =~ ${run_app_re} ]]; then
  printf 'probe-candidate: Audience URL must be an https://*.run.app origin without path, port, or userinfo\n' >&2
  exit 1
fi

# Refuse ambient HTTP/HTTPS/ALL proxy variables (ignoring benign NO_PROXY/no_proxy).
if [ -n "${http_proxy:-}${HTTP_PROXY:-}${https_proxy:-}${HTTPS_PROXY:-}${all_proxy:-}${ALL_PROXY:-}" ]; then
  printf 'probe-candidate: refusing direct candidate probe while HTTP/HTTPS/ALL proxy variables are set\n' >&2
  exit 1
fi

validate_token() {
  local tok="$1"
  local tok_re='^[A-Za-z0-9._~+/-]+=*$'
  if [ -z "${tok}" ] || [ "${#tok}" -gt 65536 ] || ! [[ ${tok} =~ ${tok_re} ]]; then
    printf 'probe-candidate: invalid or malformed identity token\n' >&2
    exit 1
  fi
}

token=""
if [ "${token_stdin}" -eq 1 ]; then
  token="$(cat)"
  validate_token "${token}"
else
  gcloud_args=(auth print-identity-token "--audiences=${target_audience}")
  if [ -n "${impersonate_sa}" ]; then
    gcloud_args+=("--impersonate-service-account=${impersonate_sa}")
  fi
  token="$(gcloud "${gcloud_args[@]}")"
  validate_token "${token}"
fi

probe_path() {
  local path="$1"
  local auth_header="${2:-}"
  {
    printf 'url = "%s%s"\n' "${candidate_url}" "${path}"
    printf 'header = "Accept: application/json"\n'
    if [ -n "${auth_header}" ]; then
      printf 'header = "Authorization: Bearer %s"\n' "${auth_header}"
    fi
  } | curl \
    --silent \
    --show-error \
    --output /dev/null \
    --write-out '%{http_code}' \
    --proto =https \
    --tlsv1.2 \
    --max-redirs 0 \
    --connect-timeout 5 \
    --max-time 10 \
    --max-filesize 65536 \
    --config -
}

for path in /health /ready; do
  if [ "${check_unauth}" -eq 1 ]; then
    code="$(probe_path "${path}")"
    if [ "${code}" != "401" ] && [ "${code}" != "403" ]; then
      printf 'probe-candidate: unauthenticated %s returned HTTP %s (expected 401 or 403)\n' "${path}" "${code}" >&2
      exit 1
    fi
  fi
  code="$(probe_path "${path}" "${token}")"
  if [ "${code}" != "200" ]; then
    printf 'probe-candidate: authenticated %s returned HTTP %s (expected 200)\n' "${path}" "${code}" >&2
    exit 1
  fi
done
