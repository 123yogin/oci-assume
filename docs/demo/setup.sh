# Sourced by demo.tape: a throwaway OCI setup with a fake `oci`, so the demo never touches ~/.oci.
D=${TMPDIR:-/tmp}/oci-assume-demo
rm -rf "$D" && mkdir -p "$D/bin" "$D/state" "$D/sessions"
go build -o "$D/bin/oci-assume" ./cmd/oci-assume || return 1

b64u() { printf '%s' "$1" | base64 | tr '+/' '-_' | tr -d '=\n'; }
tok() { # profile, minutes left, session minutes left
  mkdir -p "$D/sessions/$1"; now=$(date +%s)
  t=$((now + $3 * 60)) f='+%a, %d %b %Y %H:%M:%S UTC'
  end=$(LC_ALL=C date -u -r "$t" "$f" 2>/dev/null || LC_ALL=C date -u -d "@$t" "$f")  # BSD, then GNU
  printf '%s' "$end" > "$D/sessions/$1/sess_exp"
  printf 'eyJhbGciOiJub25lIn0.%s.sig' "$(b64u "$(printf '{"exp":%s,"sess_exp":"%s"}' $((now + $2 * 60)) "$end")")" > "$D/sessions/$1/token"
  chmod 600 "$D/sessions/$1/token"
}
tok dev 3 170; tok staging 41 290; tok prod 52 410
{
  for p in dev:us-phoenix-1 staging:eu-frankfurt-1 prod:us-ashburn-1; do
    printf '[%s]\nregion=%s\nsecurity_token_file=%s/sessions/%s/token\n\n' "${p%%:*}" "${p#*:}" "$D" "${p%%:*}"
  done
  printf '[ci-bot]\nregion=us-ashburn-1\nuser=ocid1.user.oc1..demo\nkey_file=%s/key.pem\n' "$D"
} > "$D/config"
chmod 600 "$D/config"

cat > "$D/bin/oci" <<'FAKE'
#!/bin/sh
# Fake oci: refresh extends the token by an hour and keeps its sess_exp.
case "$1 $2" in
  "session validate") exit 0 ;;
  "session refresh")
    f=$(dirname "$OCI_CLI_CONFIG_FILE")/sessions/$4/token
    end=$(cat "$(dirname "$f")/sess_exp")
    sleep 1
    pl=$(printf '{"exp":%s,"sess_exp":"%s"}' $(( $(date +%s) + 3600 )) "$end" | base64 | tr '+/' '-_' | tr -d '=\n')
    printf 'eyJhbGciOiJub25lIn0.%s.sig' "$pl" > "$f"
    exit 0 ;;
  "os ns") printf '{\n  "data": "axd4kq9demo"\n}\n'; exit 0 ;;
  "--version ") echo 3.89.3; exit 0 ;;
esac
echo "oci: demo only" >&2; exit 2
FAKE
chmod +x "$D/bin/oci"

export PATH="$D/bin:$PATH" OCI_CLI_CONFIG_FILE="$D/config" OCI_ASSUME_STATE_DIR="$D/state" OCI_ASSUME_OCI_BIN="$D/bin/oci"
unset OCI_CLI_PROFILE OCI_CLI_REGION OCI_CLI_AUTH
eval "$(oci-assume init zsh)"
oci_seg() {
  [ -n "$OCI_CLI_PROFILE" ] || return
  print -n " %F{yellow}[◆ $(oci-assume prompt 2>/dev/null)]%f"
}
setopt PROMPT_SUBST INTERACTIVE_COMMENTS
PROMPT='%F{blue}~/infra%f$(oci_seg) %F{magenta}❯%f '
