# Verify Cloud Run Invoker IAM and saved service/project IAM policy responses,
# or resolve candidate revision, tag URL, and canonical service URL from service.json.
#
# Verify mode:
#   jq -ern -f verify-private.jq \
#     --arg mode verify --arg service "$SERVICE" \
#     --slurpfile svc service.json \
#     --slurpfile svc_iam service-iam.json \
#     --slurpfile proj_iam project-iam.json
#
# Resolve mode:
#   jq -ern -f verify-private.jq \
#     --arg mode resolve --arg tag "$TAG" \
#     --slurpfile svc service.json

def fail($msg):
  ("Error: \($msg)\n" | halt_error(1));

def trim:
  sub("\\A\\s+"; "") | sub("\\s+\\z"; "");

def single_object($docs; $err):
  if ($docs | type) != "array" or ($docs | length) != 1 or ($docs[0] | type) != "object" then
    fail($err)
  else
    $docs[0]
  end;

def check_service_kind:
  if has("error") then
    fail("invalid service response")
  elif has("kind") and .kind != null and .kind != "Service" then
    fail("unexpected service resource kind")
  else
    .
  end;

def valid_run_url:
  type == "string"
  and test("\\Ahttps://(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\\.)+run\\.app\\z")
  and ((sub("\\Ahttps://"; "") | length) <= 253);

def verify_policy($docs):
  single_object($docs; "invalid invocation policy response") as $p
  | if ($p | has("error")) then
      fail("invalid invocation policy response")
    elif (($p | has("bindings")) | not) and (($p.etag | type) != "string" or $p.etag == "") then
      fail("invalid invocation policy response")
    elif ($p | has("bindings")) | not then
      empty
    elif ($p.bindings | type) != "array" then
      fail("invalid invocation policy response")
    else
      $p.bindings[]
      | if type != "object" then
          fail("invalid IAM binding")
        elif (has("members") | not) or (.members | type) != "array" then
          fail("invalid IAM members")
        else
          .members[]
          | if type != "string" then
              fail("invalid IAM members")
            elif (trim | ascii_downcase) as $m | ($m == "allusers" or $m == "allauthenticatedusers") then
              fail("broad access remains in service or project IAM policy")
            else
              empty
            end
        end
    end;

def verify_private:
  ($ARGS.named.service // null) as $service
  | if ($service | type) != "string" or ($service | trim) == "" then
      fail("service name must not be empty")
    else
      (
        single_object($ARGS.named.svc; "invalid service response")
        | check_service_kind
        | if has("invokerIamDisabled") and .invokerIamDisabled != null and .invokerIamDisabled != false then
            fail("invoker IAM check is disabled or invalid")
          elif (.metadata | type) != "object" then
            fail("invalid service response")
          elif .metadata.name != $service then
            fail("service name does not match expected service")
          elif (.metadata | has("annotations")) and .metadata.annotations != null then
            if (.metadata.annotations | type) != "object" then
              fail("invalid service annotations")
            elif (.metadata.annotations | has("run.googleapis.com/invoker-iam-disabled"))
              and .metadata.annotations["run.googleapis.com/invoker-iam-disabled"] != "false"
            then
              fail("invoker IAM check is not confirmed enabled")
            else
              empty
            end
          else
            empty
          end
      ),
      verify_policy($ARGS.named.svc_iam),
      verify_policy($ARGS.named.proj_iam),
      "Invoker IAM check enabled; service and project policies contain no broad principals."
    end;

def resolve_candidate:
  ($ARGS.named.tag // null) as $tag
  | if ($tag | type) != "string" or ($tag | trim) == "" then
      fail("candidate traffic tag must not be empty")
    else
      single_object($ARGS.named.svc; "invalid service response")
      | check_service_kind as $s
      | if ($s.status | type) != "object" then
          fail("invalid service response")
        elif ($s.status.traffic | type) != "array" then
          fail("invalid service traffic list")
        else
          ([$s.status.traffic[] | select(type == "object" and .tag == $tag)]) as $routes
          | if ($routes | length) != 1 then
              fail("expected one \"\($tag)\" traffic tag, found \($routes | length)")
            else
              $routes[0] as $r
              | if ($r.revisionName | type) != "string"
                  or ($r.revisionName | test("\\A[a-z0-9-]+\\z") | not)
                  or ($r.url | valid_run_url | not)
                  or ($s.status.url | valid_run_url | not)
                then
                  fail("unexpected candidate revision, URL, or service URL")
                else
                  "revision=\($r.revisionName)\nurl=\($r.url)\nservice_url=\($s.status.url)"
                end
            end
        end
    end;

($ARGS.named.mode // null) as $mode
| if $mode == "verify" then
    verify_private
  elif $mode == "resolve" then
    resolve_candidate
  else
    fail("mode must be 'verify' or 'resolve'")
  end
