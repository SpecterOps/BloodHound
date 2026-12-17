// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0

package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"text/template"

	"github.com/microcosm-cc/bluemonday"
	"github.com/specterops/bloodhound/cmd/api/src/version"
	"github.com/specterops/bloodhound/packages/go/safetemplate"
	"github.com/specterops/dawgs/cypher/frontend"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var (
	ErrGraphExtensionValidation = errors.New("graph schema validation error")
	ErrInvalidKindInfoTitle     = errors.New("invalid kind info title: must not be empty or whitespace-only")
	ErrInvalidKindInfoKey       = errors.New("invalid kind info key: must match pattern ^[a-z0-9_-]{1,128}$")
	ErrTooManyKindInfoEntries   = errors.New("too many kind info entries: maximum 100 allowed per kind")
	ErrInvalidKindInfoPosition  = errors.New("invalid kind info position: must be >= 0")
	ErrInvalidKindInfoContent   = errors.New("invalid kind info content: must be a JSON object of the form {\"markdown\":{\"content\":\"...\"}}")
	ErrInvalidKindInfoTemplate  = errors.New("invalid kind info markdown template")
)

// kindInfoKeyPattern is the regex pattern for validating info keys
var kindInfoKeyPattern = regexp.MustCompile(`^[a-z0-9_-]{1,128}$`)

// reservedGraphKindNamespaces lists namespaces that cannot be used in custom
// graph extensions or ingest payloads. These are owned by internal subsystems
// (e.g., "tag" is reserved for asset tagging). Comparisons are case-insensitive.
var reservedGraphKindNamespaces = []string{"tag"}

// MatchReservedGraphKindNamespace reports whether a kind either exactly
// matches a reserved namespace or uses one as its "namespace_" prefix. The
// matched namespace is returned (in its canonical lowercase form) for use in
// error messages. Comparisons are case-insensitive.
func MatchReservedGraphKindNamespace(candidate string) (string, bool) {
	for _, reserved := range reservedGraphKindNamespaces {
		if strings.EqualFold(candidate, reserved) {
			return reserved, true
		}
		if len(candidate) > len(reserved) && candidate[len(reserved)] == '_' && strings.EqualFold(candidate[:len(reserved)], reserved) {
			return reserved, true
		}
	}
	return "", false
}

// validateKindInfoContent verifies that entity panel content matches the expected
// JSON structure: {"markdown":{"content":"..."}} and that the markdown content is a
// parseable Go template using the same utility functions registered by the read
// path renderer. It does not sanitize or inspect the markdown for unsafe HTML
// (see BED-8764).
func validateKindInfoContent(content json.RawMessage) error {
	if content, err := (KindInfoInput{Content: content}).MarkdownContent(); err != nil {
		return err
	} else if _, err := template.New("kind-info-markdown").
		Funcs(safetemplate.FuncMap()).
		Parse(content); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidKindInfoTemplate, err)
	}
	return nil
}

// MarkdownContent extracts the inner markdown content string from the KindInfoInput's
// Content JSON ({"markdown":{"content":"..."}}). It returns ErrInvalidKindInfoContent
// if the content does not match the expected structure.
func (s KindInfoInput) MarkdownContent() (string, error) {
	var (
		contentWrapper struct {
			Markdown struct {
				Content *string `json:"content"`
			} `json:"markdown"`
		}
		decoder = json.NewDecoder(strings.NewReader(string(s.Content)))
	)

	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&contentWrapper); err != nil {
		return "", ErrInvalidKindInfoContent
	} else if contentWrapper.Markdown.Content == nil {
		return "", ErrInvalidKindInfoContent
	}

	return *contentWrapper.Markdown.Content, nil
}

