package gorf

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

// ViewSet makes a REST resource of a model. Registered at /todos it serves
//
//	GET    /todos       a page of the list
//	POST   /todos       create
//	GET    /todos/:id   retrieve
//	PUT    /todos/:id   replace
//	PATCH  /todos/:id   change the fields that are sent
//	DELETE /todos/:id   delete
//
// The model's own struct tags say how it is read and checked: `json` names
// a field, `binding` validates it as in Gin, and `gorf:"readonly"` marks a
// field that clients see and never set, such as an id. A Serializer says
// more where that is not enough.
//
// Fields are named by their JSON names in FilterFields, SearchFields,
// OrderFields and Ordering.
type ViewSet[T any] struct {
	// Repo stores the model. It is required.
	Repo Repository[T]
	// Name is the resource's name in the OpenAPI document. It defaults to
	// the model's type name.
	Name string
	// Permissions must all allow a request. With none, everything is allowed.
	Permissions []Permission
	// Actions are the ones served. With none, all are.
	Actions []Action
	// PageSize is how many objects a page of the list holds (20 unless
	// set); a client may ask for up to MaxPageSize (100 unless set) with
	// ?page_size=.
	PageSize    int
	MaxPageSize int
	// FilterFields can be filtered on: ?done=true.
	FilterFields []string
	// SearchFields are looked through by ?search=.
	SearchFields []string
	// OrderFields can be sorted on: ?ordering=-created_at,title.
	OrderFields []string
	// Ordering is the order of the list when the request asks for none,
	// written like the ordering parameter.
	Ordering []string
	// Scope narrows what a request can see, as get_queryset does in
	// Django REST framework: the filters it returns are added to the
	// list, and an object that does not pass them is not found, whether
	// it is read, changed or deleted. Fields are named by their JSON
	// names. A request it returns no filters for sees everything.
	//
	//	Scope: func(c *gin.Context) ([]gorf.Filter, error) {
	//		user, _ := gorf.CurrentUser(c)
	//		return []gorf.Filter{{Field: "owner", Value: user.ID()}}, nil
	//	},
	Scope func(c *gin.Context) ([]Filter, error)
	// Serializer says which fields are shown and taken, adds computed
	// ones and checks an object as a whole. Without one, the model's
	// struct tags say it all.
	Serializer *Serializer[T]
}

// Page is one page of a list.
type Page[T any] struct {
	// Count is how many results there are in all. A store that pages by
	// cursor does not count, and leaves it out.
	Count    *int64  `json:"count,omitempty"`
	Next     *string `json:"next"`
	Previous *string `json:"previous"`
	Results  []T     `json:"results"`
}

// resource is a ViewSet with its settings checked and its defaults filled in.
type resource[T any] struct {
	repo        Repository[T]
	abilities   Abilities
	scope       func(*gin.Context) ([]Filter, error)
	all         []fieldInfo // every field, for Scope
	serializer  *Serializer[T]
	computed    []string
	permissions []Permission
	fields      []fieldInfo
	filters     []fieldInfo
	search      []string // Go field names
	orderable   map[string]fieldInfo
	ordering    []Order
	pageSize    int
	maxPageSize int
}

