package graph

import (
	"reflect"
	"testing"
)

func TestTopoSort_Linear(t *testing.T) {
	g := New()
	g.Add("a", nil)
	g.Add("b", []string{"a"})
	g.Add("c", []string{"b"})

	order, err := g.TopoSort()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a", "b", "c"}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
}

func TestTopoSort_Parallel(t *testing.T) {
	g := New()
	g.Add("db", nil)
	g.Add("redis", nil)
	g.Add("api", []string{"db", "redis"})

	order, err := g.TopoSort()
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 3 {
		t.Fatalf("len = %d, want 3", len(order))
	}
	apiIdx := indexOf(order, "api")
	dbIdx := indexOf(order, "db")
	redisIdx := indexOf(order, "redis")

	if apiIdx < dbIdx || apiIdx < redisIdx {
		t.Errorf("api must come after db and redis; order = %v", order)
	}
}

func TestTopoSort_Cycle(t *testing.T) {
	g := New()
	g.Add("a", []string{"b"})
	g.Add("b", []string{"a"})

	_, err := g.TopoSort()
	if err == nil {
		t.Error("expected cycle error")
	}
}

func TestReverse(t *testing.T) {
	g := New()
	g.Add("db", nil)
	g.Add("api", []string{"db"})
	g.Add("frontend", []string{"api"})

	rev, err := g.Reverse()
	if err != nil {
		t.Fatal(err)
	}
	if rev[0] != "frontend" {
		t.Errorf("first = %q, want frontend", rev[0])
	}
	if rev[len(rev)-1] != "db" {
		t.Errorf("last = %q, want db", rev[len(rev)-1])
	}
}

func TestSubgraph(t *testing.T) {
	g := New()
	g.Add("db", nil)
	g.Add("redis", nil)
	g.Add("api", []string{"db", "redis"})
	g.Add("worker", []string{"db", "redis"})
	g.Add("frontend", []string{"api"})

	sub := g.Subgraph([]string{"db", "api", "frontend"})
	order, err := sub.TopoSort()
	if err != nil {
		t.Fatal(err)
	}
	// redis should not appear
	for _, n := range order {
		if n == "redis" || n == "worker" {
			t.Errorf("unexpected node %q in subgraph", n)
		}
	}
}

func TestBuildFrom(t *testing.T) {
	g := BuildFrom(map[string][]string{
		"a": nil,
		"b": {"a"},
	})
	order, err := g.TopoSort()
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 {
		t.Fatalf("len = %d, want 2", len(order))
	}
}

func indexOf(slice []string, s string) int {
	for i, v := range slice {
		if v == s {
			return i
		}
	}
	return -1
}