// validateKindInfo validates a map of KindInfo entries
func validateKindInfo(kindName string, info KindInfoInputs) error {
	var (
		seenInfoKeys  = make(map[string]struct{}, len(info))
		seenPositions = make(map[int32]struct{}, len(info))
	)

	if len(info) > 100 {
		return fmt.Errorf("%w for kind %s: has %d entries", ErrTooManyKindInfoEntries, kindName, len(info))
	}

	for _, infoEntry := range info {
		if strings.TrimSpace(infoEntry.Title) == "" {
			return fmt.Errorf("%w for info key '%s' in kind %s", ErrInvalidKindInfoTitle, infoEntry.InfoKey, kindName)
		} else if !kindInfoKeyPattern.MatchString(infoEntry.InfoKey) {
			return fmt.Errorf("%w: key '%s' in kind %s", ErrInvalidKindInfoKey, infoEntry.InfoKey, kindName)
		} else if infoEntry.Position < 0 {
			return fmt.Errorf("%w: position %d for info key '%s' in kind %s", ErrInvalidKindInfoPosition, infoEntry.Position, infoEntry.InfoKey, kindName)
		} else if err := validateKindInfoContent(infoEntry.Content); err != nil {
			return fmt.Errorf("info key '%s' in kind %s: %w", infoEntry.InfoKey, kindName, err)
		}

		if _, exists := seenInfoKeys[infoEntry.InfoKey]; exists {
			return fmt.Errorf("%w: key '%s' in kind %s", ErrKindInfoDuplicateInfoKey, infoEntry.InfoKey, kindName)
		} else if _, exists := seenPositions[infoEntry.Position]; exists {
			return fmt.Errorf("%w: position %d for info key '%s' in kind %s", ErrKindInfoDuplicatePosition, infoEntry.Position, infoEntry.InfoKey, kindName)
		}

		seenInfoKeys[infoEntry.InfoKey] = struct{}{}
		seenPositions[infoEntry.Position] = struct{}{}
	}
	return nil
}

