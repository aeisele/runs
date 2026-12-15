package intellij

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// Retain all fields for validation. A struct-only decode would silently
// skip extensions. Limit nesting and node count in addition to the file cap.
type node struct {
	name     string
	attrs    map[string]string
	children []*node
	text     string
}

var invalidXML = errors.New("invalid or unsupported shared XML structure")

func parse(data []byte, workspace bool) ([]*node, error) {
	dec := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	document := new(node)
	stack := []*node{document}
	count := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, invalidXML
		}
		switch t := tok.(type) {
		case xml.StartElement:
			count++
			if count > 10000 || len(stack) > 32 || t.Name.Space != "" {
				return nil, invalidXML
			}
			n := &node{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				if _, dup := n.attrs[a.Name.Local]; dup || a.Name.Space != "" {
					return nil, invalidXML
				}
				n.attrs[a.Name.Local] = a.Value
			}
			// A workspace also holds editor state, local changes and other
			// private data. Never retain their subtrees in the adapter.
			if workspace && (len(stack) == 2 && (n.name != "component" || n.attrs["name"] != "RunManager") ||
				len(stack) == 3 && n.name != "configuration") {
				if err := dec.Skip(); err != nil {
					return nil, invalidXML
				}
				continue
			}
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, n)
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				current := stack[len(stack)-1]
				// Only standalone boolean text is meaningful. Never splice
				// fragments around comments or nested extension elements.
				v := string(bytes.TrimSpace(t))
				if current.text == "" && (v == "true" || v == "false") {
					current.text = v
				} else {
					current.text = "other"
				}
			}
		case xml.Directive:
			return nil, invalidXML
		case xml.ProcInst:
			if t.Target != "xml" || count != 0 {
				return nil, invalidXML
			}
		}
	}
	if document.text != "" || len(document.children) != 1 {
		return nil, invalidXML
	}
	root := document.children[0]
	if workspace {
		if root.name != "project" || len(root.children) > 1 {
			return nil, invalidXML
		}
		if len(root.children) == 0 {
			return nil, nil
		}
		return root.children[0].children, nil
	}
	if root.name == "configuration" {
		return document.children, nil
	}
	if root.name != "component" || root.text != "" || len(root.children) == 0 || len(root.attrs) > 1 {
		return nil, invalidXML
	}
	for k, v := range root.attrs {
		if k != "name" || v != "ProjectRunConfigurationManager" {
			return nil, invalidXML
		}
	}
	for _, n := range root.children {
		if n.name != "configuration" {
			return nil, invalidXML
		}
	}
	return root.children, nil
}

func (n *node) present(k string) bool {
	_, ok := n.attrs[k]
	return ok
}

func (n *node) nonempty(k string) bool {
	return strings.TrimSpace(n.attrs[k]) != ""
}
