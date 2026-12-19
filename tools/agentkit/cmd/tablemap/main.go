// SPDX-License-Identifier: AGPL-3.0-only

// Command tablemap reads which tables the Go code writes for each domain event, for the page of the table-map skill
// (.claude/skills/table-map/map.sh runs it):
//
//	go run ./cmd/tablemap ROOT < names.json > analysis.json
//
// names.json is the list of the tables; any other name in the SQL is an alias or a CTE.
//
// Every function, and every closure given to uow's Register or OnCommit, is a node; a call or a mention of a function
// is an edge, an interface's method leads to each type that implements it, and the SQL of a string constant (sqlc's
// queries are constants) says what the node reads and writes. The output has
//
//	emits   an Emit of an event, with what the function that holds it writes (or its callers, when it writes nothing)
//	regs    a Register or OnCommit of an event, with what the projector writes
//	fns     what each function of internal/app writes
//	insSel  an INSERT that reads other tables: how a projection is rebuilt
//	odd     a registration whose events were not found
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const mod = "github.com/mycroblog/my/internal/"

type set map[string]bool
type node struct {
	id, pkg, pos string
	calls        map[*node]bool
	callers      map[*node]bool
	fobjs        map[types.Object]bool
	w, r         set
	ins          []insSel
}
type insSel struct {
	To   string   `json:"to"`
	From []string `json:"from"`
}
type emit struct {
	n   *node
	typ string
	pos string
}
type reg struct {
	events []string
	n      *node
	pos    string
	hook   bool
}