// validate checks schema rules independently of Markdown safety validation.
func (s GraphExtensionInput) validate() error {
	var (
		nodeKinds         = make(map[string]any, 0)
		relationshipKinds = make(map[string]any, 0)
		environments      = make(map[string]any, 0)
		findings          = make(map[string]any, 0)
	)

	// Schema Validation
	if strings.TrimSpace(s.ExtensionInput.Name) == "" {
		return errors.New("graph schema extension name is required")
	} else if strings.TrimSpace(s.ExtensionInput.Version) == "" {
		return errors.New("graph schema extension version is required")
	} else if _, err := version.Parse(s.ExtensionInput.Version); err != nil {
		return fmt.Errorf("graph schema extension version is not valid semver: %w", err)
	} else if strings.TrimSpace(s.ExtensionInput.Namespace) == "" {
		return errors.New("graph schema extension namespace is required")
	} else if reservedNamespace, isReserved := MatchReservedGraphKindNamespace(s.ExtensionInput.Namespace); isReserved {
		return fmt.Errorf("graph schema extension namespace '%s' uses reserved namespace '%s'", s.ExtensionInput.Namespace, reservedNamespace)
	} else if len(s.NodeKindsInput) == 0 {
		return errors.New("graph schema node kinds are required")
	}

	// Node kind validation
	for _, kind := range s.NodeKindsInput {
		if kindName, found := strings.CutPrefix(kind.Name, fmt.Sprintf("%s_", s.ExtensionInput.Namespace)); !found {
			return fmt.Errorf("graph schema node kind %s is missing extension namespace prefix", kind.Name)
		} else if strings.TrimSpace(kindName) == "" {
			return errors.New("graph schema node kind cannot be empty after the namespace prefix")
		}
		if _, ok := nodeKinds[kind.Name]; ok {
			return fmt.Errorf("duplicate graph kinds: %s", kind.Name)
		}
		if kind.IconColor != "" && !isValidIconColor(kind.IconColor) {
			return fmt.Errorf("invalid hex color string %s for node kind %s", kind.IconColor, kind.Name)
		}
		if err := validateKindInfo(kind.Name, kind.Info); err != nil {
			return err
		}
		nodeKinds[kind.Name] = struct{}{}
	}

	// Relationship Kinds Validation
	for _, kind := range s.RelationshipKindsInput {
		if kindName, found := strings.CutPrefix(kind.Name, fmt.Sprintf("%s_", s.ExtensionInput.Namespace)); !found {
			return fmt.Errorf("graph schema edge kind %s is missing extension namespace prefix", kind.Name)
		} else if strings.TrimSpace(kindName) == "" {
			return errors.New("graph schema edge kind cannot be empty after the namespace prefix")
		}
		if _, ok := relationshipKinds[kind.Name]; ok {
			return fmt.Errorf("duplicate graph kinds: %s", kind.Name)
		}
		if _, ok := nodeKinds[kind.Name]; ok {
			return fmt.Errorf("duplicate graph kinds: %s", kind.Name)
		}
		if err := validateKindInfo(kind.Name, kind.Info); err != nil {
			return err
		}
		relationshipKinds[kind.Name] = struct{}{}
	}

	// Environments Validation
	for _, environment := range s.EnvironmentsInput {
		if environmentKindName, found := strings.CutPrefix(environment.EnvironmentKindName, fmt.Sprintf("%s_", s.ExtensionInput.Namespace)); !found {
			return fmt.Errorf("graph schema environment kind %s is missing extension namespace prefix", environment.EnvironmentKindName)
		} else if strings.TrimSpace(environmentKindName) == "" {
			return errors.New("graph schema environment kind cannot be empty after the namespace prefix")
		}
		if _, ok := nodeKinds[environment.EnvironmentKindName]; !ok {
			return fmt.Errorf("graph schema environment %s not declared as a node kind", environment.EnvironmentKindName)
		}
		if _, ok := environments[environment.EnvironmentKindName]; ok {
			return fmt.Errorf("duplicate graph environments: %s", environment.EnvironmentKindName)
		}
		if strings.TrimSpace(environment.SourceKindName) == "" {
			return fmt.Errorf("graph schema environment source kind cannot be empty")
		}
		if _, ok := nodeKinds[environment.SourceKindName]; ok {
			return fmt.Errorf("graph schema environment source kind name %s conflicts with existing node kind", environment.SourceKindName)
		}
		if _, ok := relationshipKinds[environment.SourceKindName]; ok {
			return fmt.Errorf("graph schema environment source kind name %s conflicts with existing relationship kind", environment.SourceKindName)
		}
		for _, principalKind := range environment.PrincipalKinds {
			if principalKindName, found := strings.CutPrefix(principalKind, fmt.Sprintf("%s_", s.ExtensionInput.Namespace)); !found {
				return fmt.Errorf("graph schema environment principal kind %s is missing extension namespace prefix", principalKind)
			} else if strings.TrimSpace(principalKindName) == "" {
				return errors.New("graph schema environment principal kind cannot be empty after the namespace prefix")
			}
			if _, ok := nodeKinds[principalKind]; !ok {
				return fmt.Errorf("graph schema environment principal kind %s not declared node kind", principalKind)
			}
		}
		environments[environment.EnvironmentKindName] = struct{}{}
	}

	// Findings Validation
	for _, relationshipFindingInput := range s.RelationshipFindingsInput {
		if findingName, found := strings.CutPrefix(relationshipFindingInput.Name, fmt.Sprintf("%s_", s.ExtensionInput.Namespace)); !found {
			return fmt.Errorf("graph schema relationship finding %s is missing extension namespace prefix", relationshipFindingInput.Name)
		} else if strings.TrimSpace(findingName) == "" {
			return errors.New("graph schema relationship finding cannot be empty after the namespace prefix")
		}
		if _, ok := findings[relationshipFindingInput.Name]; ok {
			return fmt.Errorf("duplicate graph schema relationship finding: %s", relationshipFindingInput.Name)
		}
		if !strings.HasPrefix(relationshipFindingInput.RelationshipKindName, fmt.Sprintf("%s_", s.ExtensionInput.Namespace)) {
			return fmt.Errorf("graph schema relationship finding relationship kind %s is missing extension namespace prefix", relationshipFindingInput.RelationshipKindName)
		}
		if _, ok := relationshipKinds[relationshipFindingInput.RelationshipKindName]; !ok {
			return fmt.Errorf("graph schema relationship finding relationship kind %s not declared as a relationship kind", relationshipFindingInput.RelationshipKindName)
		}
		findings[relationshipFindingInput.Name] = struct{}{}
	}

	// PZ Rules and Saved Query Validation
	if err := s.PZRulesInput.Validate(s.ExtensionInput.Namespace); err != nil {
		return err
	} else if err := s.SavedQueriesInput.Validate(s.ExtensionInput.Namespace); err != nil {
		return err
	}

	return nil
}