// Register serves the resource at path. It panics if the ViewSet is set up
// wrongly, for instance if it names a field the model does not have: like
// a route registered twice in Gin, that is a mistake to find at startup.
func (v *ViewSet[T]) Register(r *Router, path string) {
	name := v.Name
	if name == "" {
		name = reflect.TypeOf((*T)(nil)).Elem().Name()
	}
	rs, err := v.compile()
	if err != nil {
		panic(fmt.Sprintf("gorf: ViewSet %s: %v", name, err))
	}

	actions := v.Actions
	if len(actions) == 0 {
		actions = []Action{ActionList, ActionCreate, ActionRetrieve, ActionUpdate, ActionDelete}
	}
	item := strings.TrimRight(path, "/") + "/:id"
	for _, action := range actions {
		switch action {
		case ActionList:
			r.GET(path, rs.allowed(action, rs.list))
		case ActionCreate:
			r.POST(path, rs.allowed(action, rs.create))
		case ActionRetrieve:
			r.GET(item, rs.allowed(action, rs.retrieve))
		case ActionUpdate:
			r.PUT(item, rs.allowed(action, rs.update(false)))
			r.PATCH(item, rs.allowed(action, rs.update(true)))
		case ActionDelete:
			r.DELETE(item, rs.allowed(action, rs.remove))
		default:
			panic(fmt.Sprintf("gorf: ViewSet %s: unknown action %q", name, action))
		}
	}

	if r.doc != nil {
		r.doc.add(resourceDoc{
			name:      name,
			path:      joinPath(r.base, path),
			actions:   actions,
			fields:    rs.fields,
			computed:  rs.computed,
			filters:   rs.filters,
			search:    len(rs.search) > 0,
			orderable: v.OrderFields,
			cursor:    !rs.abilities.Numbered,
		})
	}
}

// compile checks the ViewSet's settings against the model.
func (v *ViewSet[T]) compile() (*resource[T], error) {
	if v.Repo == nil {
		return nil, fmt.Errorf("it has no Repo")
	}
	fields := fieldsOf(reflect.TypeOf((*T)(nil)).Elem())
	rs := &resource[T]{
		repo:        v.Repo,
		permissions: v.Permissions,
		fields:      fields,
		orderable:   map[string]fieldInfo{},
		pageSize:    v.PageSize,
		maxPageSize: v.MaxPageSize,
	}
	if v.Serializer != nil {
		shaped, err := v.Serializer.apply(fields)
		if err != nil {
			return nil, err
		}
		rs.fields, rs.serializer, rs.computed = shaped, v.Serializer, v.Serializer.computed()
	}
	if rs.pageSize <= 0 {
		rs.pageSize = 20
	}
	if rs.maxPageSize <= 0 {
		rs.maxPageSize = 100
	}
	if rs.maxPageSize < rs.pageSize {
		rs.maxPageSize = rs.pageSize
	}

	rs.scope, rs.all = v.Scope, fields
	rs.abilities = AbilitiesOf(v.Repo)
	if !rs.abilities.Search && len(v.SearchFields) > 0 {
		return nil, errors.New("SearchFields is set, and the store cannot search")
	}
	if !rs.abilities.Order && len(v.OrderFields)+len(v.Ordering) > 0 {
		return nil, errors.New("OrderFields or Ordering is set, and the store cannot sort")
	}

	for _, name := range v.FilterFields {
		f, ok := findField(fields, name)
		if !ok {
			return nil, fmt.Errorf("the model has no field %q, which FilterFields names", name)
		}
		rs.filters = append(rs.filters, f)
	}
	for _, name := range v.SearchFields {
		f, ok := findField(fields, name)
		if !ok {
			return nil, fmt.Errorf("the model has no field %q, which SearchFields names", name)
		}
		rs.search = append(rs.search, f.name)
	}
	for _, name := range v.OrderFields {
		f, ok := findField(fields, name)
		if !ok {
			return nil, fmt.Errorf("the model has no field %q, which OrderFields names", name)
		}
		rs.orderable[name] = f
	}
	for _, term := range v.Ordering {
		name, desc := orderTerm(term)
		f, ok := findField(fields, name)
		if !ok {
			return nil, fmt.Errorf("the model has no field %q, which Ordering names", name)
		}
		rs.ordering = append(rs.ordering, Order{Field: f.name, Desc: desc})
	}
	return rs, nil
}

// orderTerm splits "-created_at" into the field and whether it is descending.
func orderTerm(term string) (name string, desc bool) {
	term = strings.TrimSpace(term)
	return strings.TrimPrefix(term, "-"), strings.HasPrefix(term, "-")
}

