package main

import "testing"

func TestNextRunSelection(t *testing.T) {
	a := &App{inputs: []string{"a", "b", "c"}}
	copyOfInputs := a.SelectedInputs()
	copyOfInputs[0] = "wrong"
	if err := a.RemoveInput("b"); err != nil {
		t.Fatal(err)
	}
	if got := a.SelectedInputs(); len(got) != 2 || got[0] != "a" || got[1] != "c" {
		t.Fatal(got)
	}
	if a.RemoveInput("b") == nil {
		t.Fatal("stale target accepted")
	}
	a.running = true
	if a.RemoveInput("a") == nil || len(a.SelectedInputs()) != 2 {
		t.Fatal("active selection changed")
	}
}