// Validate performs comprehensive validation on a PZRulesInput payload
func (s PZRulesInput) Validate(extensionNamespace string) error {
	var (
		ruleNames = make(map[string]struct{}, len(s))
		ruleIds   = make(map[string]struct{}, len(s))
	)

	for _, rule := range s {
		if strings.TrimSpace(rule.ExtensionRuleId) == "" {
			return fmt.Errorf("privilege zone rule requires a 'key' value")
		} else if ruleKey, found := strings.CutPrefix(rule.ExtensionRuleId, fmt.Sprintf("%s_", extensionNamespace)); !found {
			return fmt.Errorf("privilege zone rule key %s is missing extension namespace prefix", rule.ExtensionRuleId)
		} else if strings.TrimSpace(ruleKey) == "" {
			return errors.New("privilege zone rule key cannot be empty after namespace")
		} else if strings.TrimSpace(rule.Name) == "" {
			return fmt.Errorf("privilege zone rule name is required")
		} else if _, ok := ruleNames[rule.Name]; ok {
			return fmt.Errorf("duplicate privilege zone rule name: %s", rule.Name)
		} else if _, ok := ruleIds[rule.ExtensionRuleId]; ok {
			return fmt.Errorf("duplicate privilege zone rule key: %s", rule.ExtensionRuleId)
		} else if len(rule.Seeds) != 1 {
			return fmt.Errorf("privilege zone rule %s requires exactly one seed", rule.Name)
		}

		seed := rule.Seeds[0]
		if strings.TrimSpace(seed.Value) == "" {
			return fmt.Errorf("privilege zone rule %s has a seed with an empty value", rule.Name)
		} else if seed.Type != SelectorTypeCypher {
			return fmt.Errorf("privilege zone rule %s must be of cypher type", rule.Name)
		} else if _, err := frontend.ParseCypher(frontend.DefaultCypherContext(), seed.Value); err != nil {
			return fmt.Errorf("privilege zone rule %s contains invalid Cypher seed: %w", rule.Name, err)
		}
		ruleNames[rule.Name] = struct{}{}
		ruleIds[rule.ExtensionRuleId] = struct{}{}
	}
	return nil
}

