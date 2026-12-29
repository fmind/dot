// Package yamlx provides bounded, alias-free single-document YAML loading.
package yamlx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
	"go.yaml.in/yaml/v4/plugin/aliasdata"
	"go.yaml.in/yaml/v4/plugin/loaderlimits"
)

const (
	// MaxDepth limits YAML nesting depth during parsing.
	MaxDepth = 64
	// MaxNodes limits total YAML AST nodes accepted per document.
	MaxNodes = 10000
)

// TreeError reports a YAML structural violation without echoing untrusted values.
type TreeError struct {
	Path   []string
	Reason string
}

func (e *TreeError) Error() string {
	if len(e.Path) == 0 {
		return e.Reason
	}
	return strings.Join(e.Path, ".") + ": " + e.Reason
}

var noAliasPlugin = func() *aliasdata.Plugin {
	p, err := aliasdata.New(aliasdata.WithDisable(true))
	if err != nil {
		panic(err)
	}
	return p
}()

// DecodeSingleDocument parses exactly one YAML document with parse-time depth and alias limits,
// rejecting non-string mapping keys, duplicate mapping keys, and excessive node counts.
func DecodeSingleDocument(data []byte, path string) (*yaml.Node, bool, error) {
	loader, err := yaml.NewLoader(
		bytes.NewReader(data),
		yaml.WithPlugin(loaderlimits.New(loaderlimits.DepthValue(MaxDepth))),
		yaml.WithPlugin(noAliasPlugin),
	)
	if err != nil {
		return nil, false, fmt.Errorf("failed to parse YAML at %s: %w", path, err)
	}
	var doc yaml.Node
	if err := loader.Load(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, false, nil
		}
		return nil, false, formatLoadError(path, err)
	}
	var extra yaml.Node
	if err := loader.Load(&extra); err == nil {
		return nil, false, fmt.Errorf("%s must contain exactly one YAML document", path)
	} else if !errors.Is(err, io.EOF) {
		return nil, false, formatLoadError(path, err)
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root := doc.Content[0]
		if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
			return nil, false, nil
		}
		if err := validateTree(root); err != nil {
			return nil, false, fmt.Errorf("failed to parse YAML at %s: %w", path, err)
		}
		return root, true, nil
	}
	return nil, false, nil
}

func formatLoadError(path string, err error) error {
	msg := err.Error()
	if strings.Contains(msg, "exceeded max depth") {
		return fmt.Errorf("failed to parse YAML at %s: exceeds maximum YAML nesting depth (%d)", path, MaxDepth)
	}
	if strings.Contains(msg, "aliases are disabled") {
		return fmt.Errorf("failed to parse YAML at %s: YAML aliases are not supported", path)
	}
	return fmt.Errorf("failed to parse YAML at %s: invalid YAML%s", path, yamlLocation(err))
}

func yamlLocation(err error) string {
	if le, ok := errors.AsType[*yaml.LoadError](err); ok && le.Mark.Line > 0 {
		return fmt.Sprintf(" at line %d, column %d", le.Mark.Line, le.Mark.Column)
	}
	return ""
}

func appendPath(base []string, segment string) []string {
	out := make([]string, len(base)+1)
	copy(out, base)
	out[len(base)] = segment
	return out
}

func validateTree(node *yaml.Node) error {
	nodes := 0
	return checkNode(node, nil, &nodes)
}

func checkMapping(node *yaml.Node, path []string, nodes *int) error {
	seen := make(map[string]struct{}, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
			return &TreeError{Path: path, Reason: "keys must be strings"}
		}
		if _, dup := seen[k.Value]; dup {
			return &TreeError{Path: appendPath(path, k.Value), Reason: "duplicate YAML key"}
		}
		seen[k.Value] = struct{}{}
		if err := checkNode(v, appendPath(path, k.Value), nodes); err != nil {
			return err
		}
	}
	return nil
}

func checkNode(node *yaml.Node, path []string, nodes *int) error {
	if node == nil {
		return nil
	}
	*nodes++
	if *nodes > MaxNodes {
		return &TreeError{Path: path, Reason: fmt.Sprintf("exceeds maximum YAML node count (%d)", MaxNodes)}
	}
	switch node.Kind {
	case yaml.MappingNode:
		return checkMapping(node, path, nodes)
	case yaml.SequenceNode:
		for i, item := range node.Content {
			if err := checkNode(item, appendPath(path, strconv.Itoa(i)), nodes); err != nil {
				return err
			}
		}
	case yaml.DocumentNode:
		for _, item := range node.Content {
			if err := checkNode(item, path, nodes); err != nil {
				return err
			}
		}
	default:
		// Scalar and stream leaf nodes have no mapping keys to check.
	}
	return nil
}
