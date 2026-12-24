// Command verify-private checks Cloud Run Invoker IAM and candidate routes from saved JSON files.
package main

import (
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
)

var (
	revisionRe = regexp.MustCompile(`^[a-z0-9-]+$`)
	runURLRe   = regexp.MustCompile(`^https://(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+run\.app$`)
)

func readJSONObject(root *os.Root, name string) (map[string]any, error) {
	data, err := root.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	if obj == nil {
		return nil, errors.New("expected JSON object")
	}
	return obj, nil
}

func verifyPolicy(root *os.Root, name string) error {
	policy, err := readJSONObject(root, name)
	if err != nil {
		return errors.New("invalid invocation policy response")
	}
	if _, hasErr := policy["error"]; hasErr {
		return errors.New("invalid invocation policy response")
	}
	rawBindings, hasBindings := policy["bindings"]
	rawEtag, _ := policy["etag"].(string)
	if !hasBindings && rawEtag == "" {
		return errors.New("invalid invocation policy response")
	}
	if !hasBindings {
		return nil
	}
	bindings, ok := rawBindings.([]any)
	if !ok {
		return errors.New("invalid invocation policy response")
	}
	for _, entry := range bindings {
		binding, ok := entry.(map[string]any)
		if !ok {
			return errors.New("invalid IAM binding")
		}
		members, ok := binding["members"].([]any)
		if !ok {
			return errors.New("invalid IAM members")
		}
		for _, m := range members {
			member, ok := m.(string)
			if !ok {
				return errors.New("invalid IAM members")
			}
			switch strings.ToLower(strings.TrimSpace(member)) {
			case "allusers", "allauthenticatedusers":
				return errors.New("broad access remains in service or project IAM policy")
			}
		}
	}
	return nil
}

func checkServiceKind(service map[string]any) error {
	if _, hasErr := service["error"]; hasErr {
		return errors.New("invalid service response")
	}
	if kind, ok := service["kind"]; ok && kind != nil {
		kindStr, isStr := kind.(string)
		if !isStr || kindStr != "Service" {
			return errors.New("unexpected service resource kind")
		}
	}
	return nil
}

func verifyPrivate(dir, serviceName string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.New("cannot read or validate the private-invocation responses")
	}
	defer func() { _ = root.Close() }()

	service, err := readJSONObject(root, "service.json")
	if err != nil {
		return errors.New("invalid service response")
	}
	if err := checkServiceKind(service); err != nil {
		return err
	}
	if rawDisabled, has := service["invokerIamDisabled"]; has && rawDisabled != nil {
		disabled, isBool := rawDisabled.(bool)
		if !isBool || disabled {
			return errors.New("invoker IAM check is disabled or invalid")
		}
	}
	meta, ok := service["metadata"].(map[string]any)
	if !ok {
		return errors.New("invalid service response")
	}
	name, ok := meta["name"].(string)
	if !ok || name != serviceName {
		return errors.New("service name does not match expected service")
	}
	if rawAnn, hasAnn := meta["annotations"]; hasAnn && rawAnn != nil {
		ann, ok := rawAnn.(map[string]any)
		if !ok {
			return errors.New("invalid service annotations")
		}
		if rawVal, hasVal := ann["run.googleapis.com/invoker-iam-disabled"]; hasVal {
			val, isStr := rawVal.(string)
			if !isStr || val != "false" {
				return errors.New("invoker IAM check is not confirmed enabled")
			}
		}
	}
	for _, filename := range []string{"service-iam.json", "project-iam.json"} {
		if err := verifyPolicy(root, filename); err != nil {
			return err
		}
	}
	return nil
}

func isValidRunURL(raw string) bool {
	if !runURLRe.MatchString(raw) {
		return false
	}
	parsed, err := url.Parse(raw)
	return err == nil && len(parsed.Host) <= 253
}

func resolveCandidate(dir, tag string) (revision, candidateURL, serviceURL string, err error) {
	if strings.TrimSpace(tag) == "" {
		return "", "", "", errors.New("candidate traffic tag must not be empty")
	}
	root, openErr := os.OpenRoot(dir)
	if openErr != nil {
		return "", "", "", errors.New("cannot read or validate the candidate route response")
	}
	defer func() { _ = root.Close() }()

	service, readErr := readJSONObject(root, "service.json")
	if readErr != nil {
		return "", "", "", errors.New("invalid service response")
	}
	if kindErr := checkServiceKind(service); kindErr != nil {
		return "", "", "", kindErr
	}
	status, ok := service["status"].(map[string]any)
	if !ok {
		return "", "", "", errors.New("invalid service response")
	}
	traffic, ok := status["traffic"].([]any)
	if !ok {
		return "", "", "", errors.New("invalid service traffic list")
	}
	var matched map[string]any
	count := 0
	for _, rawEntry := range traffic {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			continue
		}
		if entryTag, ok := entry["tag"].(string); ok && entryTag == tag {
			matched = entry
			count++
		}
	}
	if count != 1 {
		return "", "", "", fmt.Errorf("expected one %q traffic tag, found %d", tag, count)
	}
	serviceURL, okSvc := status["url"].(string)
	revision, okRev := matched["revisionName"].(string)
	candidateURL, okCand := matched["url"].(string)
	if !okSvc || !okRev || !okCand || !revisionRe.MatchString(revision) || !isValidRunURL(candidateURL) || !isValidRunURL(serviceURL) {
		return "", "", "", errors.New("unexpected candidate revision, URL, or service URL")
	}
	return revision, candidateURL, serviceURL, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify-private", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var candidateTag string
	var hasCandidateTag bool
	fs.Func("resolve-candidate", "Resolve revision, url, and service_url for the named traffic tag from service.json", func(v string) error {
		hasCandidateTag = true
		candidateTag = v
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if hasCandidateTag {
		if len(pos) < 1 || len(pos) > 2 {
			_, _ = fmt.Fprintln(stderr, "usage: verify-private --resolve-candidate TAG <responses-dir>")
			return 2
		}
		revision, candURL, svcURL, err := resolveCandidate(pos[0], candidateTag)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		_, _ = fmt.Fprintf(stdout, "revision=%s\nurl=%s\nservice_url=%s\n", revision, candURL, svcURL)
		return 0
	}
	if len(pos) != 2 {
		_, _ = fmt.Fprintln(stderr, "usage: verify-private <responses-dir> <service>")
		return 2
	}
	if err := verifyPrivate(pos[0], pos[1]); err != nil {
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "Invoker IAM check enabled; service and project policies contain no broad principals.")
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