func (s SavedQueriesInput) Validate(extensionNamespace string) error {
	var (
		savedQueryKeys  = make(map[string]any, len(s))
		savedQueryNames = make(map[string]any, len(s))
	)

	for _, savedQueryInput := range s {
		if strings.TrimSpace(savedQueryInput.QueryKey) == "" {
			return errors.New("graph schema saved query key is required")
		} else if savedQueryKey, found := strings.CutPrefix(savedQueryInput.QueryKey, fmt.Sprintf("%s_", extensionNamespace)); !found {
			return fmt.Errorf("graph schema saved query key %s is missing extension namespace prefix", savedQueryInput.QueryKey)
		} else if strings.TrimSpace(savedQueryKey) == "" {
			return errors.New("graph schema saved query key cannot be empty after namespace")
		} else if strings.TrimSpace(savedQueryInput.Name) == "" {
			return errors.New("graph schema saved query name is required")
		} else if strings.TrimSpace(savedQueryInput.Query) == "" {
			return errors.New("graph schema saved query text is required")
		}
		if _, found := savedQueryKeys[savedQueryInput.QueryKey]; found {
			return fmt.Errorf("duplicate graph schema saved query key: %s", savedQueryInput.QueryKey)
		} else if _, found := savedQueryNames[savedQueryInput.Name]; found {
			return fmt.Errorf("duplicate graph schema saved query name: %s", savedQueryInput.Name)
		}
		if _, err := frontend.ParseCypher(frontend.DefaultCypherContext(), savedQueryInput.Query); err != nil {
			return fmt.Errorf("graph schema saved query %s contains invalid Cypher: %w", savedQueryInput.Name, err)
		}
		savedQueryKeys[savedQueryInput.QueryKey] = struct{}{}
		savedQueryNames[savedQueryInput.Name] = struct{}{}
	}

	return nil
}

var validIconColorPattern = regexp.MustCompile("^#([a-fA-F0-9]{6}|[a-fA-F0-9]{3})$")

func isValidIconColor(iconColor string) bool {
	return validIconColorPattern.MatchString(iconColor)
}

// ValidateExtension checks schema rules and Markdown safety without persisting the extension.
// The caller must apply feature-flag filtering before calling this method, as in the legacy upsert flow.
func (s *Service) ValidateExtension(extension GraphExtensionInput) error {
	if err := extension.validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrGraphExtensionValidation, err)
	}
	for _, nodeKind := range extension.NodeKindsInput {
		if err := s.validateKindInfoMarkdown(nodeKind.Info); err != nil {
			return fmt.Errorf("%w: %w", ErrGraphExtensionValidation, err)
		}
	}
	for _, relationshipKind := range extension.RelationshipKindsInput {
		if err := s.validateKindInfoMarkdown(relationshipKind.Info); err != nil {
			return fmt.Errorf("%w: %w", ErrGraphExtensionValidation, err)
		}
	}
	for _, finding := range extension.RelationshipFindingsInput {
		if err := s.validateRemediationMarkdown(finding.RemediationInput); err != nil {
			return fmt.Errorf("%w: %w", ErrGraphExtensionValidation, err)
		}
	}
	return nil
}

// ValidateZipBundle checks the component requirements specific to ZIP uploads.
// PZRulesInput must preserve nil (absent component) versus empty (present component).
// Call this before feature-flag filtering, as in the legacy ZIP extraction flow.
func (s *Service) ValidateZipBundle(extension GraphExtensionInput) error {
	if len(extension.RelationshipFindingsInput) > 0 && extension.PZRulesInput == nil {
		return fmt.Errorf("extension declares relationship findings and requires a %q component", "pz_rules.json")
	} else if len(extension.RelationshipFindingsInput) > 0 && len(extension.PZRulesInput) == 0 {
		return fmt.Errorf("extension declares relationship findings and %q must contain at least one rule", "pz_rules.json")
	}
	return nil
}

// validateKindInfoMarkdown runs markdown safety validation over each kind-info entry's content.
func (s *Service) validateKindInfoMarkdown(info KindInfoInputs) error {
	for _, infoEntry := range info {
		if content, err := infoEntry.MarkdownContent(); err != nil {
			return err
		} else if err := s.markdownValidator.validate(content); err != nil {
			return err
		}
	}
	return nil
}

// validateRemediationMarkdown runs markdown safety validation over a finding's remediation fields.
func (s *Service) validateRemediationMarkdown(remediation RemediationInput) error {
	for _, field := range []string{remediation.ShortDescription, remediation.LongDescription, remediation.ShortRemediation, remediation.LongRemediation} {
		if err := s.markdownValidator.validate(field); err != nil {
			return err
		}
	}
	return nil
}

