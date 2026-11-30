package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sampleSpec = `{
  "openapi": "3.0.3",
  "info": {"title": "API", "version": "v1", "description": "설명"},
  "paths": {"/a": {"get": {"description": "경로"}}},
  "components": {
    "securitySchemes": {"key": {"type": "apiKey"}},
    "schemas": {
      "root": {
        "title": "루트", "description": "루트 설명", "type": "object",
        "properties": {
          "title": {"type": "string", "description": "속성 설명"},
          "description": {"type": "string", "example": {"description": "예시 값"}},
          "child": {"$ref": "#/components/schemas/child"},
          "list": {"type": "array", "items": {"title": "항목", "$ref": "#/components/schemas/item"}},
          "big": {"type": "integer", "maximum": 9223372036854775807}
        }
      },
      "child": {"description": "자식", "allOf": [{"description": "부분", "type": "object"}], "additionalProperties": {"title": "값"}},
      "item": {"type": "string", "enum": ["<a&b>"]},
      "unused": {"type": "string"}
    }
  }
}`

const sampleStripped = `{
  "components": {
    "schemas": {
      "child": {
        "additionalProperties": {},
        "allOf": [
          {
            "type": "object"
          }
        ]
      },
      "item": {
        "enum": [
          "<a&b>"
        ],
        "type": "string"
      },
      "root": {
        "properties": {
          "big": {
            "maximum": 9223372036854775807,
            "type": "integer"
          },
          "child": {
            "$ref": "#/components/schemas/child"
          },
          "description": {
            "example": {
              "description": "예시 값"
            },
            "type": "string"
          },
          "list": {
            "items": {
              "$ref": "#/components/schemas/item"
            },
            "type": "array"
          },
          "title": {
            "type": "string"
          }
        },
        "type": "object"
      }
    }
  },
  "info": {
    "title": "API",
    "version": "v1"
  },
  "openapi": "3.0.3"
}
`

func TestStrip(t *testing.T) {
	t.Run("고른 스키마와 참조만 남기고 스키마의 description과 title을 뺀다", func(t *testing.T) {
		out, err := strip([]byte(sampleSpec), []string{"root"}, nil)
		require.NoError(t, err)
		assert.Equal(t, sampleStripped, string(out))
	})
	t.Run("없는 스키마를 고르면 오류다", func(t *testing.T) {
		_, err := strip([]byte(sampleSpec), []string{"missing"}, nil)
		assert.Error(t, err)
	})
	t.Run("만든 명세를 다시 넣으면 같은 명세가 나온다", func(t *testing.T) {
		out, err := strip([]byte(sampleStripped), []string{"root"}, nil)
		require.NoError(t, err)
		assert.Equal(t, sampleStripped, string(out))
	})
}

func TestCommittedSpecs(t *testing.T) {
	for _, path := range []string{"../../internal/ory/kratosapi/api.json", "../../internal/consent/internal/hydraapi/api.json"} {
		t.Run(path+"는 apispec이 만든 형태 그대로다", func(t *testing.T) {
			committed, err := os.ReadFile(path)
			require.NoError(t, err)
			var doc struct {
				Components struct {
					Schemas map[string]any `json:"schemas"`
				} `json:"components"`
			}
			require.NoError(t, json.Unmarshal(committed, &doc))
			var names []string
			for name := range doc.Components.Schemas {
				names = append(names, name)
			}
			slices.Sort(names)
			out, err := strip(committed, names, nil)
			require.NoError(t, err)
			assert.Equal(t, string(committed), string(out), "go run ./cmd/apispec로 다시 만든다(generate.go)")
		})
	}
}

const sampleSubmitSpec = `{
  "openapi": "3.0.3",
  "info": {"title": "API", "version": "v1"},
  "components": {"schemas": {
    "body": {"oneOf": [{"$ref": "#/components/schemas/withPassword"}], "discriminator": {"propertyName": "method"}},
    "withPassword": {
      "type": "object", "required": ["method", "password"],
      "properties": {
        "method": {"type": "string"},
        "traits": {"type": "object"},
        "nested": {"type": "object", "properties": {"a": {"type": "string"}}}
      }
    },
    "other": {"type": "object", "required": ["x"], "properties": {"x": {"type": "object"}}}
  }}
}`

func TestStripSubmit(t *testing.T) {
	out, err := strip([]byte(sampleSubmitSpec), []string{"body", "other"}, []string{"body"})
	require.NoError(t, err)
	var doc struct {
		Components struct {
			Schemas map[string]map[string]any `json:"schemas"`
		} `json:"components"`
	}
	require.NoError(t, json.Unmarshal(out, &doc))
	schemas := doc.Components.Schemas
	t.Run("제출 본문 oneOf가 고르는 스키마는 required를 빼고 하위 속성이 없는 객체 속성만 jsontext.Value로 생성하게 한다", func(t *testing.T) {
		password := schemas["withPassword"]
		assert.NotContains(t, password, "required")
		props := password["properties"].(map[string]any)
		assert.Equal(t, "jsontext.Value", props["traits"].(map[string]any)["x-go-type"])
		assert.Equal(t, map[string]any{"path": "encoding/json/jsontext"}, props["traits"].(map[string]any)["x-go-type-import"])
		assert.NotContains(t, props["nested"], "x-go-type")
		assert.NotContains(t, props["method"], "x-go-type")
	})
	t.Run("제출 본문이 고르지 않는 스키마는 바꾸지 않는다", func(t *testing.T) {
		assert.Equal(t, []any{"x"}, schemas["other"]["required"])
	})
	t.Run("-schemas로 고르지 않은 제출 본문은 오류다", func(t *testing.T) {
		_, err := strip([]byte(sampleSubmitSpec), []string{"other"}, []string{"body"})
		assert.Error(t, err)
	})
}
