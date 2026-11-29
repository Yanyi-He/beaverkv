package api

import (
	"strings"
	"testing"
)

func TestCommandValidation(t *testing.T) {
	valid := Command{Request: Request{ClientID: "client-1", RequestID: 1}, Operation: Put, Key: "配置/quality", Value: ""}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*Command){
		"missing client":     func(c *Command) { c.ClientID = "" },
		"zero request":       func(c *Command) { c.RequestID = 0 },
		"missing key":        func(c *Command) { c.Key = "" },
		"oversize key":       func(c *Command) { c.Key = strings.Repeat("k", MaxKeyBytes+1) },
		"oversize value":     func(c *Command) { c.Value = strings.Repeat("v", MaxValueBytes+1) },
		"invalid utf8":       func(c *Command) { c.Key = string([]byte{0xff}) },
		"unknown operation":  func(c *Command) { c.Operation = "increment" },
		"version on put":     func(c *Command) { c.ExpectedVersion = 1 },
		"value on get":       func(c *Command) { c.Operation, c.Value = Get, "unexpected" },
		"value on delete":    func(c *Command) { c.Operation, c.Value = Delete, "unexpected" },
		"oversize client ID": func(c *Command) { c.ClientID = strings.Repeat("c", MaxClientIDBytes+1) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			command := valid
			mutate(&command)
			if command.Validate() == nil {
				t.Fatal("invalid command was accepted")
			}
		})
	}
}
