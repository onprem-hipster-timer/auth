package policy

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// 제출 경로마다 Kratos 명세에서 method로 제출 본문을 고르는 oneOf 스키마.
var submitBodySchemas = map[string]string{
	layout.LoginSubmitPath:        "updateLoginFlowBody",
	layout.RegistrationSubmitPath: "updateRegistrationFlowBody",
	layout.SettingsSubmitPath:     "updateSettingsFlowBody",
	layout.VerificationSubmitPath: "updateVerificationFlowBody",
	layout.RecoverySubmitPath:     "updateRecoveryFlowBody",
}

// apiSchema는 api.json 스키마 중 이 테스트가 보는 값이다.
type apiSchema struct {
	OneOf []struct {
		Ref string `json:"$ref"`
	} `json:"oneOf"`
	Discriminator struct {
		PropertyName string            `json:"propertyName"`
		Mapping      map[string]string `json:"mapping"`
	} `json:"discriminator"`
	Properties map[string]struct {
		Type string `json:"type"`
	} `json:"properties"`
}

func TestSubmitBodyTypesMatchSpec(t *testing.T) {
	data, err := os.ReadFile("../kratosapi/api.json")
	require.NoError(t, err)
	var spec struct {
		Components struct {
			Schemas map[string]apiSchema `json:"schemas"`
		} `json:"components"`
	}
	require.NoError(t, json.Unmarshal(data, &spec))
	schemas := spec.Components.Schemas
	require.Len(t, submitBodyTypes, len(submitBodySchemas))
	for path, union := range submitBodySchemas {
		body := schemas[union]
		t.Run(union+"의 method와 스키마가 submitBodyTypes의 "+path+"와 같다", func(t *testing.T) {
			require.Equal(t, methodField, body.Discriminator.PropertyName)
			var oneOf, mapped []string
			for _, r := range body.OneOf {
				oneOf = append(oneOf, r.Ref)
			}
			for _, ref := range body.Discriminator.Mapping {
				mapped = append(mapped, ref)
			}
			assert.ElementsMatch(t, oneOf, mapped, "oneOf와 mapping")
			methods := map[string]string{}
			for method, ref := range body.Discriminator.Mapping {
				methods[method] = strings.TrimPrefix(ref, "#/components/schemas/")
			}
			var got []string
			for method, typ := range submitBodyTypes[path] {
				got = append(got, method)
				name := methods[method]
				assert.Equal(t, strings.ToUpper(name[:1])+name[1:], typ.Name(), "method %s", method)
			}
			var want []string
			for method := range methods {
				want = append(want, method)
			}
			assert.ElementsMatch(t, want, got)
		})
		for method, name := range body.Discriminator.Mapping {
			name = strings.TrimPrefix(name, "#/components/schemas/")
			t.Run(name+"의 속성이 "+method+" 제출 본문 타입의 필드와 같다", func(t *testing.T) {
				typ := submitBodyTypes[path][method]
				require.NotNil(t, typ)
				assertFieldsMatch(t, typ, schemas[name])
			})
		}
	}
}

// assertFieldsMatch는 제출 본문 타입 typ의 필드가 스키마 schema의 속성과 이름과 형식이 같은지 확인한다.
func assertFieldsMatch(t *testing.T, typ reflect.Type, schema apiSchema) {
	t.Helper()
	var fields []string
	for i := range typ.NumField() {
		f := typ.Field(i)
		tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		fields = append(fields, tag)
		require.Equal(t, reflect.Pointer, f.Type.Kind(), "%s는 받지 않은 것을 나타낼 수 있어야 한다", tag)
		switch schema.Properties[tag].Type {
		case "object":
			assert.Equal(t, reflect.TypeFor[*jsontext.Value](), f.Type, tag)
		case "boolean":
			assert.Equal(t, reflect.Bool, f.Type.Elem().Kind(), tag)
		default:
			assert.Equal(t, "string", schema.Properties[tag].Type, tag)
			assert.Equal(t, reflect.String, f.Type.Elem().Kind(), tag)
		}
	}
	var want []string
	for prop := range schema.Properties {
		want = append(want, prop)
	}
	slices.Sort(fields)
	slices.Sort(want)
	assert.Equal(t, want, fields)
}