var (
	cm    = regexp.MustCompile(`(?m)--.*$`)
	wr    = regexp.MustCompile(`(?i)\b(?:INSERT\s+INTO|DELETE\s+FROM|UPDATE)\s+(?:ONLY\s+)?"?([a-z_]+)"?`)
	rd    = regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s+(?:ONLY\s+|LATERAL\s+)?"?([a-z_]+)"?`)
	delr  = regexp.MustCompile(`(?i)\bDELETE\s+FROM\s+"?[a-z_]+"?`)
	tbl   = set{}
	nodes = map[types.Object]*node{}
	all   []*node
)

func keys(s set) []string {
	o := []string{}
	for k := range s {
		o = append(o, k)
	}
	sort.Strings(o)
	return o
}
func (n *node) sql(s string) {
	s = cm.ReplaceAllString(s, "")
	ws, rs := set{}, set{}
	for _, m := range wr.FindAllStringSubmatch(s, -1) {
		if tbl[m[1]] {
			ws[m[1]] = true
		}
	}
	for _, m := range rd.FindAllStringSubmatch(delr.ReplaceAllString(s, ""), -1) {
		if tbl[m[1]] {
			rs[m[1]] = true
		}
	}
	for k := range ws {
		n.w[k] = true
	}
	for k := range rs {
		n.r[k] = true
	}
	if len(ws) == 1 && len(rs) > 0 && regexp.MustCompile(`(?i)INSERT\s+INTO`).MatchString(s) {
		n.ins = append(n.ins, insSel{keys(ws)[0], keys(rs)})
	}
}
func mk(id, pkg, pos string) *node {
	n := &node{id: id, pkg: pkg, pos: pos, calls: map[*node]bool{}, callers: map[*node]bool{}, fobjs: map[types.Object]bool{}, w: set{}, r: set{}}
	all = append(all, n)
	return n
}

func main() {
	root := os.Args[1]
	var ts []string
	if err := json.NewDecoder(os.Stdin).Decode(&ts); err != nil {
		panic(err)
	}
	for _, t := range ts {
		tbl[t] = true
	}
	fset := token.NewFileSet()
	pk, err := packages.Load(&packages.Config{Dir: root, Fset: fset, Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps},
		"./internal/app/...", "./internal/adapter/db/postgres/...", "./internal/platform/...")
	if err != nil {
		panic(err)
	}
	if packages.PrintErrors(pk) > 0 {
		os.Exit(1) // a package that does not load would silently lose its tables' lines
	}
	var ps []*packages.Package
	for _, p := range pk {
		if strings.Contains(p.PkgPath, "sqlite") || strings.Contains(p.PkgPath, "fake") {
			continue
		}
		ps = append(ps, p)
	}
	pos := func(p token.Pos) string {
		q := fset.Position(p)
		return strings.TrimPrefix(q.Filename, root+"/") + ":" + fmt.Sprint(q.Line)
	}
	// nodes of declarations, constants of EventType, concrete types
	evOf := map[string]string{}
	var conc []*types.Named
	for _, p := range ps {
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok {
					continue
				}
				o := p.TypesInfo.Defs[fd.Name]
				nodes[o] = mk(strings.TrimPrefix(o.(*types.Func).FullName(), mod), strings.TrimPrefix(p.PkgPath, mod), pos(fd.Pos()))
				if fd.Name.Name == "EventType" && fd.Recv != nil && fd.Body != nil {
					t := o.(*types.Func).Type().(*types.Signature).Recv().Type()
					ast.Inspect(fd.Body, func(x ast.Node) bool {
						if r, ok := x.(*ast.ReturnStmt); ok && len(r.Results) == 1 {
							if v := p.TypesInfo.Types[r.Results[0]].Value; v != nil {
								evOf[strings.TrimPrefix(types.TypeString(t, nil), "*")] = constant.StringVal(v)
							}
						}
						return true
					})
				}
			}
		}
		for _, nm := range p.Types.Scope().Names() {
			if tn, ok := p.Types.Scope().Lookup(nm).(*types.TypeName); ok {
				if strings.Contains(fset.Position(tn.Pos()).Filename, "replay") || strings.Contains(fset.Position(tn.Pos()).Filename, "rebuild") {
					continue // a rebuild replays every event: through it each event would write every projection
				}
				if n, ok := tn.Type().(*types.Named); ok && !types.IsInterface(n) && n.TypeParams().Len() == 0 {
					conc = append(conc, n)
				}
			}
		}
	}
	// the literals of variables, for a registration that loops over a map or a slice of events
	literal := map[types.Object]ast.Expr{}
	for _, p := range ps {
		for _, f := range p.Syntax {
			ast.Inspect(f, func(x ast.Node) bool {
				var names, values []ast.Expr
				switch x := x.(type) {
				case *ast.AssignStmt:
					names, values = x.Lhs, x.Rhs
				case *ast.ValueSpec:
					for _, n := range x.Names {
						names = append(names, n)
					}
					values = x.Values
				}
				if len(names) == len(values) {
					for i, n := range names {
						if id, ok := n.(*ast.Ident); ok {
							if _, ok := values[i].(*ast.CompositeLit); ok && p.TypesInfo.Defs[id] != nil {
								literal[p.TypesInfo.Defs[id]] = values[i]
							}
						}
					}
				}
				return true
			})
		}
	}
	implCache := map[*types.Func][]types.Object{}
	impls := func(m *types.Func) []types.Object {
		if v, ok := implCache[m]; ok {
			return v
		}
		it, _ := m.Type().(*types.Signature).Recv().Type().Underlying().(*types.Interface)
		var out []types.Object
		if it != nil && m.Pkg() != nil && !strings.HasSuffix(m.Pkg().Path(), "/uow") && strings.HasPrefix(m.Pkg().Path(), mod) {
			for _, n := range conc {
				if pt := types.NewPointer(n); types.Implements(pt, it) {
					if o, _, _ := types.LookupFieldOrMethod(pt, true, n.Obj().Pkg(), m.Name()); o != nil {
						out = append(out, o)
					}
				}
			}
		}
		implCache[m] = out
		return out
	}
	var emits []emit
	var regs []reg
	var odd []string
	for _, p := range ps {
		info := p.TypesInfo
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				var ranges []*ast.RangeStmt
				constOf := func(e ast.Expr) string { // a constant may be of another package than the loop
					if v := info.Types[e].Value; v != nil && v.Kind() == constant.String {
						return constant.StringVal(v)
					}
					return ""
				}
				// closures held in local variables: project := func(...) {...}; r.Register(x, project)
				lits := map[types.Object][]*ast.FuncLit{}
				ast.Inspect(fd.Body, func(x ast.Node) bool {
					if as, ok := x.(*ast.AssignStmt); ok && len(as.Lhs) == len(as.Rhs) {
						for i, l := range as.Lhs {
							id, ok1 := l.(*ast.Ident)
							fl, ok2 := as.Rhs[i].(*ast.FuncLit)
							if ok1 && ok2 {
								o := info.Defs[id]
								if o == nil {
									o = info.Uses[id]
								}
								lits[o] = append(lits[o], fl)
							}
						}
					}
					return true
				})
				open := map[*ast.FuncLit]bool{}
				var walk func(x ast.Node, n *node)
				walk = func(x ast.Node, n *node) {
					ast.Inspect(x, func(y ast.Node) bool {
						switch y := y.(type) {
						case *ast.RangeStmt:
							ranges = append(ranges, y)
						case *ast.FuncLit:
							c := mk(n.id+"$"+fmt.Sprint(fset.Position(y.Pos()).Line), n.pkg, pos(y.Pos()))
							n.calls[c] = true
							walk(y.Body, c)
							return false
						case *ast.BasicLit:
							if y.Kind == token.STRING {
								if v := info.Types[y].Value; v != nil {
									n.sql(constant.StringVal(v))
								}
							}
						case *ast.Ident:
							switch o := info.Uses[y].(type) {
							case *types.Const:
								if o.Val().Kind() == constant.String {
									n.sql(constant.StringVal(o.Val()))
								}
							case *types.Func:
								n.fobjs[o.Origin()] = true
							case *types.Var:
								for _, fl := range lits[o] {
									if !open[fl] {
										open[fl] = true
										walk(fl.Body, n)
										delete(open, fl)
									}
								}
							}
						case *ast.CallExpr:
							s, ok := y.Fun.(*ast.SelectorExpr)
							if !ok {
								return true
							}
							fn, ok := info.Uses[s.Sel].(*types.Func)
							if !ok || fn.Pkg() == nil || !strings.HasSuffix(fn.Pkg().Path(), "app/uow") {
								return true
							}
							if fn.Name() == "Emit" {
								for _, a := range y.Args[1:] {
									t := types.TypeString(info.Types[a].Type, nil)
									emits = append(emits, emit{n, strings.TrimPrefix(t, "*"), pos(y.Pos())})
								}
							}
							if (fn.Name() == "Register" || fn.Name() == "OnCommit") && len(y.Args) == 2 {
								var evs []string
								if v := info.Types[y.Args[0]].Value; v != nil {
									evs = []string{constant.StringVal(v)}
								} else {
									for _, r := range ranges {
										if r.Pos() <= y.Pos() && y.End() <= r.End() {
											over := r.X
											if id, ok := over.(*ast.Ident); ok && literal[info.Uses[id]] != nil {
												over = literal[info.Uses[id]]
											}
											ast.Inspect(over, func(z ast.Node) bool {
												if kv, ok := z.(*ast.KeyValueExpr); ok {
													if v := constOf(kv.Key); v != "" {
														evs = append(evs, v)
														return false // the value of a map's entry is the handler
													}
												}
												if e, ok := z.(ast.Expr); ok {
													if v := constOf(e); v != "" {
														evs = append(evs, v)
														return false
													}
												}
												return true
											})
										}
									}
								}
								if len(evs) == 0 {
									odd = append(odd, "register "+pos(y.Pos()))
								}
								c := mk(n.id+"#"+strings.Join(evs, ","), n.pkg, pos(y.Pos()))
								walk(y.Args[1], c)
								regs = append(regs, reg{evs, c, pos(y.Pos()), fn.Name() == "OnCommit"})
								return false
							}
						}
						return true
					})
				}
				walk(fd.Body, nodes[info.Defs[fd.Name]])
			}
		}
	}
	for _, n := range all {
		for o := range n.fobjs {
			os := []types.Object{o}
			if r := o.Type().(*types.Signature).Recv(); r != nil && types.IsInterface(r.Type()) {
				os = impls(o.(*types.Func))
			}
			for _, x := range os {
				if c := nodes[x]; c != nil && c != n {
					n.calls[c] = true
				}
			}
		}
		for c := range n.calls {
			c.callers[n] = true
		}
	}
	type res struct{ w, r set }
	closure := func(n *node) res {
		out := res{set{}, set{}}
		seen := map[*node]bool{n: true}
		q := []*node{n}
		for len(q) > 0 {
			x := q[0]
			q = q[1:]
			for k := range x.w {
				out.w[k] = true
			}
			for k := range x.r {
				out.r[k] = true
			}
			for c := range x.calls {
				if !seen[c] {
					seen[c] = true
					q = append(q, c)
				}
			}
		}
		return out
	}
	type J = map[string]any
	out := J{"odd": odd}
	var es, rs, fs, is []J
	for _, e := range emits {
		ev, ok := evOf[e.typ]
		cur := []*node{e.n}
		at := e.n.id
		w := closure(e.n).w
		delete(w, "jobs")
		seen := map[*node]bool{e.n: true}
		lvl := 0
		for ; len(w) == 0 && lvl < 4 && len(cur) > 0; lvl++ {
			var nx []*node
			for _, c := range cur {
				for k := range c.callers {
					if !seen[k] {
						seen[k] = true
						nx = append(nx, k)
						for t := range closure(k).w {
							if t != "jobs" {
								w[t] = true
							}
						}
					}
				}
			}
			cur = nx
		}
		es = append(es, J{"event": ev, "ok": ok, "type": strings.TrimPrefix(e.typ, mod), "fn": at, "pos": e.pos, "writes": keys(w), "lvl": lvl})
	}
	for _, r := range regs {
		c := closure(r.n)
		rs = append(rs, J{"events": r.events, "pos": r.pos, "pkg": r.n.pkg, "hook": r.hook, "writes": keys(c.w), "reads": keys(c.r)})
	}
	for _, n := range all {
		if strings.HasPrefix(n.pkg, "app/") {
			c := closure(n)
			if len(c.w) > 0 {
				fs = append(fs, J{"fn": n.id, "pos": n.pos, "writes": keys(c.w), "reads": keys(c.r)})
			}
		}
		for _, i := range n.ins {
			is = append(is, J{"fn": n.id, "to": i.To, "from": i.From})
		}
	}
	out["emits"], out["regs"], out["fns"], out["insSel"] = es, rs, fs, is
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}
