package server

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/qi-lore/qi-mcp-sdk/core"
)

// This file is the red half of T043: it pins the registration contract from
// contracts/core-api.md Section "Name rules and uniqueness (FR-013, SC-015)" and
// data-model.md rows V6/V7/V8. It is written before server/register.go (T044)
// exists, so it is expected to fail to compile until that task lands — the
// identifiers New, RegisterTool, RegisterResource, and RegisterPrompt, and the
// core.*Definition types, are not declared yet.
//
// The rules it pins, quoted from contracts/core-api.md:
//
//   - "A name that violates the rule for its feature fails with a
//     *core.RegistrationError whose Reason is "invalid name"."
//   - "A name already registered for that feature fails with a
//     *core.RegistrationError whose Reason is "duplicate name"."
//   - "In both cases the existing registration is unchanged; the SDK does not
//     rewrite, normalize, or case-fold caller-supplied names."
//
// and from data-model.md V7: a ResourceDefinition sets exactly one of uri /
// uriTemplate, and its uniqueness key is the URI, not the display name.
//
// The "remains registered and unchanged" half is observed through the
// registration surface alone, because dispatch (T046) and Capabilities() (T048)
// do not exist yet: a rejected registration must not be inserted (a repeat still
// fails on the same rule, never as a duplicate), a rejected duplicate must leave
// the name taken, and the server must stay usable for an unrelated registration.

// validSchema is a minimal well-formed input schema, so a registration that fails
// does so on the name/identifier rule under test rather than on a missing required
// schema.
func validSchema() *core.JSONSchema {
	return &core.JSONSchema{Raw: json.RawMessage(`{"type":"object"}`)}
}

func testToolHandler(context.Context, *core.ToolCall) (*core.ToolResult, error) {
	return &core.ToolResult{Content: []core.ContentBlock{core.TextContent("ok")}}, nil
}

func testResourceHandler(context.Context, *core.ResourceRead) (*core.ResourceResult, error) {
	return &core.ResourceResult{Contents: []core.ResourceContent{{URI: "file:///ok", Text: "ok"}}}, nil
}

func testPromptHandler(context.Context, *core.PromptGet) (*core.PromptResult, error) {
	return &core.PromptResult{Messages: []core.PromptMessage{{Role: "user", Content: core.TextContent("ok")}}}, nil
}

// wantRegistrationError asserts err is a *core.RegistrationError and returns it so
// the caller can pin Kind, Name, and Reason.
func wantRegistrationError(t *testing.T, err error) *core.RegistrationError {
	t.Helper()
	if err == nil {
		t.Fatalf("registration succeeded, want a *core.RegistrationError")
	}
	var regErr *core.RegistrationError
	if !errors.As(err, &regErr) {
		t.Fatalf("error is %T (%v), want a *core.RegistrationError", err, err)
	}
	return regErr
}

// TestRegisterToolRejectsInvalidName pins V6 and the "invalid name" reason. The
// names are rejected by any MCP name rule: empty, and carrying a space or a slash.
func TestRegisterToolRejectsInvalidName(t *testing.T) {
	invalid := []string{
		"",         // no MCP name rule admits an empty name
		"bad name", // a space is not an allowed name character
		"bad/name", // a slash is not an allowed name character
	}

	for _, name := range invalid {
		t.Run(name, func(t *testing.T) {
			srv := New()

			err := srv.RegisterTool(core.ToolDefinition{Name: name, InputSchema: validSchema()}, testToolHandler)
			regErr := wantRegistrationError(t, err)
			if regErr.Kind != "tool" {
				t.Errorf("Kind = %q, want %q", regErr.Kind, "tool")
			}
			if regErr.Name != name {
				t.Errorf("Name = %q, want the caller-supplied name %q (never rewritten)", regErr.Name, name)
			}
			if regErr.Reason != "invalid name" {
				t.Errorf("Reason = %q, want %q", regErr.Reason, "invalid name")
			}

			// A rejected registration is not inserted: a second attempt with the
			// same name still fails on the name rule, not as a duplicate.
			again := wantRegistrationError(t, srv.RegisterTool(core.ToolDefinition{Name: name, InputSchema: validSchema()}, testToolHandler))
			if again.Reason != "invalid name" {
				t.Errorf("second attempt Reason = %q, want %q (the rejected name must not have been registered)", again.Reason, "invalid name")
			}
		})
	}
}

