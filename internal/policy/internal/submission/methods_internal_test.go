package submission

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

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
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
	data, err := os.ReadFile("../../../ory/kratosapi/api.json")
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

func TestSubmitMethods(t *testing.T) {
	t.Run("method와 필드를 이름 순으로, 필드의 JSON 형식과 함께 돌려준다", func(t *testing.T) {
		got := Methods(layout.SettingsSubmitPath)
		var methods []string
		for _, m := range got {
			methods = append(methods, m.Method)
		}
		require.Equal(t, []string{"lookup_secret", "oidc", "passkey", "password", "profile", "saml", "totp", "webauthn"}, methods)
		require.Equal(t, []Field{
			{"csrf_token", "문자열"}, {"method", "문자열"}, {"totp_code", "문자열"}, {"totp_unlink", "불리언"}, {"transient_payload", "객체"},
		}, got[6].Fields)
	})
	t.Run("제출 경로가 아니면 빈 목록이다", func(t *testing.T) {
		require.Empty(t, Methods("/self-service/login/api"))
	})
}

func TestRefusedFields(t *testing.T) {
	for path, methods := range refusedFields {
		for method, names := range methods {
			t.Run(path+" "+method+"의 받지 않는 필드는 제출 본문 타입에 있고 Methods에는 없다", func(t *testing.T) {
				typ := submitBodyTypes[path][method]
				require.NotNil(t, typ)
				var tags []string
				for i := range typ.NumField() {
					tag, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
					tags = append(tags, tag)
				}
				var listed []string
				for _, m := range Methods(path) {
					if m.Method == method {
						for _, f := range m.Fields {
							listed = append(listed, f.Name)
						}
					}
				}
				require.NotEmpty(t, listed)
				for _, name := range names {
					assert.Contains(t, tags, name)
					assert.NotContains(t, listed, name)
				}
			})
		}
	}
}
