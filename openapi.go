package gorf

import (
	"html/template"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// document gathers the resources registered on a project's routers and
// describes them as OpenAPI 3.
type document struct {
	title   string
	version string

	mu        sync.Mutex
	resources []resourceDoc
}

// resourceDoc is what the document needs to know about one ViewSet.
type resourceDoc struct {
	name      string
	path      string
	actions   []Action
	fields    []fieldInfo
	computed  []string
	filters   []fieldInfo
	search    bool
	orderable []string
	// cursor is set when the store pages by cursor and does not count.
	cursor bool
}

func (d *document) add(r resourceDoc) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.resources = append(d.resources, r)
}

type object = map[string]any

// build writes the OpenAPI document.
func (d *document) build() object {
	d.mu.Lock()
	defer d.mu.Unlock()

	paths := object{}
	schemas := object{"Error": errorSchema()}
	for _, r := range d.resources {
		schemas[r.name] = modelSchema(r.fields, r.computed)
		collection, item := object{}, object{}
		for _, action := range r.actions {
			switch action {
			case ActionList:
				collection["get"] = r.operation("List", listParameters(r), nil, "200", pageSchema(r.name))
			case ActionCreate:
				collection["post"] = r.operation("Create", nil, ref(r.name), "201", ref(r.name))
			case ActionRetrieve:
				item["get"] = r.operation("Retrieve", idParameter(), nil, "200", ref(r.name))
			case ActionUpdate:
				item["put"] = r.operation("Replace", idParameter(), ref(r.name), "200", ref(r.name))
				item["patch"] = r.operation("Change", idParameter(), ref(r.name), "200", ref(r.name))
			case ActionDelete:
				item["delete"] = r.operation("Delete", idParameter(), nil, "204", nil)
			}
		}
		if len(collection) > 0 {
			paths[openAPIPath(r.path)] = collection
		}
		if len(item) > 0 {
			paths[openAPIPath(r.path)+"/{id}"] = item
		}
	}
	return object{
		"openapi":    "3.0.3",
		"info":       object{"title": d.title, "version": d.version},
		"paths":      paths,
		"components": object{"schemas": schemas},
	}
}

// openAPIPath writes Gin's /users/:id as OpenAPI's /users/{id}.
func openAPIPath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ":") || strings.HasPrefix(part, "*") {
			parts[i] = "{" + part[1:] + "}"
		}
	}
	return strings.Join(parts, "/")
}

// operation describes one method of one path.
func (r resourceDoc) operation(verb string, parameters []object, body object, status string, reply object) object {
	op := object{
		"tags":        []string{r.name},
		"summary":     verb + " " + r.name,
		"operationId": strings.ToLower(verb) + r.name,
	}
	if len(parameters) > 0 {
		op["parameters"] = parameters
	}
	if body != nil {
		op["requestBody"] = object{"required": true, "content": jsonContent(body)}
	}
	success := object{"description": "Success"}
	if reply != nil {
		success["content"] = jsonContent(reply)
	}
	op["responses"] = object{
		status:    success,
		"default": object{"description": "Error", "content": jsonContent(ref("Error"))},
	}
	return op
}

func jsonContent(schema object) object {
	return object{"application/json": object{"schema": schema}}
}

func ref(name string) object {
	return object{"$ref": "#/components/schemas/" + name}
}

func idParameter() []object {
	return []object{{"name": "id", "in": "path", "required": true, "schema": object{"type": "string"}}}
}

func queryParameter(name, description string, schema object) object {
	return object{"name": name, "in": "query", "description": description, "schema": schema}
}

// listParameters are the query parameters a list request understands.
func listParameters(r resourceDoc) []object {
	params := []object{queryParameter("page", "The page to return, from 1.", object{"type": "integer", "minimum": 1})}
	if r.cursor {
		params = []object{queryParameter("cursor", "Where the page starts: taken from the next of the page before.", object{"type": "string"})}
	}
	params = append(params, queryParameter("page_size", "How many results a page holds.", object{"type": "integer", "minimum": 1}))
	if r.search {
		params = append(params, queryParameter("search", "Text to look for.", object{"type": "string"}))
	}
	if len(r.orderable) > 0 {
		params = append(params, queryParameter("ordering",
			"Fields to sort by, separated by commas; a leading - sorts descending. One of: "+
				strings.Join(r.orderable, ", ")+".", object{"type": "string"}))
	}
	for _, f := range r.filters {
		params = append(params, queryParameter(f.json, "Keep the results with this "+f.json+".", typeSchema(f.typ)))
	}
	return params
}

func pageSchema(name string) object {
	link := object{"type": "string", "nullable": true}
	return object{
		"type": "object",
		"properties": object{
			"count":    object{"type": "integer"},
			"next":     link,
			"previous": link,
			"results":  object{"type": "array", "items": ref(name)},
		},
	}
}

func errorSchema() object {
	return object{
		"type": "object",
		"properties": object{
			"status":  object{"type": "integer"},
			"message": object{"type": "string"},
			"fields":  object{"type": "object", "additionalProperties": object{"type": "string"}},
		},
	}
}

// modelSchema describes a model by its fields.
func modelSchema(fields []fieldInfo, computed []string) object {
	properties := object{}
	var required []string
	for _, f := range fields {
		if f.excluded {
			continue
		}
		schema := typeSchema(f.typ)
		if f.readOnly {
			schema["readOnly"] = true
		}
		if f.writeOnly {
			schema["writeOnly"] = true
		}
		if f.text {
			// Still a string to a client; a page that draws a form
			// from the document gives it room.
			schema["x-gorf-text"] = true
		}
		properties[f.json] = schema
		if f.required && !f.readOnly {
			required = append(required, f.json)
		}
	}
	// A computed field can be of any type, so only its name is known.
	for _, name := range computed {
		properties[name] = object{"readOnly": true}
	}
	out := object{"type": "object", "properties": properties}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

// typeSchema describes a Go type as JSON has it.
func typeSchema(t reflect.Type) object {
	if t.Kind() == reflect.Pointer {
		schema := typeSchema(t.Elem())
		schema["nullable"] = true
		return schema
	}
	if t == timeType {
		return object{"type": "string", "format": "date-time"}
	}
	switch t.Kind() {
	case reflect.Bool:
		return object{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return object{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return object{"type": "number"}
	case reflect.String:
		return object{"type": "string"}
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return object{"type": "string", "format": "byte"}
		}
		return object{"type": "array", "items": typeSchema(t.Elem())}
	default:
		return object{"type": "object"}
	}
}

var docsTemplate = template.Must(template.New("docs").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{{.}}</title>
<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head>
<body>
<div id="docs"></div>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url: "/openapi.json", dom_id: "#docs"})</script>
</body>
</html>
`))

// docsPage shows the OpenAPI document as a page to browse and try the API
// from. The page loads Swagger UI from unpkg.com.
func docsPage(title string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Status(http.StatusOK)
		_ = docsTemplate.Execute(c.Writer, title)
	}
}