// TestRegisterToolDuplicateNameLeavesOriginal pins V6's uniqueness rule and the
// "duplicate name" reason, and that a rejected duplicate neither shadows nor
// replaces the original registration.
func TestRegisterToolDuplicateNameLeavesOriginal(t *testing.T) {
	srv := New()

	if err := srv.RegisterTool(core.ToolDefinition{Name: "alpha", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Fatalf("first RegisterTool(alpha) = %v, want nil", err)
	}

	// A second registration of the same name, with a different handler and schema,
	// is rejected.
	err := srv.RegisterTool(core.ToolDefinition{Name: "alpha", InputSchema: validSchema()}, testToolHandler)
	regErr := wantRegistrationError(t, err)
	if regErr.Kind != "tool" {
		t.Errorf("Kind = %q, want %q", regErr.Kind, "tool")
	}
	if regErr.Name != "alpha" {
		t.Errorf("Name = %q, want %q", regErr.Name, "alpha")
	}
	if regErr.Reason != "duplicate name" {
		t.Errorf("Reason = %q, want %q", regErr.Reason, "duplicate name")
	}

	// The original is still the registered one: the name remains taken...
	again := wantRegistrationError(t, srv.RegisterTool(core.ToolDefinition{Name: "alpha", InputSchema: validSchema()}, testToolHandler))
	if again.Reason != "duplicate name" {
		t.Errorf("second duplicate attempt Reason = %q, want %q (the original must remain registered)", again.Reason, "duplicate name")
	}

	// ...and the server stays usable for an unrelated registration.
	if err := srv.RegisterTool(core.ToolDefinition{Name: "beta", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Errorf("RegisterTool(beta) after a rejected duplicate = %v, want nil", err)
	}
}

// TestRegisterToolDoesNotCaseFoldNames pins the contract's "does not rewrite,
// normalize, or case-fold caller-supplied names": two names differing only in case
// are two distinct registrations.
func TestRegisterToolDoesNotCaseFoldNames(t *testing.T) {
	srv := New()

	if err := srv.RegisterTool(core.ToolDefinition{Name: "alpha", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Fatalf("RegisterTool(alpha) = %v, want nil", err)
	}
	if err := srv.RegisterTool(core.ToolDefinition{Name: "Alpha", InputSchema: validSchema()}, testToolHandler); err != nil {
		t.Errorf("RegisterTool(Alpha) after alpha = %v, want nil: names are not case-folded", err)
	}
}

// TestRegisterPromptRejectsInvalidName pins V8 and the "invalid name" reason for
// prompts, mirroring the tool rule.
func TestRegisterPromptRejectsInvalidName(t *testing.T) {
	invalid := []string{
		"",
		"bad name",
		"bad/name",
	}

	for _, name := range invalid {
		t.Run(name, func(t *testing.T) {
			srv := New()

			err := srv.RegisterPrompt(core.PromptDefinition{Name: name}, testPromptHandler)
			regErr := wantRegistrationError(t, err)
			if regErr.Kind != "prompt" {
				t.Errorf("Kind = %q, want %q", regErr.Kind, "prompt")
			}
			if regErr.Name != name {
				t.Errorf("Name = %q, want the caller-supplied name %q (never rewritten)", regErr.Name, name)
			}
			if regErr.Reason != "invalid name" {
				t.Errorf("Reason = %q, want %q", regErr.Reason, "invalid name")
			}

			again := wantRegistrationError(t, srv.RegisterPrompt(core.PromptDefinition{Name: name}, testPromptHandler))
			if again.Reason != "invalid name" {
				t.Errorf("second attempt Reason = %q, want %q (the rejected name must not have been registered)", again.Reason, "invalid name")
			}
		})
	}
}

// TestRegisterPromptDuplicateNameLeavesOriginal pins V8's uniqueness rule and the
// "duplicate name" reason for prompts.
func TestRegisterPromptDuplicateNameLeavesOriginal(t *testing.T) {
	srv := New()

	if err := srv.RegisterPrompt(core.PromptDefinition{Name: "greet"}, testPromptHandler); err != nil {
		t.Fatalf("first RegisterPrompt(greet) = %v, want nil", err)
	}

	err := srv.RegisterPrompt(core.PromptDefinition{Name: "greet"}, testPromptHandler)
	regErr := wantRegistrationError(t, err)
	if regErr.Kind != "prompt" {
		t.Errorf("Kind = %q, want %q", regErr.Kind, "prompt")
	}
	if regErr.Name != "greet" {
		t.Errorf("Name = %q, want %q", regErr.Name, "greet")
	}
	if regErr.Reason != "duplicate name" {
		t.Errorf("Reason = %q, want %q", regErr.Reason, "duplicate name")
	}

	again := wantRegistrationError(t, srv.RegisterPrompt(core.PromptDefinition{Name: "greet"}, testPromptHandler))
	if again.Reason != "duplicate name" {
		t.Errorf("second duplicate attempt Reason = %q, want %q (the original must remain registered)", again.Reason, "duplicate name")
	}

	if err := srv.RegisterPrompt(core.PromptDefinition{Name: "farewell"}, testPromptHandler); err != nil {
		t.Errorf("RegisterPrompt(farewell) after a rejected duplicate = %v, want nil", err)
	}
}

// TestRegisterResourceRequiresExactlyOneIdentifier pins V7: exactly one of URI /
// URITemplate must be set, and a violation fails at registration.
func TestRegisterResourceRequiresExactlyOneIdentifier(t *testing.T) {
	cases := []struct {
		name string
		def  core.ResourceDefinition
	}{
		{"neither uri nor uriTemplate", core.ResourceDefinition{Name: "res"}},
		{"both uri and uriTemplate", core.ResourceDefinition{URI: "file:///a", URITemplate: "file:///{p}", Name: "res"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := New()

			err := srv.RegisterResource(tc.def, testResourceHandler)
			regErr := wantRegistrationError(t, err)
			if regErr.Kind != "resource" {
				t.Errorf("Kind = %q, want %q", regErr.Kind, "resource")
			}
			if regErr.Reason != "invalid name" {
				t.Errorf("Reason = %q, want %q", regErr.Reason, "invalid name")
			}

			// The malformed identifier was not inserted: a valid resource still
			// registers cleanly afterwards.
			if err := srv.RegisterResource(core.ResourceDefinition{URI: "file:///ok", Name: "res"}, testResourceHandler); err != nil {
				t.Errorf("RegisterResource(file:///ok) after a rejected malformed one = %v, want nil", err)
			}
		})
	}
}

// TestRegisterResourceUniquenessKeyedByURI pins V7 and data-model.md §5/R-019: the
// uniqueness key is the URI, not the display name. Two resources may share a name;
// the same URI may not be registered twice, whatever the display name.
func TestRegisterResourceUniquenessKeyedByURI(t *testing.T) {
	srv := New()

	if err := srv.RegisterResource(core.ResourceDefinition{URI: "file:///a", Name: "shared"}, testResourceHandler); err != nil {
		t.Fatalf("RegisterResource(file:///a) = %v, want nil", err)
	}

	// A different URI under the same display name is a distinct resource.
	if err := srv.RegisterResource(core.ResourceDefinition{URI: "file:///b", Name: "shared"}, testResourceHandler); err != nil {
		t.Errorf("RegisterResource(file:///b) with the same display name = %v, want nil: uniqueness is keyed by the URI, not the name", err)
	}

	// The same URI under a different display name is a duplicate.
	err := srv.RegisterResource(core.ResourceDefinition{URI: "file:///a", Name: "other"}, testResourceHandler)
	regErr := wantRegistrationError(t, err)
	if regErr.Kind != "resource" {
		t.Errorf("Kind = %q, want %q", regErr.Kind, "resource")
	}
	if regErr.Reason != "duplicate name" {
		t.Errorf("Reason = %q, want %q", regErr.Reason, "duplicate name")
	}

	// The original URI remains taken.
	again := wantRegistrationError(t, srv.RegisterResource(core.ResourceDefinition{URI: "file:///a", Name: "third"}, testResourceHandler))
	if again.Reason != "duplicate name" {
		t.Errorf("second duplicate attempt Reason = %q, want %q (the original must remain registered)", again.Reason, "duplicate name")
	}
}

// TestRegisterResourceTemplateDuplicate pins that a resource template's identifier
// is unique too.
func TestRegisterResourceTemplateDuplicate(t *testing.T) {
	srv := New()

	if err := srv.RegisterResource(core.ResourceDefinition{URITemplate: "file:///{path}", Name: "tpl"}, testResourceHandler); err != nil {
		t.Fatalf("first RegisterResource(template) = %v, want nil", err)
	}

	err := srv.RegisterResource(core.ResourceDefinition{URITemplate: "file:///{path}", Name: "tpl"}, testResourceHandler)
	regErr := wantRegistrationError(t, err)
	if regErr.Kind != "resource" {
		t.Errorf("Kind = %q, want %q", regErr.Kind, "resource")
	}
	if regErr.Reason != "duplicate name" {
		t.Errorf("Reason = %q, want %q", regErr.Reason, "duplicate name")
	}
}