// allowed runs the handler only if every permission allows the action.
func (rs *resource[T]) allowed(action Action, handler gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		for _, permission := range rs.permissions {
			if err := permission(c, action); err != nil {
				Fail(c, err)
				return
			}
		}
		handler(c)
	}
}

func (rs *resource[T]) list(c *gin.Context) {
	query, page, size, err := rs.query(c)
	if err != nil {
		Fail(c, err)
		return
	}
	scope, _, err := rs.scoped(c)
	if err != nil {
		Fail(c, err)
		return
	}
	query.Filters = append(query.Filters, scope...)
	found, err := rs.repo.List(c.Request.Context(), query)
	if err != nil {
		Fail(c, err)
		return
	}
	results := make([]any, len(found.Items))
	for i := range found.Items {
		if results[i], err = rs.show(c, &found.Items[i]); err != nil {
			Fail(c, err)
			return
		}
	}
	out := Page[any]{Results: results}
	switch {
	case !rs.abilities.Numbered:
		if found.Next != "" {
			out.Next = linkWith(c, "cursor", found.Next)
		}
	default:
		out.Count = &found.Total
		if int64(page*size) < found.Total {
			out.Next = linkWith(c, "page", strconv.Itoa(page+1))
		}
		if page > 1 {
			out.Previous = linkWith(c, "page", strconv.Itoa(page-1))
		}
	}
	c.JSON(http.StatusOK, out)
}

// query reads a list request's page, filters, search and ordering.
func (rs *resource[T]) query(c *gin.Context) (q Query, page, size int, err error) {
	page, size = 1, rs.pageSize
	if !rs.abilities.Numbered {
		q.After = c.Query("cursor")
	} else if raw, ok := c.GetQuery("page"); ok {
		if page, err = strconv.Atoi(raw); err != nil || page < 1 {
			return q, 0, 0, Invalid(map[string]string{"page": "must be a whole number, 1 or more"})
		}
	}
	if raw, ok := c.GetQuery("page_size"); ok {
		if size, err = strconv.Atoi(raw); err != nil || size < 1 {
			return q, 0, 0, Invalid(map[string]string{"page_size": "must be a whole number, 1 or more"})
		}
		size = min(size, rs.maxPageSize)
	}
	q.Limit, q.Offset = size, (page-1)*size

	for _, f := range rs.filters {
		raw, ok := c.GetQuery(f.json)
		if !ok {
			continue
		}
		value, err := f.parse(raw)
		if err != nil {
			return q, 0, 0, Invalid(map[string]string{f.json: err.Error()})
		}
		q.Filters = append(q.Filters, Filter{Field: f.name, Value: value})
	}

	if search := strings.TrimSpace(c.Query("search")); search != "" && len(rs.search) > 0 {
		q.Search, q.SearchFields = search, rs.search
	}

	q.Order = rs.ordering
	if raw := c.Query("ordering"); raw != "" {
		q.Order = nil
		for _, term := range strings.Split(raw, ",") {
			name, desc := orderTerm(term)
			f, ok := rs.orderable[name]
			if !ok {
				return q, 0, 0, Invalid(map[string]string{"ordering": fmt.Sprintf("cannot order by %q", name)})
			}
			q.Order = append(q.Order, Order{Field: f.name, Desc: desc})
		}
	}
	return q, page, size, nil
}

// linkWith is the request's own address with one query parameter changed.
func linkWith(c *gin.Context, name, value string) *string {
	u := *c.Request.URL
	values := u.Query()
	values.Set(name, value)
	u.RawQuery = values.Encode()
	link := u.RequestURI()
	return &link
}

func (rs *resource[T]) create(c *gin.Context) {
	obj := new(T)
	if err := rs.read(c, obj, new(T)); err != nil {
		Fail(c, err)
		return
	}
	if err := rs.repo.Create(c.Request.Context(), obj); err != nil {
		Fail(c, err)
		return
	}
	rs.reply(c, http.StatusCreated, obj)
}

