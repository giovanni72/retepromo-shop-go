package main

import (
	"strings"
	"testing"
)

func TestPlan(t *testing.T) {
	const input = `[{"central":"hub.test","address":"10.0.0.1:443","shops":["a.test","b.test"],"budget":34,"central_cost":10,"runtime":{"*":{"pool":6,"background_pool":2},"b.test":{"pool":8}}},{"central":"other.test","address":"10.0.0.2:443","budget":12,"central_cost":12}]`
	conf, err := plan(strings.NewReader(input))
	if err != nil || !strings.Contains(conf, "34/34") || !strings.Contains(conf, "b.test 10.0.0.1:443;") || !strings.Contains(conf, "other.test 10.0.0.2:443;") {
		t.Fatal(conf, err)
	}
	for before, after := range map[string]string{
		`"budget":34`:  `"budget":10,"budget":34`,
		"10.0.0.1:443": "127.0.0.1:443",
		"34":           "33", "other.test": "a.test", "10.0.0.2": "10.0.0.1", "hub.test": "*.test", "10.0.0.1": "8.8.8.8", "pool": "invalid", "budget": "typo"} {
		if out, err := plan(strings.NewReader(strings.Replace(input, before, after, 1))); err == nil || out != "" {
			t.Fatal(before, after)
		}
	}
}

func TestDistribute(t *testing.T) {
	const nodes = `[{"central":"one.test","address":"10.0.0.1:443","budget":50,"central_cost":10,"memory_mib":256},{"central":"two.test","address":"10.0.0.2:443","budget":50,"central_cost":10,"max_stores":2,"cpu":4}]`
	out, err := distribute(strings.NewReader(nodes), []string{"a.test", "b.test", "c.test"})
	if err != nil || !strings.Contains(out, "a.test 10.0.0.2:443;") || !strings.Contains(out, "b.test 10.0.0.1:443;") {
		t.Fatal(out, err)
	}
	for _, domains := range [][]string{{"one.test"}, {"a.test", "a.test"}, {"a.test", "b.test", "c.test", "d.test"}} {
		if out, err := distribute(strings.NewReader(nodes), domains); err == nil || out != "" {
			t.Fatal(out)
		}
	}
}
