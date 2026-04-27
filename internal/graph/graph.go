package graph

import (
	"fmt"
	"sort"
)

// Graph is a directed acyclic graph for dependency ordering.
type Graph struct {
	nodes map[string][]string // node -> its dependencies
}

func New() *Graph {
	return &Graph{nodes: make(map[string][]string)}
}

func (g *Graph) Add(name string, deps []string) {
	g.nodes[name] = deps
}

// TopoSort returns nodes in dependency-first order (deps before dependents).
// Returns an error if a cycle is detected.
func (g *Graph) TopoSort() ([]string, error) {
	inDegree := make(map[string]int, len(g.nodes))
	revAdj := make(map[string][]string) // dep -> dependents

	for node := range g.nodes {
		inDegree[node] = 0
	}
	for node, deps := range g.nodes {
		for _, dep := range deps {
			inDegree[node]++
			revAdj[dep] = append(revAdj[dep], node)
		}
	}

	var queue []string
	for node, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, node)
		}
	}
	sort.Strings(queue)

	var order []string
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		order = append(order, node)

		dependents := append([]string{}, revAdj[node]...)
		sort.Strings(dependents)
		for _, dep := range dependents {
			inDegree[dep]--
			if inDegree[dep] == 0 {
				queue = append(queue, dep)
				sort.Strings(queue)
			}
		}
	}

	if len(order) != len(g.nodes) {
		// Find nodes in the cycle for better error messages
		var cycle []string
		for node, deg := range inDegree {
			if deg > 0 {
				cycle = append(cycle, node)
			}
		}
		sort.Strings(cycle)
		return nil, fmt.Errorf("dependency cycle detected among: %v", cycle)
	}
	return order, nil
}

// Reverse returns nodes in reverse dependency order (dependents first).
func (g *Graph) Reverse() ([]string, error) {
	order, err := g.TopoSort()
	if err != nil {
		return nil, err
	}
	rev := make([]string, len(order))
	for i, v := range order {
		rev[len(order)-1-i] = v
	}
	return rev, nil
}

// Subgraph returns a new graph with only the given nodes.
func (g *Graph) Subgraph(nodes []string) *Graph {
	include := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		include[n] = true
	}
	sub := New()
	for _, n := range nodes {
		var deps []string
		for _, d := range g.nodes[n] {
			if include[d] {
				deps = append(deps, d)
			}
		}
		sub.Add(n, deps)
	}
	return sub
}

// BuildFrom creates a graph from a map of name -> dependency names.
func BuildFrom(services map[string][]string) *Graph {
	g := New()
	for name, deps := range services {
		g.Add(name, deps)
	}
	return g
}