// scoped returns the filters Scope asks for, by the model's own field
// names, and where each field is in the struct.
func (rs *resource[T]) scoped(c *gin.Context) ([]Filter, [][]int, error) {
	if rs.scope == nil {
		return nil, nil, nil
	}
	asked, err := rs.scope(c)
	if err != nil {
		return nil, nil, err
	}
	filters, at := make([]Filter, len(asked)), make([][]int, len(asked))
	for i, f := range asked {
		field, ok := findField(rs.all, f.Field)
		if !ok {
			return nil, nil, fmt.Errorf("gorf: Scope names the field %q, which the model does not have", f.Field)
		}
		filters[i], at[i] = Filter{Field: field.name, Value: f.Value}, field.index
	}
	return filters, at, nil
}

// find returns the object with the request's id, if the request's scope
// lets it be seen; otherwise it is not found.
func (rs *resource[T]) find(c *gin.Context) (*T, error) {
	obj, err := rs.repo.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		return nil, err
	}
	filters, at, err := rs.scoped(c)
	if err != nil {
		return nil, err
	}
	for i, f := range filters {
		if !sameValue(reflect.ValueOf(obj).Elem().FieldByIndex(at[i]), f.Value) {
			return nil, ErrNotFound
		}
	}
	return obj, nil
}

// sameValue reports whether a field holds the value, comparing what a
// pointer points to and numbers by what they are, not by their type.
func sameValue(field reflect.Value, want any) bool {
	for field.Kind() == reflect.Pointer {
		if field.IsNil() {
			return want == nil
		}
		field = field.Elem()
	}
	wanted := reflect.ValueOf(want)
	for wanted.IsValid() && wanted.Kind() == reflect.Pointer && !wanted.IsNil() {
		wanted = wanted.Elem()
	}
	if !wanted.IsValid() {
		return false
	}
	return fmt.Sprint(field.Interface()) == fmt.Sprint(wanted.Interface())
}

func (rs *resource[T]) retrieve(c *gin.Context) {
	obj, err := rs.find(c)
	if err != nil {
		Fail(c, err)
		return
	}
	rs.reply(c, http.StatusOK, obj)
}

// update serves PUT, which replaces every field a client may set, and,
// when partial, PATCH, which changes only the fields that were sent.
func (rs *resource[T]) update(partial bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, id := c.Request.Context(), c.Param("id")
		existing, err := rs.find(c)
		if err != nil {
			Fail(c, err)
			return
		}
		// Both start from the stored object, so that what a client can
		// neither see nor send (a field tagged json:"-", such as a
		// password's hash) is kept. A replacement then forgets every
		// field a client may set.
		obj := new(T)
		*obj = *existing
		if !partial {
			clearWritable(rs.fields, obj)
		}
		if err := rs.read(c, obj, existing); err != nil {
			Fail(c, err)
			return
		}
		if err := rs.repo.Update(ctx, id, obj); err != nil {
			Fail(c, err)
			return
		}
		rs.reply(c, http.StatusOK, obj)
	}
}

func (rs *resource[T]) remove(c *gin.Context) {
	if rs.scope != nil {
		if _, err := rs.find(c); err != nil {
			Fail(c, err)
			return
		}
	}
	if err := rs.repo.Delete(c.Request.Context(), c.Param("id")); err != nil {
		Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// read fills obj from the request's JSON body, keeps its read-only fields
// as they are in base, and validates the result.
func (rs *resource[T]) read(c *gin.Context, obj, base *T) error {
	if err := json.NewDecoder(c.Request.Body).Decode(obj); err != nil {
		return inputError(err, rs.fields)
	}
	keepReadOnly(rs.fields, obj, base)
	if binding.Validator != nil {
		if err := binding.Validator.ValidateStruct(obj); err != nil {
			return inputError(err, rs.fields)
		}
	}
	if rs.serializer != nil && rs.serializer.Validate != nil {
		return rs.serializer.Validate(c, obj)
	}
	return nil
}
