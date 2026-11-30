// Command apispec는 OpenAPI 명세에서 타입 생성에 쓰는 부분만 남긴 명세를 쓴다. 고정한 버전의 Kratos, Hydra 명세를
// internal/kratosapi, internal/hydraapi의 api.json으로 만들 때 쓴다.
//
//	go run ./cmd/apispec -sha256 <원본 SHA-256> -schemas <스키마,...> <원본 명세> <출력 파일>
//
// 남기는 것은 openapi, info의 title·version, -schemas로 고른 components.schemas의 스키마와 그 스키마가 $ref로 참조하는 스키마다.
// 스키마 객체의 description과 title은 뺀다. 스키마 객체가 아닌 자리(properties의 속성 이름, example, default, enum의 값)는
// 그대로 둔다. 출력은 키를 정렬하고 두 칸으로 들여 쓴 JSON이다.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
)

func main() {
	digest := flag.String("sha256", "", "원본 명세의 SHA-256(16진수). 다르면 쓰지 않는다")
	schemas := flag.String("schemas", "", "남길 스키마 이름(쉼표로 구분)")
	flag.Parse()
	if flag.NArg() != 2 || *schemas == "" {
		log.Fatal("사용법: apispec -sha256 <원본 SHA-256> -schemas <스키마,...> <원본 명세> <출력 파일>")
	}
	in, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	if sum := sha256.Sum256(in); *digest != "" && hex.EncodeToString(sum[:]) != *digest {
		log.Fatalf("원본 명세의 SHA-256이 %s임", hex.EncodeToString(sum[:]))
	}
	out, err := strip(in, strings.Split(*schemas, ","))
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(flag.Arg(1), out, 0o600); err != nil {
		log.Fatal(err)
	}
}

// strip은 명세 spec에서 roots 스키마와 그 참조만 남기고 스키마 객체의 description·title을 뺀 명세다.
func strip(spec []byte, roots []string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(spec))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	components, _ := doc["components"].(map[string]any)
	all, _ := components["schemas"].(map[string]any)
	kept := map[string]any{}
	queue := slices.Clone(roots)
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if _, done := kept[name]; done {
			continue
		}
		schema, ok := all[name].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("components.schemas에 %s가 없음", name)
		}
		stripSchema(schema)
		kept[name] = schema
		queue = append(queue, refs(schema)...)
	}
	info, _ := doc["info"].(map[string]any)
	if info == nil {
		return nil, errors.New("info가 없음")
	}
	out := map[string]any{
		"openapi":    doc["openapi"],
		"info":       map[string]any{"title": info["title"], "version": info["version"]},
		"components": map[string]any{"schemas": kept},
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// stripSchema는 스키마 객체 schema와 그 안의 스키마 객체에서 description과 title을 뺀다.
func stripSchema(schema map[string]any) {
	delete(schema, "description")
	delete(schema, "title")
	for _, key := range []string{"items", "additionalProperties", "not"} {
		if sub, ok := schema[key].(map[string]any); ok {
			stripSchema(sub)
		}
	}
	for _, key := range []string{"allOf", "oneOf", "anyOf"} {
		list, _ := schema[key].([]any)
		for _, item := range list {
			if sub, ok := item.(map[string]any); ok {
				stripSchema(sub)
			}
		}
	}
	properties, _ := schema["properties"].(map[string]any)
	for _, property := range properties {
		if sub, ok := property.(map[string]any); ok {
			stripSchema(sub)
		}
	}
}

const schemaRefPrefix = "#/components/schemas/"

// refs는 value 안의 $ref가 가리키는 스키마 이름이다.
func refs(value any) []string {
	var found []string
	switch v := value.(type) {
	case map[string]any:
		if ref, ok := v["$ref"].(string); ok {
			if name, ok := strings.CutPrefix(ref, schemaRefPrefix); ok {
				found = append(found, name)
			}
		}
		for _, item := range v {
			found = append(found, refs(item)...)
		}
	case []any:
		for _, item := range v {
			found = append(found, refs(item)...)
		}
	}
	return found
}
