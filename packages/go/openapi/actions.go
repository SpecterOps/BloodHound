// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

type VerbCategory string

const (
	VerbCategoryRead   VerbCategory = "read"
	VerbCategoryWrite  VerbCategory = "write"
	VerbCategoryAction VerbCategory = "action"
)

const MaxSummaryWords = 8

var (
	// SummaryVerbs is the published list of verbs an operation summary may start with, and the category of each.
	// Adding a verb is a change to the audit contract: update the openapi-docs charter in the same change.
	SummaryVerbs = map[string]VerbCategory{
		"Get":      VerbCategoryRead,
		"List":     VerbCategoryRead,
		"Search":   VerbCategoryRead,
		"Download": VerbCategoryRead,
		"Export":   VerbCategoryRead,
		"Preview":  VerbCategoryRead,

		"Create": VerbCategoryWrite,
		"Update": VerbCategoryWrite,
		"Delete": VerbCategoryWrite,
		"Upload": VerbCategoryWrite,
		"Import": VerbCategoryWrite,

		"Start":      VerbCategoryAction,
		"End":        VerbCategoryAction,
		"Cancel":     VerbCategoryAction,
		"Run":        VerbCategoryAction,
		"Test":       VerbCategoryAction,
		"Rotate":     VerbCategoryAction,
		"Retry":      VerbCategoryAction,
		"Share":      VerbCategoryAction,
		"Accept":     VerbCategoryAction,
		"Login":      VerbCategoryAction,
		"Logout":     VerbCategoryAction,
		"Enroll":     VerbCategoryAction,
		"Unenroll":   VerbCategoryAction,
		"Activate":   VerbCategoryAction,
		"Expire":     VerbCategoryAction,
		"Revoke":     VerbCategoryAction,
		"Certify":    VerbCategoryAction,
		"Regenerate": VerbCategoryAction,
		"Enqueue":    VerbCategoryAction,
		"Claim":      VerbCategoryAction,
		"Renew":      VerbCategoryAction,
		"Ingest":     VerbCategoryAction,
		"Complete":   VerbCategoryAction,
		"Toggle":     VerbCategoryAction,
		"Report":     VerbCategoryAction,
	}

	unallowedSummaryWords = map[string]struct{}{
		"a":   {},
		"an":  {},
		"the": {},
	}

	summaryWordPattern = regexp.MustCompile(`^[A-Z0-9][A-Za-z0-9]*$`)

	operationMethods = map[string]string{
		"get":    http.MethodGet,
		"put":    http.MethodPut,
		"post":   http.MethodPost,
		"patch":  http.MethodPatch,
		"delete": http.MethodDelete,
	}
)

type Operation struct {
	Method  string
	Route   string
	Summary string
}

func (s Operation) Key() string {
	return s.Method + " " + s.Route
}

func (s Operation) Action() string {
	return ActionFromSummary(s.Summary)
}

func ActionFromSummary(summary string) string {
	return strings.ReplaceAll(summary, " ", "")
}

// Operations returns every operation in the embedded OpenAPI document, sorted by route and then method.
func Operations() ([]Operation, error) {
	var (
		document struct {
			Paths map[string]map[string]json.RawMessage `json:"paths"`
		}

		operations []Operation
	)

	if err := json.Unmarshal(openApiJson, &document); err != nil {
		return nil, fmt.Errorf("parsing embedded OpenAPI document: %w", err)
	}

	for route, pathItem := range document.Paths {
		for key, rawOperation := range pathItem {
			var operation struct {
				Summary string `json:"summary"`
			}

			method, isOperation := operationMethods[key]
			if !isOperation {
				continue
			}

			if err := json.Unmarshal(rawOperation, &operation); err != nil {
				return nil, fmt.Errorf("parsing %s %s: %w", method, route, err)
			}

			operations = append(operations, Operation{
				Method:  method,
				Route:   route,
				Summary: operation.Summary,
			})
		}
	}

	sort.Slice(operations, func(left, right int) bool {
		if operations[left].Route != operations[right].Route {
			return operations[left].Route < operations[right].Route
		}

		return operations[left].Method < operations[right].Method
	})

	return operations, nil
}

func CheckSummary(operation Operation) []error {
	var (
		problems []error

		words = strings.Split(operation.Summary, " ")
	)

	if operation.Summary == "" {
		return []error{fmt.Errorf("%s: summary is empty", operation.Key())}
	}

	if len(words) > MaxSummaryWords {
		problems = append(problems, fmt.Errorf("%s: summary %q has %d words; the limit is %d", operation.Key(), operation.Summary, len(words), MaxSummaryWords))
	}

	for _, word := range words {
		if _, isUnallowed := unallowedSummaryWords[strings.ToLower(word)]; isUnallowed {
			problems = append(problems, fmt.Errorf("%s: summary %q contains the unallowed word %q; remove it", operation.Key(), operation.Summary, word))
		} else if !summaryWordPattern.MatchString(word) {
			problems = append(problems, fmt.Errorf("%s: summary %q has the word %q; each word must start with a capital letter or digit and contain only letters and digits, separated by single spaces", operation.Key(), operation.Summary, word))
		}
	}

	if category, isKnownVerb := SummaryVerbs[words[0]]; !isKnownVerb {
		problems = append(problems, fmt.Errorf("%s: summary %q starts with %q, which is not in the verb list", operation.Key(), operation.Summary, words[0]))
	} else if operation.Method == http.MethodGet && category != VerbCategoryRead {
		problems = append(problems, fmt.Errorf("%s: summary %q must start with a read verb because the method is GET", operation.Key(), operation.Summary))
	} else if operation.Method == http.MethodDelete && category == VerbCategoryRead {
		problems = append(problems, fmt.Errorf("%s: summary %q must not start with a read verb because the method is DELETE", operation.Key(), operation.Summary))
	}

	return problems
}

// CheckSummaries returns every rule the operations' summaries break, including any two operations that produce
// the same audit action.
func CheckSummaries(operations []Operation) []error {
	var (
		problems []error

		keysByAction = map[string]string{}
	)

	for _, operation := range operations {
		problems = append(problems, CheckSummary(operation)...)

		if existingKey, isDuplicate := keysByAction[operation.Action()]; isDuplicate {
			problems = append(problems, fmt.Errorf("%s: action %q is already used by %s; summaries must be unique", operation.Key(), operation.Action(), existingKey))
		} else {
			keysByAction[operation.Action()] = operation.Key()
		}
	}

	return problems
}
