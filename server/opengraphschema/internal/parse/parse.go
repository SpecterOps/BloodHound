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

// parse supports functionality for parsing a schema extension definition file
package parse

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/specterops/bloodhound/packages/go/bomenc"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
)

// OpenGraphSchemaIngest - handles incoming graph extension upsert requests
// Data format should already be validated to be either a json file or a zip. `isZip` specifies which.
// `componentBytesLimit“ sets the size limit in bytes of zip file schema components.
// if 0, no limit is enforced.
func ParseExtension(data io.Reader, isZip bool, componentBytesLimit int) (services.GraphExtensionInput, error) {
	var (
		payload ExtensionPayload
		err     error
	)
	if isZip {
		payload, err = extractBundleFromZip(data, componentBytesLimit)
	} else {
		payload, err = extractExtensionDataFromJSON(data)
	}
	if err != nil {
		return services.GraphExtensionInput{}, err
	}

	graphExtensionInput, err := payload.ToGraphExtensionInput()
	if err != nil {
		return services.GraphExtensionInput{}, err
	}

	return graphExtensionInput, err

}

// Recognized component file names within an extension bundle.
const (
	bundleFileNameSchema       = "schema.json"
	bundleFileNamePzRules      = "pz_rules.json"
	bundleFileNameSavedQueries = "saved_queries.json"
)

type bundleComponentReadCloser struct {
	io.Reader
	io.Closer
}

func openBundleComponent(file *zip.File, componentBytesLimit int) (io.ReadCloser, error) {
	if componentBytesLimit != 0 && file.UncompressedSize64 > uint64(componentBytesLimit) {
		return nil, fmt.Errorf("component %q exceeds decompressed size limit of %d bytes", file.Name, componentBytesLimit)
	} else if componentReader, err := file.Open(); err != nil {
		return nil, err
	} else {

		if componentBytesLimit != 0 {
			return bundleComponentReadCloser{
				Reader: io.LimitReader(componentReader, int64(componentBytesLimit)),
				Closer: componentReader,
			}, nil
		} else {
			return componentReader, nil
		}
	}
}

func validateZipBundle(payload ExtensionPayload) error {
	if len(payload.GraphRelationshipFindings) > 0 && payload.PZRules == nil {
		return fmt.Errorf("extension declares relationship findings and requires a %q component", bundleFileNamePzRules)
	} else if len(payload.GraphRelationshipFindings) > 0 && len(*payload.PZRules) == 0 {
		return fmt.Errorf("extension declares relationship findings and %q must contain at least one rule", bundleFileNamePzRules)
	}
	return nil
}

// extractExtensionDataFromJSON - extracts a ExtensionPayload from the incoming payload. Will return an error
// if the decoder fails to decode the payload.
func extractExtensionDataFromJSON(payload io.Reader) (ExtensionPayload, error) {
	var graphExtension ExtensionPayload

	if normFile, err := bomenc.NormalizeToUTF8(payload); err != nil {
		return graphExtension, fmt.Errorf("failed to normalize json payload: %w", err)
	} else if err = json.NewDecoder(normFile).Decode(&graphExtension); err != nil {
		return graphExtension, fmt.Errorf("unable to decode graph extension payload: %w", err)
	}

	return graphExtension, nil
}

// extractPZRulesFromJSON extracts PZ rules from the incoming component payload. It returns an error if the decoder
// fails to decode the payload.
func extractPZRulesFromJSON(payload io.Reader) (*PZRulesPayload, error) {
	var (
		// Contains the json tag for unmarshalling.
		graphExtension ExtensionPayload
		// Saves a non-nil slice to the extension payload, which determines whether the file has been seen.
		nilPZRules PZRulesPayload
	)

	if normFile, err := bomenc.NormalizeToUTF8(payload); err != nil {
		return nil, fmt.Errorf("failed to normalize %s: %w", bundleFileNamePzRules, err)
	} else if err = json.NewDecoder(normFile).Decode(&graphExtension); err != nil {
		return nil, fmt.Errorf("unable to decode %s: %w", bundleFileNamePzRules, err)
	}

	if graphExtension.PZRules == nil {
		graphExtension.PZRules = &nilPZRules
	}

	return graphExtension.PZRules, nil
}

// extractSavedQueriesFromJSON - extracts saved queries from the incoming payload. Will return an error if the decoder
// fails to decode the payload.
func extractSavedQueriesFromJSON(payload io.Reader) (*SavedQueriesPayload, error) {
	var (
		// contains the json tag for unmarshall
		graphExtension ExtensionPayload
		// saves a nil slice to the extension payload which determines if the file has been seen
		nilSavedQueries SavedQueriesPayload
	)

	if normFile, err := bomenc.NormalizeToUTF8(payload); err != nil {
		return nil, fmt.Errorf("failed to normalize %s: %w", bundleFileNameSavedQueries, err)
	} else if err = json.NewDecoder(normFile).Decode(&graphExtension); err != nil {
		return nil, fmt.Errorf("unable to decode %s: %w", bundleFileNameSavedQueries, err)
	}

	if graphExtension.SavedQueries == nil {
		graphExtension.SavedQueries = &nilSavedQueries
	}

	return graphExtension.SavedQueries, nil
}

