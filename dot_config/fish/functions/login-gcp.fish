# Docs: https://fishshell.com/docs/current/index.html
function login-gcp --description 'Ensure Google Cloud CLI and ADC credentials are ready'
    argparse f/force check -- $argv
    or return 2

    for var in GOOGLE_APPLICATION_CREDENTIALS CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE CLOUDSDK_AUTH_ACCESS_TOKEN
        if set -q $var; and test -n "$$var"
            echo "login-gcp: unset $var before interactive OAuth login" >&2
            return 1
        end
    end

    set -l adc_scopes openid \
        https://www.googleapis.com/auth/userinfo.email \
        https://www.googleapis.com/auth/cloud-platform \
        https://www.googleapis.com/auth/sqlservice.login \
        https://www.googleapis.com/auth/bigquery.readonly \
        https://www.googleapis.com/auth/logging.read \
        https://www.googleapis.com/auth/cloud-platform.read-only

    set -l gcloud_dir "$HOME/.config/gcloud"
    if set -q CLOUDSDK_CONFIG; and test -n "$CLOUDSDK_CONFIG"
        set gcloud_dir "$CLOUDSDK_CONFIG"
    end
    set -l adc_file "$gcloud_dir/application_default_credentials.json"

    set -l acct (gcloud config get-value core/account --quiet 2>/dev/null | string trim)
    set -l cli_ok 0
    if test -n "$acct"; and not string match -q '*.gserviceaccount.com' -- "$acct"
        if gcloud auth print-access-token --quiet >/dev/null 2>&1
            set cli_ok 1
        end
    end

    set -l adc_ok 0
    if test -f "$adc_file"; and jq -e 'type == "object"' "$adc_file" >/dev/null 2>&1; and gcloud auth application-default print-access-token --quiet >/dev/null 2>&1
        set adc_ok 1
    end

    if set -q _flag_check
        if test $cli_ok -eq 1 -a $adc_ok -eq 1
            echo "gcp: ready ($acct)"
            return 0
        end
        echo "gcp: login needed (cli=$cli_ok adc=$adc_ok; run login-gcp)" >&2
        return 1
    end

    if test $cli_ok -eq 1 -a $adc_ok -eq 1; and not set -q _flag_force
        echo "Google Cloud CLI and ADC are already ready ($acct)." >&2
        return 0
    end

    set -l browser_flag
    if test -n "$SSH_CONNECTION$SSH_CLIENT$SSH_TTY"; and test -z "$DISPLAY$WAYLAND_DISPLAY"
        set browser_flag --no-launch-browser
    end

    if test $cli_ok -eq 0; or set -q _flag_force
        gcloud auth login $browser_flag
        or return $status
    end
    if test $adc_ok -eq 0; or set -q _flag_force
        gcloud auth application-default login --scopes=(string join ',' -- $adc_scopes) $browser_flag
        or return $status
    end
end
