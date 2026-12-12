// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package resources

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

// TestMapItemToModel_ImportNullType verifies that mapItemToModel sets data.Type
// from item.Type when the model's Type is null — which is the state after ImportState,
// where only share_id and item_id are populated.
func TestMapItemToModel_ImportNullType(t *testing.T) {
	r := &ItemResource{}

	tests := []struct {
		name        string
		item        passcli.ItemJSON
		wantType    string
		checkFields func(t *testing.T, data ItemResourceModel)
	}{
		{
			name: "login",
			item: passcli.ItemJSON{
				ItemID:   "item-001",
				ShareID:  "share-abc",
				Type:     "login",
				Title:    "My Login",
				Username: "alice",
				Password: "s3cret",
				URLs:     []string{"https://example.com"},
			},
			wantType: "login",
			checkFields: func(t *testing.T, data ItemResourceModel) {
				t.Helper()
				if data.Username.ValueString() != "alice" {
					t.Errorf("username: expected 'alice', got %q", data.Username.ValueString())
				}
				if data.Password.ValueString() != "s3cret" {
					t.Errorf("password: expected 's3cret', got %q", data.Password.ValueString())
				}
			},
		},
		{
			name: "note",
			item: passcli.ItemJSON{
				ItemID:  "item-002",
				ShareID: "share-abc",
				Type:    "note",
				Title:   "My Note",
				Note:    "secret content",
			},
			wantType: "note",
			checkFields: func(t *testing.T, data ItemResourceModel) {
				t.Helper()
				if data.Note.ValueString() != "secret content" {
					t.Errorf("note: expected 'secret content', got %q", data.Note.ValueString())
				}
			},
		},
		{
			name: "credit-card",
			item: passcli.ItemJSON{
				ItemID:             "item-003",
				ShareID:            "share-abc",
				Type:               "credit-card",
				Title:              "My Card",
				CardholderName:     "Jane Doe",
				Number:             "4111222233334444",
				VerificationNumber: "123",
				ExpirationDate:     "2030-12",
				PIN:                "9999",
			},
			wantType: "credit-card",
			checkFields: func(t *testing.T, data ItemResourceModel) {
				t.Helper()
				if data.CardholderName.ValueString() != "Jane Doe" {
					t.Errorf("cardholder_name: expected 'Jane Doe', got %q", data.CardholderName.ValueString())
				}
				if data.Number.ValueString() != "4111222233334444" {
					t.Errorf("number: expected '4111222233334444', got %q", data.Number.ValueString())
				}
				if data.VerificationNumber.ValueString() != "123" {
					t.Errorf("verification_number: expected '123', got %q", data.VerificationNumber.ValueString())
				}
				if data.ExpirationDate.ValueString() != "2030-12" {
					t.Errorf("expiration_date: expected '2030-12', got %q", data.ExpirationDate.ValueString())
				}
				if data.PIN.ValueString() != "9999" {
					t.Errorf("pin: expected '9999', got %q", data.PIN.ValueString())
				}
			},
		},
		{
			name: "wifi",
			item: passcli.ItemJSON{
				ItemID:   "item-004",
				ShareID:  "share-abc",
				Type:     "wifi",
				Title:    "Office WiFi",
				SSID:     "Corp-Net",
				Password: "wifi-secret",
				Security: "WPA2",
			},
			wantType: "wifi",
			checkFields: func(t *testing.T, data ItemResourceModel) {
				t.Helper()
				if data.SSID.ValueString() != "Corp-Net" {
					t.Errorf("ssid: expected 'Corp-Net', got %q", data.SSID.ValueString())
				}
				// Imported security uses the lowercase pass-cli input form.
				if data.Security.ValueString() != "wpa2" {
					t.Errorf("security: expected 'wpa2', got %q", data.Security.ValueString())
				}
				if data.Password.ValueString() != "wifi-secret" {
					t.Errorf("password: expected 'wifi-secret', got %q", data.Password.ValueString())
				}
			},
		},
		{
			name: "ssh-key",
			item: passcli.ItemJSON{
				ItemID:     "item-005",
				ShareID:    "share-abc",
				Type:       "ssh-key",
				Title:      "Deploy Key",
				PrivateKey: "-----BEGIN OPENSSH PRIVATE KEY-----",
				PublicKey:  "ssh-ed25519 AAAA...",
			},
			wantType: "ssh-key",
			checkFields: func(t *testing.T, data ItemResourceModel) {
				t.Helper()
				if data.PrivateKey.ValueString() != "-----BEGIN OPENSSH PRIVATE KEY-----" {
					t.Errorf("private_key: unexpected value %q", data.PrivateKey.ValueString())
				}
				if data.PublicKey.ValueString() != "ssh-ed25519 AAAA..." {
					t.Errorf("public_key: unexpected value %q", data.PublicKey.ValueString())
				}
			},
		},
		{
			name: "identity",
			item: passcli.ItemJSON{
				ItemID:    "item-006",
				ShareID:   "share-abc",
				Type:      "identity",
				Title:     "Jane Doe",
				FullName:  "Jane Doe",
				FirstName: "Jane",
				LastName:  "Doe",
				Email:     "jane@example.com",
			},
			wantType: "identity",
			checkFields: func(t *testing.T, data ItemResourceModel) {
				t.Helper()
				if data.FullName.ValueString() != "Jane Doe" {
					t.Errorf("full_name: expected 'Jane Doe', got %q", data.FullName.ValueString())
				}
				if data.FirstName.ValueString() != "Jane" {
					t.Errorf("first_name: expected 'Jane', got %q", data.FirstName.ValueString())
				}
				if data.Email.ValueString() != "jane@example.com" {
					t.Errorf("email: expected 'jane@example.com', got %q", data.Email.ValueString())
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := ItemResourceModel{
				Type: types.StringNull(), // simulates state after ImportState
			}
			diags := r.mapItemToModel(context.Background(), &tt.item, &data)
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if data.Type.ValueString() != tt.wantType {
				t.Errorf("type: expected %q, got %q", tt.wantType, data.Type.ValueString())
			}
			tt.checkFields(t, data)
		})
	}
}

func TestWifiSecurity(t *testing.T) {
	tests := []struct {
		prev   types.String
		stored string
		want   types.String
	}{
		{types.StringValue("wpa2"), "WPA2", types.StringValue("wpa2")},
		{types.StringValue("WPA2"), "WPA2", types.StringValue("WPA2")},
		{types.StringValue("open"), "UnspecifiedWifiSecurity", types.StringValue("open")},
		{types.StringValue("none"), "UnspecifiedWifiSecurity", types.StringValue("none")},
		{types.StringValue("wpa2"), "WPA3", types.StringValue("wpa3")}, // changed outside Terraform
		{types.StringNull(), "WEP", types.StringValue("wep")},          // import
		{types.StringNull(), "UnspecifiedWifiSecurity", types.StringValue("none")},
		{types.StringValue("wpa2"), "", types.StringNull()},
	}
	for _, tt := range tests {
		if got := wifiSecurity(tt.prev, tt.stored); !got.Equal(tt.want) {
			t.Errorf("wifiSecurity(%v, %q) = %v, want %v", tt.prev, tt.stored, got, tt.want)
		}
	}
}

func TestWrapOpenSSHKey(t *testing.T) {
	body := strings.Repeat("A", 150)
	in := "-----BEGIN OPENSSH PRIVATE KEY-----\n" + body[:64] + "\n" + body[64:128] + "\n" + body[128:] + "\n-----END OPENSSH PRIVATE KEY-----\n"
	want := "-----BEGIN OPENSSH PRIVATE KEY-----\n" + body[:70] + "\n" + body[70:140] + "\n" + body[140:] + "\n-----END OPENSSH PRIVATE KEY-----\n"
	if got := wrapOpenSSHKey(in); got != want {
		t.Errorf("wrapOpenSSHKey:\n%s\nwant:\n%s", got, want)
	}
	if rsa := "-----BEGIN RSA PRIVATE KEY-----\nabc\n-----END RSA PRIVATE KEY-----\n"; wrapOpenSSHKey(rsa) != rsa {
		t.Error("non-OpenSSH keys must be left untouched")
	}
}

func TestSameKeyOrStored(t *testing.T) {
	if got := sameKeyOrStored(types.StringValue("a\nbc\n"), "ab\nc"); got.ValueString() != "a\nbc\n" {
		t.Errorf("whitespace-only difference: got %q", got.ValueString())
	}
	if got := sameKeyOrStored(types.StringValue("abc"), "xyz"); got.ValueString() != "xyz" {
		t.Errorf("different key: got %q", got.ValueString())
	}
}

// An item created but not read back is kept in state, with an error, so the
// next apply replaces it instead of creating a duplicate.
func TestItemCreate_ReadBackFailureKeepsItemInState(t *testing.T) {
	ctx := context.Background()
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item create": {Stdout: []byte("item-new-001\n")},
		"item view":   {Err: &passcli.CLIError{ExitCode: 1, Stderr: "Error: network down"}},
	})
	r := &ItemResource{client: testutil.NewFakeClient(t, runner)}
	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)

	plan := tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}
	if diags := plan.Set(ctx, &ItemResourceModel{
		ShareID: types.StringValue("share-abc-123"),
		Type:    types.StringValue("note"),
		Title:   types.StringValue("t"),
		URLs:    types.ListNull(types.StringType),
	}); diags.HasError() {
		t.Fatalf("building plan: %v", diags)
	}
	config := tfsdk.Config(plan)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema, Raw: tftypes.NewValue(plan.Raw.Type(), nil)}}
	r.Create(ctx, resource.CreateRequest{Plan: plan, Config: config}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic")
	}
	var got ItemResourceModel
	resp.State.Get(ctx, &got)
	if got.ItemID.ValueString() != "item-new-001" {
		t.Errorf("expected item_id in state, got %q", got.ItemID.ValueString())
	}
}