func validateSchemaComponent(payload ExtensionPayload) error {
	var invalidComponents []string

	if payload.PZRules != nil {
		invalidComponents = append(invalidComponents, bundleFileNamePzRules)
	}
	if payload.SavedQueries != nil {
		invalidComponents = append(invalidComponents, bundleFileNameSavedQueries)
	}

	if len(invalidComponents) > 0 {
		return fmt.Errorf("%s must not embed optional components: %s", bundleFileNameSchema, strings.Join(invalidComponents, ", "))
	}

	return nil
}

// extractBundleFromZip - returns a ExtensionPayload assembled from a ZIP archive. The archive must contain a
// schema.json component and may contain the optional pz_rules.json and saved_queries.json components
func extractBundleFromZip(payload io.Reader, componentBytesLimit int) (ExtensionPayload, error) {
	var (
		extension     ExtensionPayload
		archiveBytes  []byte
		zipReader     *zip.Reader
		schemaDecoded bool // Root schema decoded and accepted.
		schemaPresent bool // Schema exists, including rejected files.
		errs          []error
		err           error
	)

	if archiveBytes, err = io.ReadAll(payload); err != nil {
		return extension, fmt.Errorf("failed to read zip payload: %w", err)
	} else if zipReader, err = zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes))); err != nil {
		return extension, fmt.Errorf("unable to open zip archive: %w", err)
	}

	for _, file := range zipReader.File {
		if file.Name == "__MACOSX" || strings.HasPrefix(file.Name, "__MACOSX/") {
			continue
		}
		if file.FileInfo().IsDir() {
			if strings.Contains(strings.TrimSuffix(file.Name, "/"), "/") {
				errs = append(errs, fmt.Errorf("unexpected directory %q in zip archive", file.Name))
			}
			continue
		}
		if strings.HasPrefix(file.Name, ".") && !strings.Contains(file.Name, "/") {
			continue
		}
		var fileBaseName = path.Base(file.Name)
		if fileBaseName == bundleFileNameSchema {
			schemaPresent = true
		}
		if !fs.ValidPath(file.Name) || strings.Count(file.Name, "/") > 1 {
			errs = append(errs, fmt.Errorf("unexpected file %q in zip archive", file.Name))
			continue
		}
		if err = decodeFileIntoPayload(&extension, &schemaDecoded, file, componentBytesLimit); err != nil {
			errs = append(errs, err)
		}
	}

	if !schemaPresent {
		errs = append(errs, fmt.Errorf("required component %q not found in extension bundle", bundleFileNameSchema))
	} else if schemaDecoded {
		if err = validateZipBundle(extension); err != nil {
			errs = append(errs, err)
		}
	}

	return extension, errors.Join(errs...)
}

func decodeFileIntoPayload(extension *ExtensionPayload, schemaDecoded *bool, file *zip.File, componentBytesLimit int) error {
	// instead of switching on the filename, we could open each file and inspect for known keys. This is nice and simple though.
	switch path.Base(file.Name) {
	case bundleFileNameSchema:
		if *schemaDecoded {
			return fmt.Errorf("duplicate component %q in zip archive", bundleFileNameSchema)
		} else if reader, err := openBundleComponent(file, componentBytesLimit); err != nil {
			return fmt.Errorf("unable to open %s in zip archive: %w", bundleFileNameSchema, err)
		} else {
			defer reader.Close()
			if schema, err := extractExtensionDataFromJSON(reader); err != nil {
				return err
			} else if err = validateSchemaComponent(schema); err != nil {
				return err
			} else {
				// We cannot guarantee the order of files in the zip archive, so we need to merge PZRules and SavedQueries into the schema if they were already extracted.
				schema.PZRules = extension.PZRules
				schema.SavedQueries = extension.SavedQueries
				*extension = schema
				*schemaDecoded = true
			}
		}
	case bundleFileNamePzRules:
		if extension.PZRules != nil {
			return fmt.Errorf("duplicate component %q in zip archive", bundleFileNamePzRules)
		} else if reader, err := openBundleComponent(file, componentBytesLimit); err != nil {
			return fmt.Errorf("unable to open %s in zip archive: %w", bundleFileNamePzRules, err)
		} else {
			defer reader.Close()
			if rules, err := extractPZRulesFromJSON(reader); err != nil {
				return err
			} else {
				extension.PZRules = rules
			}
		}
	case bundleFileNameSavedQueries:
		if extension.SavedQueries != nil {
			return fmt.Errorf("duplicate component %q in zip archive", bundleFileNameSavedQueries)
		} else if reader, err := openBundleComponent(file, componentBytesLimit); err != nil {
			return fmt.Errorf("unable to open %s in zip archive: %w", bundleFileNameSavedQueries, err)
		} else {
			defer reader.Close()
			if queries, err := extractSavedQueriesFromJSON(reader); err != nil {
				return err
			} else {
				extension.SavedQueries = queries
			}
		}
	default:
		switch componentName := path.Base(file.Name); componentName {
		case bundleFileNameSchema, bundleFileNamePzRules, bundleFileNameSavedQueries:
			return fmt.Errorf("component %q must be at the ZIP root; found %q", componentName, file.Name)
		default:
			return fmt.Errorf("unexpected file %q in zip archive", file.Name)
		}
	}

	return nil
}