// markdownValidator checks that Markdown supplied in extension uploads does
// not contain unsafe HTML. Markdown is rendered to HTML (goldmark, raw HTML
// preserved), sanitized (bluemonday with link-rewriting disabled), then BOTH the
// rendered and sanitized HTML are canonicalized via x/net/html and compared. Any
// difference (or any render/parse error) rejects the content. Canonicalizing both
// sides collapses cosmetic serialization drift (entity form, void-element
// self-closing, boolean attributes) so only genuine removals cause rejection.
//
// Two goldmark GFM attributes are emitted that UGCPolicy strips (which would cause
// safe content to be rejected): table cell alignment and the fenced-code language
// class. Tables are configured with TableCellAlignNone so no align/style attribute
// is emitted, and the policy allows the constrained language class on <code> so both
// compared sides retain it. Neither attribute is user-facing since this HTML is only
// used to validate the markdown; the original markdown is what gets stored.

type markdownValidator struct {
	renderer goldmark.Markdown
	policy   *bluemonday.Policy
}

func newMarkdownValidator() *markdownValidator {
	var policy = bluemonday.UGCPolicy()
	policy.RequireNoFollowOnLinks(false)
	policy.RequireNoFollowOnFullyQualifiedLinks(false)
	// Allow goldmark's fenced-code language hint. The value is class-only and
	// non-executable, and the anchored alnum regex forbids smuggling extra attrs.
	policy.AllowAttrs("class").
		Matching(regexp.MustCompile(`^language-[a-zA-Z0-9]+$`)).
		OnElements("code")
	return &markdownValidator{
		renderer: goldmark.New(
			// Mirrors extension.GFM (Linkify, Table, Strikethrough, TaskList) but
			// substitutes a TableCellAlignNone table so no align/style attribute is
			// emitted. Keep this list in sync if goldmark's GFM bundle changes.
			goldmark.WithExtensions(
				extension.Linkify,
				extension.Strikethrough,
				extension.TaskList,
				extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignNone)),
			),
			goldmark.WithRendererOptions(goldmarkhtml.WithUnsafe()),
		),
		policy: policy,
	}
}

func (s *markdownValidator) render(markdownContent string) (string, error) {
	var buf bytes.Buffer
	if err := s.renderer.Convert([]byte(markdownContent), &buf); err != nil {
		return "", fmt.Errorf("rendering markdown to html: %w", err)
	}
	return buf.String(), nil
}

var errUnsafeMarkdownContent = errors.New("markdown content contains unsafe or disallowed HTML")

func (s *markdownValidator) validate(markdownContent string) error {
	var (
		rendered            string
		sanitized           string
		normalizedRendered  string
		normalizedSanitized string
		err                 error
	)

	if rendered, err = s.render(markdownContent); err != nil {
		return fmt.Errorf("rendering markdown: %w", err)
	}
	sanitized = s.policy.Sanitize(rendered)
	normalizedRendered, err = normalizeHTML(rendered)
	if err != nil {
		return fmt.Errorf("normalizing rendered html: %w", err)
	}
	normalizedSanitized, err = normalizeHTML(sanitized)
	if err != nil {
		return fmt.Errorf("normalizing sanitized html: %w", err)
	}
	if normalizedRendered != normalizedSanitized {
		return errUnsafeMarkdownContent
	}
	return nil
}

func normalizeHTML(fragment string) (string, error) {
	var (
		contextNode = &xhtml.Node{Type: xhtml.ElementNode, Data: "body", DataAtom: atom.Body}
		buf         bytes.Buffer
	)
	if nodes, err := xhtml.ParseFragment(strings.NewReader(fragment), contextNode); err != nil {
		return "", fmt.Errorf("parse fragment: %w", err)
	} else {
		for _, node := range nodes {
			if err := xhtml.Render(&buf, node); err != nil {
				return "", fmt.Errorf("render node: %w", err)
			}
		}
	}
	return buf.String(), nil
}