// An alias tracked as a note (possible in 1.2.0) keeps its type: no replacement.
func TestMapItemToModel_UnmodelledKindKeepsType(t *testing.T) {
	r := &ItemResource{}
	data := ItemResourceModel{Type: types.StringValue("note"), URLs: types.ListNull(types.StringType)}
	if diags := r.mapItemToModel(context.Background(), &passcli.ItemJSON{ItemID: "a1", Type: "alias"}, &data); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if data.Type.ValueString() != "note" {
		t.Errorf("expected type note to be kept, got %q", data.Type.ValueString())
	}
}

// Importing an item of an unmodelled kind is rejected.
func TestMapItemToModel_UnmodelledKindImportFails(t *testing.T) {
	r := &ItemResource{}
	data := ItemResourceModel{Type: types.StringNull(), URLs: types.ListNull(types.StringType)}
	if diags := r.mapItemToModel(context.Background(), &passcli.ItemJSON{ItemID: "a1", Type: "alias"}, &data); !diags.HasError() {
		t.Error("expected an error for an alias imported as protonpass_item")
	}
}

func TestSameWifiSecurity(t *testing.T) {
	tests := []struct {
		state, plan string
		keepState   bool
	}{
		{"wpa2", "WPA2", true},
		{"none", "open", true},
		{"wpa2", "wpa3", false},
	}
	for _, tt := range tests {
		req := planmodifier.StringRequest{StateValue: types.StringValue(tt.state), PlanValue: types.StringValue(tt.plan)}
		resp := &planmodifier.StringResponse{PlanValue: req.PlanValue}
		sameWifiSecurity{}.PlanModifyString(context.Background(), req, resp)
		if got := resp.PlanValue.ValueString() == tt.state; got != tt.keepState {
			t.Errorf("state %q plan %q: kept state = %v, want %v", tt.state, tt.plan, got, tt.keepState)
		}
	}
}
