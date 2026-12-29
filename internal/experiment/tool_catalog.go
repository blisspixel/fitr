package experiment

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/blisspixel/fitr/internal/boundedio"
	"github.com/blisspixel/fitr/internal/eval"
	"github.com/blisspixel/fitr/internal/ollama"
	"github.com/blisspixel/fitr/internal/strictjson"
)

const (
	// MaxToolCatalogBytes bounds saved MCP tools/list JSON files read from disk.
	MaxToolCatalogBytes = 4 << 20
	// MaxToolCatalogTools bounds the number of tools accepted from one saved catalog.
	MaxToolCatalogTools = 512
	// MaxToolCatalogNameLen bounds a single MCP tool identifier.
	MaxToolCatalogNameLen = 128

	maxSchemaInspectDepth = 32
)

var complexJSONSchemaKeywords = map[string]struct{}{
	"$defs":                 {},
	"$ref":                  {},
	"allOf":                 {},
	"anyOf":                 {},
	"dependentSchemas":      {},
	"else":                  {},
	"if":                    {},
	"oneOf":                 {},
	"patternProperties":     {},
	"then":                  {},
	"unevaluatedProperties": {},
}

// ToolCatalogSummary holds privacy-preserving metadata about a saved MCP
// tools/list catalog. Tool names, descriptions, and local file paths are never
// included.
type ToolCatalogSummary struct {
	CatalogSHA256          string   `json:"catalog_sha256"`
	ToolCount              int      `json:"tool_count"`
	SchemaBytes            int      `json:"schema_bytes"`
	RawBytes               int      `json:"raw_bytes"`
	ComplexSchemaToolCount int      `json:"complex_schema_tool_count,omitempty"`
	ComplexSchemaKeywords  []string `json:"complex_schema_keywords,omitempty"`
}

// ParsedToolCatalog holds both the privacy-safe summary for reports and the
// runtime-ready tool list kept in memory during live trials only.
type ParsedToolCatalog struct {
	Summary ToolCatalogSummary
	Tools   []ollama.Tool
}

type canonicalMCPTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"inputSchema"`
}

// LoadToolCatalog reads and strictly validates a saved MCP tools/list JSON file.
func LoadToolCatalog(path string) (ParsedToolCatalog, error) {
	raw, err := boundedio.ReadFile(path, MaxToolCatalogBytes)
	if err != nil {
		return ParsedToolCatalog{}, fmt.Errorf("read catalog: %w", err)
	}
	return ParseToolCatalog(raw)
}

// ParseToolCatalog parses a saved MCP 2026-07-28 ListToolsResult (or a JSON-RPC
// 2.0 response envelope wrapping one) using strictjson. Paginated catalogs with
// a non-empty nextCursor, duplicate tool names, missing object inputSchema, or
// names colliding with the generated target tool are refused.
func ParseToolCatalog(raw []byte) (ParsedToolCatalog, error) {
	if len(raw) == 0 {
		return ParsedToolCatalog{}, errors.New("empty catalog JSON")
	}
	if len(raw) > MaxToolCatalogBytes {
		return ParsedToolCatalog{}, fmt.Errorf("catalog exceeds %d bytes", MaxToolCatalogBytes)
	}
	if err := strictjson.Validate(raw); err != nil {
		return ParsedToolCatalog{}, fmt.Errorf("invalid catalog JSON: %w", err)
	}
	listObj, err := unwrapListToolsObject(raw)
	if err != nil {
		return ParsedToolCatalog{}, err
	}
	rawTools, err := extractToolsArray(listObj)
	if err != nil {
		return ParsedToolCatalog{}, err
	}
	return buildParsedToolCatalog(raw, rawTools)
}

func unwrapListToolsObject(raw []byte) (map[string]json.RawMessage, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || top == nil {
		return nil, errors.New("catalog must be a JSON object")
	}
	if _, hasErr := top["error"]; hasErr {
		return nil, errors.New("catalog JSON-RPC envelope contains an error")
	}
	if resRaw, hasResult := top["result"]; hasResult {
		var nested map[string]json.RawMessage
		if err := json.Unmarshal(resRaw, &nested); err != nil || nested == nil {
			return nil, errors.New("catalog JSON-RPC result must be an object")
		}
		return nested, nil
	}
	return top, nil
}

func extractToolsArray(obj map[string]json.RawMessage) ([]json.RawMessage, error) {
	if cursorRaw, ok := obj["nextCursor"]; ok {
		var cursor *string
		if err := json.Unmarshal(cursorRaw, &cursor); err != nil {
			return nil, errors.New("catalog nextCursor must be a string or null")
		}
		if cursor != nil && strings.TrimSpace(*cursor) != "" {
			return nil, errors.New("catalog is truncated (non-empty nextCursor); join all pages before saving")
		}
	}
	toolsRaw, ok := obj["tools"]
	if !ok {
		return nil, errors.New("catalog is missing required tools array")
	}
	var rawTools []json.RawMessage
	if err := json.Unmarshal(toolsRaw, &rawTools); err != nil {
		return nil, errors.New("catalog tools field must be a JSON array")
	}
	if len(rawTools) == 0 {
		return nil, errors.New("catalog tools array is empty")
	}
	if len(rawTools) > MaxToolCatalogTools {
		return nil, fmt.Errorf("catalog has %d tools, exceeding limit %d", len(rawTools), MaxToolCatalogTools)
	}
	return rawTools, nil
}

func buildParsedToolCatalog(raw []byte, rawTools []json.RawMessage) (ParsedToolCatalog, error) {
	seenNames := make(map[string]struct{}, len(rawTools))
	tools := make([]ollama.Tool, 0, len(rawTools))
	canonical := make([]canonicalMCPTool, 0, len(rawTools))
	allKeywords := make(map[string]struct{})
	complexToolCount := 0

	for idx, item := range rawTools {
		tool, canon, keywords, err := parseOneMCPTool(item, idx, seenNames)
		if err != nil {
			return ParsedToolCatalog{}, err
		}
		if len(keywords) > 0 {
			complexToolCount++
			for kw := range keywords {
				allKeywords[kw] = struct{}{}
			}
		}
		tools = append(tools, tool)
		canonical = append(canonical, canon)
	}

	sort.Slice(canonical, func(i, j int) bool { return canonical[i].Name < canonical[j].Name })
	canonBytes, err := json.Marshal(struct {
		Tools []canonicalMCPTool `json:"tools"`
	}{Tools: canonical})
	if err != nil {
		return ParsedToolCatalog{}, fmt.Errorf("canonicalize catalog: %w", err)
	}
	schemaBytes, err := json.Marshal(canonical)
	if err != nil {
		return ParsedToolCatalog{}, fmt.Errorf("measure catalog schema bytes: %w", err)
	}
	keywordList := make([]string, 0, len(allKeywords))
	for kw := range allKeywords {
		keywordList = append(keywordList, kw)
	}
	slices.Sort(keywordList)

	return ParsedToolCatalog{
		Summary: ToolCatalogSummary{
			CatalogSHA256:          fmt.Sprintf("sha256:%x", sha256.Sum256(canonBytes)),
			ToolCount:              len(tools),
			SchemaBytes:            len(schemaBytes),
			RawBytes:               len(raw),
			ComplexSchemaToolCount: complexToolCount,
			ComplexSchemaKeywords:  keywordList,
		},
		Tools: tools,
	}, nil
}

func parseOneMCPTool(raw json.RawMessage, idx int, seenNames map[string]struct{}) (ollama.Tool, canonicalMCPTool, map[string]struct{}, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return ollama.Tool{}, canonicalMCPTool{}, nil, fmt.Errorf("tool[%d] must be a JSON object", idx)
	}
	name, err := parseMCPToolName(fields, idx, seenNames)
	if err != nil {
		return ollama.Tool{}, canonicalMCPTool{}, nil, err
	}
	desc, err := parseOptionalString(fields, "description", idx)
	if err != nil {
		return ollama.Tool{}, canonicalMCPTool{}, nil, err
	}
	schema, err := parseMCPInputSchema(fields, idx)
	if err != nil {
		return ollama.Tool{}, canonicalMCPTool{}, nil, err
	}
	keywords := make(map[string]struct{})
	if err := inspectSchemaKeywords(schema, 0, keywords); err != nil {
		return ollama.Tool{}, canonicalMCPTool{}, nil, fmt.Errorf("tool[%d] inputSchema: %w", idx, err)
	}
	converted := ollama.Tool{
		Type: "function",
		Function: ollama.ToolFunction{
			Name:        name,
			Description: desc,
			Parameters:  schema,
		},
	}
	canon := canonicalMCPTool{
		Name:        name,
		Description: desc,
		InputSchema: schema,
	}
	return converted, canon, keywords, nil
}

func parseMCPToolName(fields map[string]json.RawMessage, idx int, seenNames map[string]struct{}) (string, error) {
	nameRaw, ok := fields["name"]
	if !ok {
		return "", fmt.Errorf("tool[%d] is missing required name", idx)
	}
	var name string
	if err := json.Unmarshal(nameRaw, &name); err != nil {
		return "", fmt.Errorf("tool[%d] name must be a string", idx)
	}
	if name == "" || len(name) > MaxToolCatalogNameLen {
		return "", fmt.Errorf("tool[%d] name length must be 1..%d", idx, MaxToolCatalogNameLen)
	}
	for _, r := range name {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", fmt.Errorf("tool[%d] name contains whitespace or control characters", idx)
		}
	}
	if strings.EqualFold(name, eval.CatalogTargetToolName) {
		return "", fmt.Errorf("tool[%d] collides with generated target tool name", idx)
	}
	lower := strings.ToLower(name)
	if _, dup := seenNames[lower]; dup {
		return "", fmt.Errorf("tool[%d] duplicates an earlier tool name", idx)
	}
	seenNames[lower] = struct{}{}
	return name, nil
}

func parseOptionalString(fields map[string]json.RawMessage, key string, idx int) (string, error) {
	raw, ok := fields[key]
	if !ok {
		return "", nil
	}
	var val *string
	if err := json.Unmarshal(raw, &val); err != nil {
		return "", fmt.Errorf("tool[%d] %s must be a string", idx, key)
	}
	if val == nil {
		return "", nil
	}
	return *val, nil
}

func parseMCPInputSchema(fields map[string]json.RawMessage, idx int) (map[string]any, error) {
	schemaRaw, ok := fields["inputSchema"]
	if !ok {
		return nil, fmt.Errorf("tool[%d] is missing required inputSchema", idx)
	}
	var schema map[string]any
	if err := json.Unmarshal(schemaRaw, &schema); err != nil || schema == nil {
		return nil, fmt.Errorf("tool[%d] inputSchema must be a JSON object", idx)
	}
	schemaType, ok := schema["type"].(string)
	if !ok || schemaType != "object" {
		return nil, fmt.Errorf("tool[%d] inputSchema.type must be \"object\"", idx)
	}
	return schema, nil
}

func inspectSchemaKeywords(v any, depth int, out map[string]struct{}) error {
	if depth > maxSchemaInspectDepth {
		return fmt.Errorf("schema nesting exceeds %d levels", maxSchemaInspectDepth)
	}
	switch node := v.(type) {
	case map[string]any:
		for key, child := range node {
			if _, complexKey := complexJSONSchemaKeywords[key]; complexKey {
				out[key] = struct{}{}
			}
			if err := inspectSchemaKeywords(child, depth+1, out); err != nil {
				return err
			}
		}
	case []any:
		for _, elem := range node {
			if err := inspectSchemaKeywords(elem, depth+1, out); err != nil {
				return err
			}
		}
	}
	return nil
}
