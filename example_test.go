package jsonetto_test

import (
	"encoding/json/v2"
	"fmt"

	"github.com/concertalis/jsonetto"
)

// ExampleObject shows the ordered object: members keep insertion order, Set
// replaces a value in place, and InsertBefore puts a new member beside an
// existing one.
func ExampleObject() {
	obj := jsonetto.NewObject[string]()
	if err := obj.Set("name", "Concertalis"); err != nil {
		panic(err)
	}
	if err := obj.Set("version", "1.0.0"); err != nil {
		panic(err)
	}
	if err := obj.InsertBefore("version", "author", "Phillarmonic"); err != nil {
		panic(err)
	}

	out, err := json.Marshal(obj)
	if err != nil {
		panic(err)
	}

	fmt.Println(string(out))
	fmt.Println(obj.Keys())
	// Output:
	// {"name":"Concertalis","author":"Phillarmonic","version":"1.0.0"}
	// [name author version]
}

// ExampleDecodeDocument shows a typed round trip that retains the source member
// order and, under UnknownRetain, a member the struct does not name.
func ExampleDecodeDocument() {
	type Server struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}

	data := []byte(`{"port":8080,"host":"localhost","tls":true}`)
	doc, err := jsonetto.DecodeDocument[Server](data, jsonetto.DecodeOptions{Unknown: jsonetto.UnknownRetain})
	if err != nil {
		panic(err)
	}

	fmt.Println(doc.Value.Host, doc.Value.Port)
	fmt.Println(string(doc.UnknownFields()["tls"]))

	out, err := jsonetto.Marshal(doc)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(out))
	// Output:
	// localhost 8080
	// true
	// {"port":8080,"host":"localhost","tls":true}
}

// ExampleDocument shows the editable value. The source order survives the
// edit, so a changed field is written where it was.
func ExampleDocument() {
	type User struct {
		Name string `json:"name"`
		Role string `json:"role,omitempty"`
	}

	doc, err := jsonetto.DecodeDocument[User]([]byte(`{"role":"admin","name":"Alice"}`))
	if err != nil {
		panic(err)
	}

	doc.Value.Name = "Bob"
	doc.Value.Role = ""

	out, err := jsonetto.Marshal(doc)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(out))
	// Output:
	// {"name":"Bob"}
}

// ExampleCanonicalize shows the RFC 8785 JSON Canonicalization Scheme form:
// whitespace removed, members sorted and numbers rewritten as ECMAScript
// doubles.
func ExampleCanonicalize() {
	in := []byte(`{ "b" : 2, "a" : 1.0 }`)

	out, err := jsonetto.Canonicalize(in)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(out))

	// Canonicalization is separate from the lexeme-preserving Document path:
	// the caller's input is unchanged.
	fmt.Println(string(in))
	// Output:
	// {"a":1,"b":2}
	// { "b" : 2, "a" : 1.0 }
}
