package apitest

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"reflect"
	"sort"
	"strings"

	"baton/internal/registry"
)

// ExampleForm is a multipart operation's example (registry.RawMultipart):
// Example's path parameters, and its body as a multipart form, each member
// a part of its own (an object or a list as JSON) but those the file part
// gives (tagged form:"file"), then a small file part, last. It returns the
// body and its Content-Type.
func ExampleForm(spec *registry.Spec) (P, []byte, string) {
	params, body := Example(spec)
	fromFile := map[string]string{}
	if f, ok := reflect.TypeOf(spec.In).FieldByName("Body"); ok {
		for _, m := range reflect.VisibleFields(f.Type) {
			if m.Tag.Get("form") == "file" {
				name, _, _ := strings.Cut(m.Tag.Get("json"), ",")
				fromFile[name] = scalarString(m)
			}
		}
	}
	members, _ := body.(map[string]any)
	names := make([]string, 0, len(members))
	for name := range members {
		if _, ok := fromFile[name]; !ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, name := range names {
		value, ok := members[name].(string)
		if !ok {
			b, err := json.Marshal(members[name])
			if err != nil {
				panic(err)
			}
			value = string(b)
		}
		if err := mw.WriteField(name, value); err != nil {
			panic(err)
		}
	}
	filename := "example.txt"
	for _, v := range fromFile {
		filename = v
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		panic(err)
	}
	if _, err := fw.Write([]byte("an example file\n")); err != nil {
		panic(err)
	}
	if err := mw.Close(); err != nil {
		panic(err)
	}
	return params, buf.Bytes(), mw.FormDataContentType()
}
